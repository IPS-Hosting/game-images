package query

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

func TestApplyPattern(t *testing.T) {
	var result Result
	output := "hostname: My Server\nversion : 1.2.3\nmap     : de_dust2\nplayers : 3 humans, 0 bots (16 max)\n"
	pattern := `hostname: (?P<name>.+)\n(?s:.*)map\s*: (?P<map>\S+)(?s:.*)players : (?P<players>\d+) humans.*\((?P<maxPlayers>\d+) max\)`
	if err := applyPattern(&result, pattern, output, true); err != nil {
		t.Fatal(err)
	}
	if result.Name != "My Server" || result.Map != "de_dust2" || result.Players != 3 || result.MaxPlayers != 16 {
		t.Fatalf("unexpected result %+v", result)
	}
	if err := applyPattern(&result, `nomatch (?P<name>x)`, output, true); err == nil {
		t.Fatal("a pattern without a match succeeded")
	}
}

func TestURLKeepsTheHost(t *testing.T) {
	q := &cartridge.PlanQuery{Protocol: cartridge.QueryHTTP, Port: &cartridge.PortInfo{Exposed: 8080}}
	for path, ok := range map[string]bool{"/info?x=1": true, "//evil.example/": false, "http://evil.example/": false, "info": false} {
		q.Path = path
		got, err := URL("127.0.0.1", q)
		if (err == nil) != ok {
			t.Fatalf("%s: %q %v", path, got, err)
		}
		if ok && got != "http://127.0.0.1:8080"+path {
			t.Fatalf("%s: got %q", path, got)
		}
	}
}

func TestRunHTTPWithBasicAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, ok := r.BasicAuth(); !ok || user != "admin" || password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"info":{"name":"Eco","online":["a","b"],"max":10}}`))
	}))
	defer server.Close()
	host, portText, _ := net.SplitHostPort(server.Listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	q := &cartridge.PlanQuery{
		Protocol: cartridge.QueryHTTP, Port: &cartridge.PortInfo{Exposed: port}, Path: "/", User: "admin", Password: "secret",
		Paths: &cartridge.QueryPaths{Name: "info.name", Players: "info.online", MaxPlayers: "info.max"},
	}
	result, err := Run(context.Background(), host, q)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "Eco" || result.Players != 2 || result.MaxPlayers != 10 {
		t.Fatalf("unexpected result %+v", result)
	}
	q.Password = "wrong"
	if _, err := Run(context.Background(), host, q); err == nil {
		t.Fatal("wrong credentials accepted")
	}
	if _, err := Run(context.Background(), host, &cartridge.PlanQuery{Protocol: cartridge.QueryNone}); err != ErrNoQuery {
		t.Fatalf("expected ErrNoQuery, got %v", err)
	}
}

func TestSendRconReportsWhatWasNotSent(t *testing.T) {
	if err := SendRcon("127.0.0.1", 1, "", "stop"); !errors.Is(err, ErrRconNotSent) {
		t.Fatalf("no password: %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	if err := SendRcon("127.0.0.1", uint16(port), "secret", "stop"); !errors.Is(err, ErrRconNotSent) {
		t.Fatalf("closed port: %v", err)
	}
}
