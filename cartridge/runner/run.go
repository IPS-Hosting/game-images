//go:build linux

package runner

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
	"github.com/ips-hosting/game-images/cartridge/query"
)

// prSetChildSubreaper is PR_SET_CHILD_SUBREAPER of prctl(2). The syscall package defines it only for some
// architectures (not for amd64), and its value is the same on all of them.
const prSetChildSubreaper = 36

// Init is `cartridge init <plan>`, the entrypoint of game containers of a driver: it applies
// the config files and pre-start hooks of the plan file, then runs the game process as its child while it stays PID 1
// (or a subreaper, see supervise) and returns its exit code.
func Init(planFile string, log *slog.Logger) (int, error) {
	plan, err := ReadPlan(planFile)
	if err != nil {
		return 0, fmt.Errorf("failed to read the plan: %w", err)
	}
	if err := prepare(plan, log); err != nil {
		return 0, fmt.Errorf("failed to prepare the data directory: %w", err)
	}
	code, err := runAsInit(plan, log)
	if err != nil {
		return 0, fmt.Errorf("failed to run the game process: %w", err)
	}
	return code, nil
}

// Hooks is `cartridge hooks <plan>`: it applies the file operations of the plan file only
// (post-install hooks in a container of the runtime image).
func Hooks(planFile string, log *slog.Logger) error {
	plan, err := ReadPlan(planFile)
	if err != nil {
		return fmt.Errorf("failed to read the plan: %w", err)
	}
	if err := prepare(plan, log); err != nil {
		return fmt.Errorf("failed to prepare the data directory: %w", err)
	}
	return nil
}

// prepare applies the file operations of the plan and creates the working directory.
func prepare(plan *Plan, log *slog.Logger) error {
	root, err := os.OpenRoot(plan.DataPath)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, mods := range plan.Mods {
		if mods.Provider == cartridge.ModProviderSteamWorkshop {
			// Problems with mods never keep the server from starting (SPEC §11).
			linkWorkshop(root, mods, slogLog{log})
		}
	}
	if err := Apply(root, plan, log); err != nil {
		return err
	}
	workingDir, err := plan.relativeWorkingDir()
	if err != nil {
		return err
	}
	return root.MkdirAll(workingDir, 0o755)
}

// runAsInit starts the command of the plan and waits for it as PID 1 or a subreaper (see supervise). The runner also
// does the graceful stop of the definition, so a driver only sends SIGTERM (SPEC §12).
func runAsInit(plan *Plan, log *slog.Logger) (int, error) {
	return supervise(process{Command: plan.Command, Dir: plan.WorkingDir, Env: os.Environ(), Stop: plan.Stop, Console: plan.Console, Log: log})
}

// process is a child process of the runner.
type process struct {
	Command []string
	Dir     string
	Env     []string
	// Stop turns the first SIGTERM or SIGINT (docker stop, a Kubernetes pod deletion, Ctrl+C) into the graceful stop of
	// the definition: the stop command over the console (stdin or RCON) or the stop signal. After Stop.TimeoutSeconds
	// the process is killed. nil forwards every signal unchanged.
	Stop *cartridge.Stop
	// Console is where the stop command goes: stdin of the process, or RCON on its container port.
	Console *cartridge.PlanConsole
	Log     *slog.Logger
}

// stopCommandOnStdin reports whether the stop command of p goes to the stdin of the process.
func (p process) stopCommandOnStdin() bool {
	return p.Stop != nil && p.Stop.Via == cartridge.StopCommand && (p.Console == nil || p.Console.Via != cartridge.ConsoleRcon)
}

// stopTimeout is the time the process gets for its graceful stop.
func (p process) stopTimeout() time.Duration {
	if p.Stop == nil || p.Stop.TimeoutSeconds <= 0 {
		return 10 * time.Second
	}
	return time.Duration(p.Stop.TimeoutSeconds) * time.Second
}

// stopSignals maps the stop signals of the schema.
var stopSignals = map[string]syscall.Signal{
	"SIGTERM": syscall.SIGTERM, "SIGINT": syscall.SIGINT, "SIGQUIT": syscall.SIGQUIT, "SIGHUP": syscall.SIGHUP,
	"SIGKILL": syscall.SIGKILL,
}

