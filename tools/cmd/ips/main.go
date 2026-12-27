// ips controls the game server from its workspace (image ipshosting/workspace):
//
//	ips status [--json]
//	ips start|stop|restart [--wait]
//	ips send <command>
//	ips console
//	ips logs [server|install|update] [-f] [-n <lines>]
//
// It talks HTTP to ipsd over the socket that ipsd mounts into the workspace, with the token that ipsd gives every
// session in its environment. ipsd checks the permission of the user for every request.
//
// Exit codes: 0 done, 1 refused or failed, 2 invalid arguments, 3 ipsd is not available.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	exitOK          = 0
	exitRefused     = 1
	exitUsage       = 2
	exitUnavailable = 3
)

const usage = `ips controls your game server from the workspace.

  ips status [--json]             shows whether the server is running
  ips start [--wait]              starts the server
  ips stop [--wait]               stops the server
  ips restart [--wait]            restarts the server
  ips send <command>              sends a command to the console
  ips console                     opens the console (Ctrl+C to exit)
  ips logs [server|install|update] [-f] [-n <lines>]
                                  shows a log, -f follows it

With --wait, ips waits until the server is running or stopped (up to 10 minutes).

Exit codes: 0 done, 1 refused or failed, 2 wrong usage, 3 not available
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := &app{
		client: newClient(socketPath, os.Getenv(tokenEnv)),
		stdin:  os.Stdin, stdout: os.Stdout, stderr: os.Stderr,
		waitTimeout: 10 * time.Minute, offlineGrace: 10 * time.Second, poll: 500 * time.Millisecond,
	}
	os.Exit(a.run(ctx, os.Args[1:]))
}

type app struct {
	client         *client
	stdin          io.Reader
	stdout, stderr io.Writer

	// waitTimeout bounds --wait. A server that is offline for offlineGrace after an action did not start: it is
	// also offline for a moment between an update and the start. The same goes for one that did not stop.
	waitTimeout, offlineGrace, poll time.Duration
}

// usageError is an invalid call.
type usageError string

func (e usageError) Error() string { return string(e) }

func (a *app) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	var err error
	switch name, rest := args[0], args[1:]; name {
	case "help", "-h", "--help":
		fmt.Fprint(a.stdout, usage)
		return exitOK
	case "status":
		err = a.status(ctx, rest)
	case "start", "stop", "restart":
		err = a.power(ctx, name, rest)
	case "send":
		err = a.send(ctx, rest)
	case "console":
		err = a.console(ctx, rest)
	case "logs":
		err = a.logs(ctx, rest)
	default:
		err = usageError("Unknown command: " + name)
	}
	return a.exit(err)
}

// exit prints the error and returns its exit code.
func (a *app) exit(err error) int {
	var wrong usageError
	var refused *refusal
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(a.stdout, usage)
		return exitOK
	case errors.As(err, &wrong):
		fmt.Fprintf(a.stderr, "ips: %s\nSee: ips help\n", wrong)
		return exitUsage
	case errors.Is(err, context.Canceled):
		// Ctrl+C. An action that was sent already still runs.
		return 130
	case errors.As(err, &refused):
		fmt.Fprintf(a.stderr, "ips: %s\n", refused)
		if refused.unavailable() {
			return exitUnavailable
		}
		return exitRefused
	case errors.Is(err, errNoSocket):
		fmt.Fprintf(a.stderr, "ips: %s\n", err)
		return exitUnavailable
	}
	var failed failure
	if errors.As(err, &failed) {
		fmt.Fprintf(a.stderr, "ips: %s\n", failed)
		return exitRefused
	}
	fmt.Fprintf(a.stderr, "ips: The game server is not reachable right now (%v).\n", err)
	return exitUnavailable
}

// failure is an action that ran, but did not reach its goal.
type failure string

func (e failure) Error() string { return string(e) }

// parse parses flags before and after the positional arguments and returns the latter.
func parse(name string, args []string, define func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	define(fs)
	var positional []string
	for {
		if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
			return nil, err
		} else if err != nil {
			return nil, usageError("Unknown or invalid option for ips " + name)
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

var stateLabels = map[string]string{
	"OFF":              "stopped",
	"ON":               "running",
	"STARTING":         "starting",
	"STOPPING":         "stopping",
	"INSTALLING":       "installing",
	"UPDATING":         "updating",
	"VALIDATING":       "validating",
	"BACKING_UP":       "backing up",
	"RESTORING_BACKUP": "restoring a backup",
}

func stateLabel(state string) string {
	if label, ok := stateLabels[state]; ok {
		return label
	}
	return state
}

func (a *app) status(ctx context.Context, args []string) error {
	var asJSON bool
	rest, err := parse("status", args, func(fs *flag.FlagSet) { fs.BoolVar(&asJSON, "json", false, "") })
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError("ips status takes no arguments")
	}
	raw, s, err := a.client.status(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		_, err := fmt.Fprintln(a.stdout, strings.TrimSpace(string(raw)))
		return err
	}
	fmt.Fprintf(a.stdout, "%s (%s)\nStatus:  %s\n", printable(s.Name), printable(s.Game), stateLabel(s.State))
	if s.Players != nil && s.MaxPlayers != nil {
		fmt.Fprintf(a.stdout, "Players: %d/%d\n", *s.Players, *s.MaxPlayers)
	}
	if s.Map != "" {
		fmt.Fprintf(a.stdout, "Map:     %s\n", printable(s.Map))
	}
	if s.Version != "" {
		fmt.Fprintf(a.stdout, "Version: %s\n", printable(s.Version))
	}
	return nil
}

// printable removes control characters: the game reports these texts, and a terminal would run escape sequences.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}

func (a *app) power(ctx context.Context, name string, args []string) error {
	var wait bool
	rest, err := parse(name, args, func(fs *flag.FlagSet) { fs.BoolVar(&wait, "wait", false, "") })
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError("ips " + name + " takes no arguments")
	}
	before, err := a.client.power(ctx, strings.ToUpper(name))
	if err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, map[string]string{
		"start": "The server is starting.", "stop": "The server is stopping.", "restart": "The server is restarting.",
	}[name])
	if !wait {
		return nil
	}
	if name == "stop" {
		if err := a.waitFor(ctx, name, before); err != nil {
			return err
		}
		fmt.Fprintln(a.stdout, "The server is stopped.")
		return nil
	}
	if err := a.waitFor(ctx, name, before); err != nil {
		return err
	}
	fmt.Fprintln(a.stdout, "The server is running.")
	return nil
}

// waitFor waits until the action, which began with the status before, reached its goal.
func (a *app) waitFor(ctx context.Context, action string, before status) error {
	deadline := time.Now().Add(a.waitTimeout)
	target := "ON"
	if action == "stop" {
		target = "OFF"
	}
	// failedSince is since when the status looks like a failed action.
	var failedSince time.Time
	for {
		_, s, err := a.client.status(ctx)
		if err != nil {
			return err
		}
		now := time.Now()
		changed := s.Changes != before.Changes
		// Online again without a start: the stop failed, the old process still runs.
		notStopped := changed && s.State == "ON" && (action == "stop" || action == "restart" && s.Starts == before.Starts)
		switch {
		case changed && s.State == target && !notStopped:
			return nil
		case s.State != "OFF" && !notStopped:
			failedSince = time.Time{}
		case failedSince.IsZero():
			failedSince = now
		case now.Sub(failedSince) < a.offlineGrace:
		case notStopped:
			return failure("The server did not stop and is still running.")
		default:
			return failure("The server did not start. To see why, run: ips logs")
		}
		if now.After(deadline) {
			return failure("The server takes longer than expected, its status is: " + stateLabel(s.State))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(a.poll):
		}
	}
}

func (a *app) send(ctx context.Context, args []string) error {
	// No flags: a console command may contain anything. A leading -- is allowed as usual.
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	command := strings.Join(args, " ")
	if strings.TrimSpace(command) == "" {
		return usageError(`The command is missing, for example: ips send "say Hello"`)
	}
	return a.client.command(ctx, command)
}

func (a *app) logs(ctx context.Context, args []string) error {
	var follow bool
	var lines int
	rest, err := parse("logs", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&follow, "f", false, "")
		fs.IntVar(&lines, "n", 100, "")
	})
	if err != nil {
		return err
	}
	if lines < 0 || lines > 10_000 {
		return usageError("-n needs a number from 0 to 10000")
	}
	name := "server"
	if len(rest) == 1 {
		name = rest[0]
	}
	if len(rest) > 1 || name != "server" && name != "install" && name != "update" {
		return usageError("Available logs: server, install, update")
	}
	return a.copyLog(ctx, name, lines, follow)
}

// copyLog prints a log. A followed one ends with an error unless the user ended it.
func (a *app) copyLog(ctx context.Context, name string, lines int, follow bool) error {
	body, err := a.client.logs(ctx, name, lines, follow)
	if err != nil {
		return err
	}
	defer body.Close()
	if follow {
		_, err = io.Copy(a.stdout, body)
	} else {
		// Read at once: ipsd closes the connection of a client that stops reading, e.g. behind a pager.
		var b []byte
		if b, err = io.ReadAll(body); err == nil {
			_, err = a.stdout.Write(b)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil && follow {
		return failure("The connection was closed.")
	}
	return err
}

// console shows the server log and sends every line of stdin as a command, until the user ends it.
func (a *app) console(ctx context.Context, args []string) error {
	if len(args) > 0 {
		return usageError("ips console takes no arguments")
	}
	_, s, err := a.client.status(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.stderr, "Console of %s (%s). Press Ctrl+C to exit.\n", printable(s.Name), stateLabel(s.State))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 2)
	go func() { ended <- a.copyLog(ctx, "server", 50, true) }()
	go func() { ended <- a.sendLines(ctx) }()
	err = <-ended
	if errors.Is(err, context.Canceled) {
		// Ctrl+C is the normal end here.
		return nil
	}
	return err
}

func (a *app) sendLines(ctx context.Context) error {
	lines := newLineReader(a.stdin)
	for {
		line, err := lines.next()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		err = a.client.command(ctx, line)
		var refused *refusal
		var invalid failure
		if errors.As(err, &refused) && !refused.unavailable() || errors.As(err, &invalid) {
			// E.g. the server is offline or the line is too long: the console stays open.
			fmt.Fprintf(a.stderr, "ips: %s\n", err)
		} else if err != nil {
			return err
		}
	}
}

// status is the status of the game server.
type status struct {
	Name       string `json:"name"`
	Game       string `json:"game"`
	State      string `json:"state"`
	Changes    uint64 `json:"changes"`
	Starts     uint64 `json:"starts"`
	Players    *int   `json:"players"`
	MaxPlayers *int   `json:"maxPlayers"`
	Map        string `json:"map"`
	Version    string `json:"version"`
}

func decodeStatus(raw []byte) (status, error) {
	var s status
	err := json.Unmarshal(raw, &s)
	return s, err
}
