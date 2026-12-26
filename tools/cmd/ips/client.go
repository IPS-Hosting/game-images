package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

const (
	// socketPath is where ipsd mounts its socket.
	socketPath = "/run/ips/ips.sock"
	// tokenEnv has the token of the session.
	tokenEnv = "IPS_WORKSPACE_TOKEN"
	// requestTimeout bounds every request except a followed log; ipsd waits a minute for an action.
	requestTimeout = 75 * time.Second
	maxLine        = 4096
)

// errNoSocket means that ipsd on the machine does not know the command yet.
var errNoSocket = errors.New("Diese Maschine unterstützt ips noch nicht. Ist es deine eigene Maschine, aktualisiere sie im Webinterface.")

// refusal is an error answer of ipsd.
type refusal struct {
	Code    string `json:"code"`
	Message string `json:"error"`
}

var refusalTexts = map[string]string{
	"NOT_ONLINE":                "Der Server läuft nicht.",
	"NOT_OFFLINE":               "Der Server ist nicht gestoppt.",
	"NOT_INSTALLED":             "Der Server ist noch nicht installiert.",
	"COMMANDS_NOT_SUPPORTED":    "Dieses Spiel nimmt keine Befehle über die Konsole an.",
	"DISK_FULL":                 "Der Speicherplatz des Servers ist voll.",
	"EXPIRED":                   "Der Server ist abgelaufen.",
	"BUSY":                      "Gerade läuft ein Backup, eine Installation oder ein Update. Versuch es danach noch einmal.",
	"MOVE_IN_PROGRESS":          "Der Server zieht gerade um.",
	"GAME_CHANGE_IN_PROGRESS":   "Das Spiel des Servers wird gerade gewechselt.",
	"GAME_SERVER_PORTS_PENDING": "Der Server wird gerade an eine neue Version des Spiels angepasst. Versuch es in ein paar Minuten noch einmal.",
	"TOO_MANY_REQUESTS":         "Zu viele Anfragen. Warte kurz und versuch es noch einmal.",
	"FORBIDDEN":                 "Dafür fehlt dir die Berechtigung.",
	"NO_LOG":                    "Dieses Log gibt es bei deinem Server nicht.",
	"NO_SESSION":                "Diese Sitzung ist nicht mehr gültig. Öffne den Workspace neu.",
	"UNAVAILABLE":               "Das geht gerade nicht. Versuch es gleich noch einmal.",
}

func (r *refusal) Error() string {
	if text, ok := refusalTexts[r.Code]; ok {
		return text
	}
	if r.Message != "" {
		return printable(r.Message)
	}
	return refusalTexts["UNAVAILABLE"]
}

func (r *refusal) unavailable() bool {
	return r.Code == "UNAVAILABLE" || r.Code == "NO_SESSION" || r.Code == ""
}

type client struct {
	token string
	http  *http.Client
}

func newClient(socket, token string) *client {
	return &client{token: token, http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}}}
}

// do sends a request and returns the body of a successful answer.
func (c *client) do(ctx context.Context, method, path string, body any) (io.ReadCloser, error) {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://ipsd"+path, payload)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, errNoSocket
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled):
		return nil, context.Canceled
	case errors.Is(err, syscall.ECONNREFUSED):
		return nil, &refusal{Code: "UNAVAILABLE"}
	case err != nil:
		return nil, err
	}
	if res.StatusCode < 300 {
		return res.Body, nil
	}
	defer res.Body.Close()
	r := &refusal{}
	_ = json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(r)
	return nil, r
}

func (c *client) read(ctx context.Context, method, path string, body any) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := c.do(ctx, method, path, body)
	if err != nil {
		return nil, err
	}
	defer res.Close()
	return io.ReadAll(res)
}

func (c *client) status(ctx context.Context) (raw []byte, s status, err error) {
	raw, err = c.read(ctx, http.MethodGet, "/v1/status", nil)
	if err == nil {
		s, err = decodeStatus(raw)
	}
	return raw, s, err
}

// power returns the status from before the action.
func (c *client) power(ctx context.Context, action string) (status, error) {
	raw, err := c.read(ctx, http.MethodPost, "/v1/power", map[string]string{"action": action})
	if err != nil {
		return status{}, err
	}
	return decodeStatus(raw)
}

func (c *client) command(ctx context.Context, command string) error {
	if len(command) > maxLine || strings.ContainsAny(command, "\r\n") {
		return failure(fmt.Sprintf("Ein Befehl ist eine Zeile mit höchstens %d Zeichen.", maxLine))
	}
	_, err := c.read(ctx, http.MethodPost, "/v1/command", map[string]string{"command": command})
	return err
}

func (c *client) logs(ctx context.Context, name string, lines int, follow bool) (io.ReadCloser, error) {
	path := fmt.Sprintf("/v1/logs/%s?lines=%d", name, lines)
	if follow {
		path += "&follow=1"
	}
	return c.do(ctx, http.MethodGet, path, nil)
}

// lineReader reads lines of any length.
type lineReader struct{ r *bufio.Reader }

func newLineReader(r io.Reader) lineReader { return lineReader{bufio.NewReader(r)} }

func (l lineReader) next() (string, error) {
	line, err := l.r.ReadString('\n')
	if line != "" && errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}
