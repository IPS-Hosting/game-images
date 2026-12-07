package reap

import (
	"os"
	"syscall"
	"testing"
)

// Signals that end a Go program by default are ignored by the holders, so a process of the same user cannot end PID 1
// of the pod (and with it the game) with them.
func TestNotifyIgnoresFatalSignals(t *testing.T) {
	signals := Notify()
	defer func() { _ = signals }()
	for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2} {
		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
	}
	// Reaching this line means none of them ended the test process.
}