// supervise starts the process and waits for it while acting as PID 1, or as a subreaper when it is not PID 1
// (becomeSubreaper):
//   - every signal the runner receives (docker stop, docker kill, window size changes) is forwarded to the process,
//     the first SIGTERM/SIGINT translated by p.Stop;
//   - orphaned processes are reaped, so that zombies do not exhaust the PID limit of the container;
//   - the exit code of the process becomes the exit code (128+n for signal n).
func supervise(p process) (int, error) {
	if len(p.Command) == 0 {
		return 0, errors.New("no command")
	}

	if p.Log == nil {
		p.Log = slog.Default()
	}
	if err := becomeSubreaper(); err != nil {
		p.Log.Warn("cartridge: orphans of the game are not reaped by the runner: " + err.Error())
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
	var stdin io.Writer
	var sys *syscall.SysProcAttr
	if p.stopCommandOnStdin() {
		// The stop command needs a writable stdin of the process: a pseudo terminal, like the terminal of the container
		// that a game without a stop command on stdin gets. The console of the container (docker attach) is copied into
		// it. It stays open at the end of the console input: some servers stop on EOF.
		enterCR := p.Console != nil && p.Console.Enter == cartridge.EnterCR
		master, slave, err := openPty(enterCR)
		if err == nil {
			if p.Console != nil && p.Console.Controlling {
				// The game reads its console from /dev/tty (Rust): the terminal is also its controlling terminal, in a
				// session of its own.
				sys = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
			}
			defer master.Close()
			files[0], stdin = slave, enterWriter{master}
			// The echo of the terminal is not part of the server log.
			go func() { _, _ = io.Copy(io.Discard, master) }()
		} else {
			p.Log.Warn("cartridge: no pseudo terminal for the console (" + err.Error() + "), using a pipe")
			reader, writer, err := os.Pipe()
			if err != nil {
				return 0, err
			}
			defer writer.Close()
			files[0], stdin = reader, writer
			if enterCR {
				stdin = enterWriter{writer}
			}
		}
		go func() { _, _ = io.Copy(stdin, os.Stdin) }()
	}
	child, err := os.StartProcess(executable, p.Command, &os.ProcAttr{Dir: p.Dir, Env: p.Env, Files: files, Sys: sys})
	if stdin != nil {
		files[0].Close()
	}
	if err != nil {
		return 0, fmt.Errorf("failed to start %s: %w", p.Command[0], err)
	}

	// A full signal channel drops signals. The ticker makes sure that a lost SIGCHLD never leaves the runner waiting for a
	// process that already exited.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	stopping := false
	var kill <-chan time.Time
	for {
		var sig os.Signal
		select {
		case sig = <-signals:
		case <-ticker.C:
			sig = syscall.SIGCHLD
		case <-kill:
			// The game did not stop in time (SPEC §12).
			p.Log.Warn(fmt.Sprintf("cartridge: the game did not stop within %s, killing it", p.stopTimeout()))
			_ = child.Signal(syscall.SIGKILL)
			kill = nil
			continue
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
			kill = time.After(p.stopTimeout())
			p.stop(child, stdin, sig)
		default:
			_ = child.Signal(sig)
		}
	}
}

// stop starts the graceful stop of the definition: the stop command over the console, or the stop signal. A stop
// command that cannot be sent (RCON not reachable, wrong password) falls back to the stop signal, so the game still
// gets the chance to save.
func (p process) stop(child *os.Process, stdin io.Writer, received os.Signal) {
	signalStop := func() {
		if translated, ok := stopSignals[p.Stop.Signal]; ok {
			_ = child.Signal(translated)
		} else {
			_ = child.Signal(received)
		}
	}
	if p.Stop.Via != cartridge.StopCommand {
		signalStop()
		return
	}
	if stdin != nil {
		for _, command := range p.Stop.Commands {
			_, _ = io.WriteString(stdin, command+"\n")
		}
		return
	}
	// RCON listens in the same network namespace: the container port on the loopback address. The game may close the
	// connection while it stops, so only a failed connection counts as failure.
	go func() {
		if err := sendRcon(p.Console, p.Stop.Commands); err != nil {
			p.Log.Warn("cartridge: the stop command could not be sent over RCON, sending " + p.Stop.Signal + " instead: " + err.Error())
			signalStop()
		}
	}()
}

// sendRcon sends the commands over the RCON console of the start plan, one after another: RCON answers a command when
// the game has run it, so a save finishes before the quit. Only an error before a command was sent counts: the game may
// close the connection while it stops.
func sendRcon(console *cartridge.PlanConsole, commands []string) error {
	if console == nil || console.Port == nil || console.Port.Container <= 0 || console.Port.Container > 65535 {
		return errors.New("no RCON port")
	}
	for _, command := range commands {
		err := rconSend("127.0.0.1", uint16(console.Port.Container), console.Password, command)
		if err != nil && errors.Is(err, query.ErrRconNotSent) {
			return err
		}
	}
	return nil
}

// rconSend sends one RCON command (a variable for tests).
var rconSend = query.SendRcon

// becomeSubreaper makes the runner the reaper of the orphans of its descendants when it is not PID 1. In the pod of the
// platform, PID 1 is the infra container (ipshosting/pause) and the game container joins its PID namespace. Without
// this, a process that the game daemonizes would be reparented to the infra container, and the runner would no longer
// see it; as a subreaper, the runner collects it as it would as PID 1 (reap). Setting it again is harmless.
func becomeSubreaper() error {
	if os.Getpid() == 1 {
		return nil
	}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); errno != 0 {
		return fmt.Errorf("prctl(PR_SET_CHILD_SUBREAPER): %w", errno)
	}
	return nil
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
