package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeIpsd answers like ipsd. states are the states of the following status requests, the last one stays.
type fakeIpsd struct {
	mu       sync.Mutex
	states   []string
	requests []string
	starts   int
	refuse   string
}

func (f *fakeIpsd) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	if r.Header.Get("Authorization") != "Bearer token" {
		f.refuse = "NO_SESSION"
	}
	if r.URL.Path != "/v1/status" {
		f.requests = append(f.requests, r.Method+" "+r.URL.String()+" "+string(body))
	}
	if f.refuse != "" && (r.URL.Path != "/v1/status" || f.refuse == "NO_SESSION") {
		w.WriteHeader(http.StatusConflict)
		fmt.Fprintf(w, `{"code":%q,"error":"from ipsd"}`, f.refuse)
		return
	}
	switch {
	case r.URL.Path == "/v1/status":
		state := f.states[0]
		changes := 10 - len(f.states)
		if state == "STARTING" {
			f.starts++
		}
		if len(f.states) > 1 {
			f.states = f.states[1:]
		}
		fmt.Fprintf(w, `{"id":7,"name":"My\u001b[31m server","game":"Rust","state":%q,"changes":%d,"starts":%d,"players":3,"maxPlayers":50}`, state, changes, f.starts)
	case r.URL.Path == "/v1/power":
		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"state":"ON","changes":1}`)
	case r.URL.Path == "/v1/command":
		w.WriteHeader(http.StatusNoContent)
	default:
		fmt.Fprintln(w, "a log line")
	}
}

func run(t *testing.T, f *fakeIpsd, token, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "ips")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "s")
	if f != nil {
		if len(f.states) == 0 {
			f.states = []string{"ON"}
		}
		ln, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: f}
		go srv.Serve(ln)
		defer srv.Close()
	}
	var out, errOut bytes.Buffer
	a := &app{
		client: newClient(socket, token), stdin: strings.NewReader(stdin), stdout: &out, stderr: &errOut,
		waitTimeout: 2 * time.Second, offlineGrace: 50 * time.Millisecond, poll: 5 * time.Millisecond,
	}
	code = a.run(context.Background(), args)
	return code, out.String(), errOut.String()
}

func TestStatus(t *testing.T) {
	code, out, _ := run(t, &fakeIpsd{}, "token", "", "status")
	if want := "My[31m server (Rust)\nStatus:  running\nPlayers: 3/50\n"; code != 0 || out != want {
		t.Errorf("%d %q", code, out)
	}
	code, out, _ = run(t, &fakeIpsd{}, "token", "", "status", "--json")
	var s struct{ State string }
	if code != 0 || json.Unmarshal([]byte(out), &s) != nil || s.State != "ON" {
		t.Errorf("%d %q", code, out)
	}
}

func TestExitCodes(t *testing.T) {
	for _, tt := range []struct {
		name  string
		f     *fakeIpsd
		token string
		args  []string
		code  int
		text  string
	}{
		{"no arguments", &fakeIpsd{}, "token", nil, 2, "ips status"},
		{"unknown command", &fakeIpsd{}, "token", []string{"explode"}, 2, "Unknown command"},
		{"unknown flag", &fakeIpsd{}, "token", []string{"start", "--now"}, 2, "option"},
		{"unknown log", &fakeIpsd{}, "token", []string{"logs", "../x"}, 2, "server, install, update"},
		{"empty command", &fakeIpsd{}, "token", []string{"send", " "}, 2, "command is missing"},
		{"two lines", &fakeIpsd{}, "token", []string{"send", "a\nb"}, 1, "one line"},
		{"refused", &fakeIpsd{refuse: "NOT_ONLINE"}, "token", []string{"stop"}, 1, "is not running"},
		{"unknown refusal", &fakeIpsd{refuse: "NEW"}, "token", []string{"stop"}, 1, "from ipsd"},
		{"unavailable", &fakeIpsd{refuse: "UNAVAILABLE"}, "token", []string{"stop"}, 3, "not available right now"},
		{"no session", &fakeIpsd{}, "", []string{"status"}, 3, "session"},
		{"no socket", nil, "token", []string{"status"}, 3, "does not support ips yet"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr := run(t, tt.f, tt.token, "", tt.args...)
			if code != tt.code || !strings.Contains(stderr, tt.text) {
				t.Errorf("%d %q", code, stderr)
			}
		})
	}
	if code, out, _ := run(t, nil, "", "", "start", "--help"); code != 0 || !strings.Contains(out, "ips restart") {
		t.Errorf("help: %d %q", code, out)
	}
}

func TestPowerWait(t *testing.T) {
	for _, tt := range []struct {
		name, command string
		states        []string
		code          int
		text          string
	}{
		{"restart", "restart", []string{"STOPPING", "OFF", "STARTING", "ON"}, 0, "The server is running."},
		{"start with an update", "start", []string{"OFF", "UPDATING", "OFF", "STARTING", "ON"}, 0, "The server is running."},
		{"failed start", "start", []string{"OFF", "STARTING", "OFF"}, 1, "did not start"},
		{"stop", "stop", []string{"STOPPING", "OFF"}, 0, "The server is stopped."},
		{"restart without a stop", "restart", []string{"STOPPING", "ON"}, 1, "still running"},
		{"failed stop", "stop", []string{"STOPPING", "ON"}, 1, "still running"},
		{"too slow", "start", []string{"STARTING"}, 1, "starting"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeIpsd{states: tt.states}
			code, out, stderr := run(t, f, "token", "", tt.command, "--wait")
			if code != tt.code || !strings.Contains(out+stderr, tt.text) {
				t.Errorf("%d %q %q", code, out, stderr)
			}
			if want := fmt.Sprintf(`POST /v1/power {"action":%q}`, strings.ToUpper(tt.command)); f.requests[0] != want {
				t.Errorf("%q", f.requests)
			}
		})
	}
}

// A refused line does not close the console.
func TestConsoleKeepsOpen(t *testing.T) {
	f := &fakeIpsd{}
	dir, err := os.MkdirTemp("", "ips")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: f}
	go srv.Serve(ln)
	defer srv.Close()
	a := &app{client: newClient(filepath.Join(dir, "s"), "token"), stdin: strings.NewReader(strings.Repeat("x", 5000) + "\nsay later\n"), stderr: io.Discard}
	if err := a.sendLines(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 1 || !strings.Contains(f.requests[0], "say later") {
		t.Errorf("%q", f.requests)
	}
}

func TestSendLogsAndConsole(t *testing.T) {
	f := &fakeIpsd{}
	if code, _, stderr := run(t, f, "token", "", "send", "say", "-f", "hi"); code != 0 {
		t.Error(stderr)
	}
	code, out, _ := run(t, f, "token", "", "logs", "install", "-n", "5")
	if code != 0 || out != "a log line\n" {
		t.Errorf("%d %q", code, out)
	}
	if want := []string{`POST /v1/command {"command":"say -f hi"}`, "GET /v1/logs/install?lines=5 "}; fmt.Sprint(f.requests) != fmt.Sprint(want) {
		t.Errorf("%q", f.requests)
	}
	a := &app{client: newClient("", ""), stdin: strings.NewReader("one\n\ntwo"), stderr: io.Discard}
	lines := newLineReader(a.stdin)
	for _, want := range []string{"one", "", "two"} {
		if got, err := lines.next(); got != want || err != nil {
			t.Errorf("%q %v", got, err)
		}
	}
}
