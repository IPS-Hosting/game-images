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
var errNoSocket = errors.New("This machine does not support ips yet. If it is your own machine, update it in the web interface.")

// refusal is an error answer of ipsd.
type refusal struct {
	Code    string `json:"code"`
	Message string `json:"error"`
}

var refusalTexts = map[string]string{
	"NOT_ONLINE":                "The server is not running.",
	"NOT_OFFLINE":               "The server is not stopped.",
	"NOT_INSTALLED":             "The server is not installed yet.",
	"COMMANDS_NOT_SUPPORTED":    "This game does not accept console commands.",
	"DISK_FULL":                 "The disk space of the server is full.",
	"EXPIRED":                   "The server has expired.",
	"BUSY":                      "A backup, an installation or an update is running. Try again when it is done.",
	"MOVE_IN_PROGRESS":          "The server is being moved.",
	"GAME_CHANGE_IN_PROGRESS":   "The game of the server is being changed.",
	"GAME_SERVER_PORTS_PENDING": "The server is being adapted to a new version of the game. Try again in a few minutes.",
	"TOO_MANY_REQUESTS":         "Too many requests. Wait a moment and try again.",
	"FORBIDDEN":                 "You do not have the permission for this.",
	"NO_LOG":                    "Your server does not have this log.",
	"NO_SESSION":                "This session is no longer valid. Open the workspace again.",
	"UNAVAILABLE":               "This is not available right now. Try again in a moment.",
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
		return failure(fmt.Sprintf("A command is one line of up to %d bytes.", maxLine))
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
