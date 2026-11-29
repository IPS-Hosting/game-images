//go:build linux

package ipsinit

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"syscall"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

// Main is the entry point of the ips-init binary. It returns the exit code of the process.
//
//	ips-init start <plan>          apply config files and pre-start hooks, then run the game process as PID 1
//	ips-init hooks <plan>          apply the file operations only (post-install hooks)
//	ips-init standalone            run the game of the standalone image (install, settings from env, start)
//	ips-init snapshot-env <file>   record the environment of the image (build step of the standalone image)
func Main(args []string) int {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{})).With(slog.String("component", "ips-init"))
	switch {
	case len(args) == 1 && args[0] == "standalone":
		return Standalone(log)
	case len(args) == 2 && args[0] == "snapshot-env":
		if err := snapshotEnv(args[1]); err != nil {
			log.Error("failed to record the image environment", slog.Any("error", err))
			return 1
		}
		return 0
	case len(args) == 2 && (args[0] == "start" || args[0] == "hooks"):
	default:
		log.Error("usage: ips-init start|hooks <plan> | standalone | snapshot-env <file>")
		return 2
	}

	plan, err := ReadPlan(args[1])
	if err != nil {
		log.Error("failed to read the plan", slog.Any("error", err))
		return 1
	}
	if err := prepare(plan, log); err != nil {
		log.Error("failed to prepare the data directory", slog.Any("error", err))
		return 1
	}
	if args[0] == "hooks" {
		return 0
	}

	code, err := runAsInit(plan)
	if err != nil {
		log.Error("failed to run the game process", slog.Any("error", err))
		return 1
	}
	return code
}

// prepare applies the file operations of the plan and creates the working directory.
func prepare(plan *Plan, log *slog.Logger) error {
	root, err := os.OpenRoot(plan.DataPath)
	if err != nil {
		return err
	}
	defer root.Close()

	if err := Apply(root, plan, log); err != nil {
		return err
	}
	workingDir, err := plan.relativeWorkingDir()
	if err != nil {
		return err
	}
	return root.MkdirAll(workingDir, 0o755)
}

// runAsInit starts the command of the plan and waits for it as PID 1 (see supervise). The engine (ipsd) sends the
// stop command itself, so signals are forwarded unchanged.
func runAsInit(plan *Plan) (int, error) {
	return supervise(process{Command: plan.Command, Dir: plan.WorkingDir, Env: os.Environ()})
}

// process is a child process of ips-init.
type process struct {
	Command []string
	Dir     string
	Env     []string
	// Stop translates the first SIGTERM or SIGINT (docker stop, Ctrl+C) into the graceful stop of the definition:
	// the stop signal, or the stop command written to the stdin of the process. nil forwards every signal unchanged.
	Stop *cartridge.Stop
}

// stopSignals maps the stop signals of the schema.
var stopSignals = map[string]syscall.Signal{
	"SIGTERM": syscall.SIGTERM, "SIGINT": syscall.SIGINT, "SIGQUIT": syscall.SIGQUIT, "SIGHUP": syscall.SIGHUP,
	"SIGKILL": syscall.SIGKILL,
}

// supervise starts the process and waits for it while acting as PID 1:
//   - every signal ips-init receives (docker stop, docker kill, window size changes) is forwarded to the process,
//     the first SIGTERM/SIGINT translated by p.Stop;
//   - orphaned processes are reaped, so that zombies do not exhaust the PID limit of the container;
//   - the exit code of the process becomes the exit code (128+n for signal n).
func supervise(p process) (int, error) {
	if len(p.Command) == 0 {
		return 0, errors.New("no command")
	}

	// Subscribe before starting the child, so that no signal is lost in between.
	signals := make(chan os.Signal, 32)
	signal.Notify(signals)
	defer signal.Stop(signals)

	executable, err := lookPath(p.Command[0], p.Dir)
	if err != nil {
		return 0, err
	}
	files := []*os.File{os.Stdin, os.Stdout, os.Stderr}
	var stdin *os.File
	if p.Stop != nil && p.Stop.Via == cartridge.StopCommand {
		// The stop command needs a writable stdin of the process. The console of the container (docker attach) is
		// copied into the same pipe. The pipe stays open at the end of the console input: some servers stop on EOF.
		reader, writer, err := os.Pipe()
		if err != nil {
			return 0, err
		}
		defer writer.Close()
		files[0], stdin = reader, writer
		go func() { _, _ = io.Copy(writer, os.Stdin) }()
	}
	child, err := os.StartProcess(executable, p.Command, &os.ProcAttr{Dir: p.Dir, Env: p.Env, Files: files})
	if stdin != nil {
		files[0].Close()
	}
	if err != nil {
		return 0, fmt.Errorf("failed to start %s: %w", p.Command[0], err)
	}

	// A full signal channel drops signals. The ticker makes sure that a lost SIGCHLD never leaves ips-init waiting for a
	// process that already exited.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	stopping := false
	for {
		var sig os.Signal
		select {
		case sig = <-signals:
		case <-ticker.C:
			sig = syscall.SIGCHLD
		}
		switch {
		case sig == syscall.SIGCHLD:
			if code, exited := reap(child.Pid); exited {
				return code, nil
			}
		case sig == syscall.SIGURG:
			// Used by the Go runtime for goroutine preemption, never meant for the process.
		case p.Stop != nil && !stopping && (sig == syscall.SIGTERM || sig == syscall.SIGINT):
			stopping = true
			if stdin != nil {
				_, _ = io.WriteString(stdin, p.Stop.Command+"\n")
			} else if translated, ok := stopSignals[p.Stop.Signal]; ok {
				_ = child.Signal(translated)
			} else {
				_ = child.Signal(sig)
			}
		default:
			_ = child.Signal(sig)
		}
	}
}

// reap collects all exited child processes. It reports the exit code once the game process exited.
func reap(pid int) (int, bool) {
	for {
		var status syscall.WaitStatus
		reaped, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		if err != nil || reaped <= 0 {
			return 0, false
		}
		if reaped != pid {
			continue
		}
		switch {
		case status.Exited():
			return status.ExitStatus(), true
		case status.Signaled():
			return 128 + int(status.Signal()), true
		}
	}
}

// lookPath resolves the executable like a shell: names with a slash are resolved relative to the working directory,
// other names through PATH.
func lookPath(name string, workingDir string) (string, error) {
	if name == "" {
		return "", errors.New("empty command")
	}
	if path.IsAbs(name) {
		return name, nil
	}
	for i := 0; i < len(name); i++ {
		if name[i] == '/' {
			return path.Join(workingDir, name), nil
		}
	}
	return exec.LookPath(name)
}
