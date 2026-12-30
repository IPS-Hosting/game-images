// Package integrationtest connects the integration engine to a container of a game image, e.g. one that
// `cartridge test -keep` left running. It is a development tool: it runs against a real server what ipsd does later.
package integrationtest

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
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorcon/rcon"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/integration"
)

// Host is an integration.Host for a running container.
type Host struct {
	Command   string // docker or podman
	Container string
	Socket    string // the API socket of the engine, for the stdin of the container

	definition *cartridge.Definition
	values     integration.Values
	password   string // of a console over RCON
	ip         string
	line       func(string, time.Time) bool
}

// New inspects the container and reads its settings from its environment, like the runner does.
func New(ctx context.Context, command, socket, container string, d *cartridge.Definition) (*Host, error) {
	h := &Host{Command: command, Socket: socket, Container: container, definition: d}
	out, err := h.engine(ctx, nil, "inspect", container)
	if err != nil {
		return nil, err
	}
	var inspected []struct {
		State  struct{ Running bool }
		Config struct{ Env []string }

		NetworkSettings struct {
			Networks map[string]struct{ IPAddress string }
		}
	}
	if err := json.Unmarshal(out, &inspected); err != nil || len(inspected) != 1 {
		return nil, fmt.Errorf("cannot inspect %s: %w", container, err)
	}
	for _, network := range inspected[0].NetworkSettings.Networks {
		h.ip = network.IPAddress
	}
	values := cartridge.DefaultValues(d)
	for _, env := range inspected[0].Config.Env {
		name, value, _ := strings.Cut(env, "=")
		for _, setting := range d.Settings {
			if cartridge.EnvName(setting.Key) == name {
				values.Settings[setting.Key] = value
			}
		}
	}
	h.values = integration.Values{Settings: cartridge.ResolveSettings(d, values), Ports: values.Ports, IPv4: h.ip}
	h.password = h.values.Settings[d.Run.Console.PasswordSetting]
	return h, nil
}

// Follow passes the console of the container to the engine until ctx ends.
func (h *Host) Follow(ctx context.Context, e *integration.Engine) error {
	h.line = e.ConsoleLine
	cmd := exec.CommandContext(ctx, h.Command, "logs", "-f", h.Container)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		scanner := bufio.NewScanner(pipe)
		scanner.Buffer(nil, 1<<20)
		for scanner.Scan() {
			e.ConsoleLine(ansi.ReplaceAllString(scanner.Text(), ""), time.Now())
		}
		_ = cmd.Wait()
	}()
	return nil
}

var ansi = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_=>])`)

func (h *Host) engine(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, h.Command, args...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", h.Command, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// shell runs a script in the data directory of the container. Arguments are never part of the script.
func (h *Host) shell(stdin io.Reader, script string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return h.engine(ctx, stdin, append([]string{"exec", "-i", "-w", h.definition.Run.DataPath, h.Container, "sh", "-c", script, "sh"}, args...)...)
}

// Values implements integration.Host.
func (h *Host) Values() integration.Values { return h.values }

// Address implements integration.Host.
func (h *Host) Address(_ context.Context, port int) (string, error) {
	if h.ip == "" {
		return "", errors.New("the container has no address")
	}
	return net.JoinHostPort(h.ip, strconv.Itoa(port)), nil
}

// SendCommand implements integration.Host: over the stdin of the container or over RCON, like the console of the game.
func (h *Host) SendCommand(ctx context.Context, command string) error {
	if h.definition.Run.Console.Via == cartridge.ConsoleRcon {
		address, err := h.Address(ctx, h.values.Ports[h.definition.Run.Console.Port].Container)
		if err != nil {
			return err
		}
		conn, err := rcon.Dial(address, h.password)
		if err != nil {
			return err
		}
		defer conn.Close()
		answer, err := conn.Execute(command)
		for _, line := range strings.Split(answer, "\n") {
			h.line(line, time.Now())
		}
		return err
	}
	conn, err := net.Dial("unix", h.Socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Fprintf(conn, "POST /containers/%s/attach?stream=1&stdin=1 HTTP/1.1\r\nHost: engine\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: 0\r\n\r\n", h.Container)
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusSwitchingProtocols && res.StatusCode != http.StatusOK {
		return fmt.Errorf("attach: %s", res.Status)
	}
	_, err = conn.Write([]byte(command + "\n"))
	// The engine reads the stdin of the container from this connection: closing at once can lose the command.
	time.Sleep(200 * time.Millisecond)
	return err
}

// ReadFile implements integration.Host.
func (h *Host) ReadFile(name string, limit int64) ([]byte, time.Time, error) {
	entries, err := h.Glob(name)
	if err != nil || len(entries) != 1 {
		return nil, time.Time{}, fmt.Errorf("%s: not found (%w)", name, err)
	}
	content, err := h.shell(nil, `tail -c "$2" -- "$1"`, name, strconv.FormatInt(limit, 10))
	return content, entries[0].Modified, err
}

// Glob implements integration.Host.
func (h *Host) Glob(pattern string) ([]integration.Entry, error) {
	// Only the base directory is given to find, the pattern is matched here.
	base := pattern
	for strings.ContainsAny(base, "*?[") {
		base = path.Dir(base)
	}
	depth := strings.Count(strings.TrimPrefix(pattern, base), "/")
	if base == "." {
		depth++
	}
	out, err := h.shell(nil, `[ -e "$1" ] || exit 0; find "$1" -mindepth "$2" -maxdepth "$2" -printf '%y|%s|%T@|%p\n'`, base, strconv.Itoa(depth))
	if err != nil {
		return nil, err
	}
	var entries []integration.Entry
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "|", 4)
		if len(parts) != 4 || parts[0] != "f" && parts[0] != "d" {
			continue
		}
		name := strings.TrimPrefix(parts[3], "./")
		if ok, _ := path.Match(pattern, name); !ok && name != pattern {
			continue
		}
		size, _ := strconv.ParseInt(parts[1], 10, 64)
		seconds, _ := strconv.ParseFloat(parts[2], 64)
		entries = append(entries, integration.Entry{Path: name, Size: size, Modified: time.UnixMilli(int64(seconds * 1000)), Dir: parts[0] == "d"})
	}
	return entries, nil
}

// WriteFile implements integration.Host.
func (h *Host) WriteFile(name string, content []byte) error {
	_, err := h.shell(bytes.NewReader(content), `mkdir -p -- "$(dirname -- "$1")" && cat > "$1"`, name)
	return err
}

// Remove implements integration.Host.
func (h *Host) Remove(name string) error {
	_, err := h.shell(nil, `rm -rf -- "$1"`, name)
	return err
}

// Copy implements integration.Host.
func (h *Host) Copy(from, to string) error {
	_, err := h.shell(nil, `rm -rf -- "$2" && cp -a -- "$1" "$2"`, from, to)
	return err
}
