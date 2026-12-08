// Package reap is the init loop of the helpers that hold a container: pause (PID 1 of the pod of a game server) and
// `ips-workspace hold`. A process that is PID 1 of a PID namespace inherits every orphan of the namespace and must
// collect them, or their zombies fill the PID limit of the container.
package reap

import (
	"errors"
	"os"
	"os/signal"
	"syscall"
)

// ignoredSignals end a Go program by default. The kernel protects PID 1 of a namespace only from signals it has no
// handler for, and the Go runtime installs handlers, so a process of the same user (the game, a mod, a workspace shell)
// could end the holder and with it every process of the namespace. They are ignored; only SIGTERM and SIGINT end it.
var ignoredSignals = []os.Signal{syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGPIPE, syscall.SIGALRM}

// Notify subscribes a channel to the signals of Loop and ignores the other signals that would end the process. Call it
// before anything can exit, so that no SIGCHLD is lost.
func Notify() chan os.Signal {
	signal.Ignore(ignoredSignals...)
	signals := make(chan os.Signal, 16)
	signal.Notify(signals, syscall.SIGCHLD, syscall.SIGTERM, syscall.SIGINT)
	return signals
}

// Loop collects exited children on every SIGCHLD and returns on SIGTERM or SIGINT (docker stop, Ctrl+C) or when the
// channel is closed. Children that exited before the call are collected first.
//
// One SIGCHLD can stand for several exits (the kernel and the channel coalesce them), so every SIGCHLD collects all
// exited children.
func Loop(signals <-chan os.Signal) {
	Children()
	for sig := range signals {
		switch sig {
		case syscall.SIGCHLD:
			Children()
		case syscall.SIGTERM, syscall.SIGINT:
			Children()
			return
		}
	}
}

// Children collects every exited child without blocking and returns how many it collected.
func Children() int {
	collected := 0
	for {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil || pid <= 0 {
			return collected
		}
		collected++
	}
}
