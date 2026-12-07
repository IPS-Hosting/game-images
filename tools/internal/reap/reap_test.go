package reap

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestLoopReturnsOnTermAndInt(t *testing.T) {
	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGINT} {
		signals := make(chan os.Signal, 2)
		signals <- syscall.SIGHUP // ignored
		signals <- sig
		done := make(chan struct{})
		go func() { Loop(signals); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("Loop did not return on %v", sig)
		}
	}
}

func TestLoopReturnsWhenTheChannelCloses(t *testing.T) {
	signals := make(chan os.Signal)
	close(signals)
	Loop(signals) // returns
}

// A child that exits becomes a zombie until it is collected; Loop collects it on SIGCHLD.
func TestLoopCollectsExitedChildren(t *testing.T) {
	signals := Notify()
	defer signal.Stop(signals)

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnv+"=exit")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid

	done := make(chan struct{})
	go func() { Loop(signals); close(done) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		// A zombie still accepts signal 0; once Loop collected it, the pid is gone. The test must not wait for the
		// child itself, or it would collect it instead of Loop.
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child %d was not collected (wait4: %v)", pid, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Loop did not return on SIGTERM")
	}
}

const helperEnv = "IPS_TOOLS_REAP_HELPER"

// TestHelperProcess is the child of the tests (selected by IPS_TOOLS_REAP_HELPER):
//
//	exit          exit at once
//	sleep         sleep 500 ms, then exit
//	spawn-orphan  start a "sleep" child, print its pid and exit without waiting for it
func TestHelperProcess(t *testing.T) {
	switch os.Getenv(helperEnv) {
	case "":
		return
	case "exit":
		os.Exit(0)
	case "sleep":
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	case "spawn-orphan":
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperEnv+"=sleep")
		// No stdout: the orphan must not keep the pipe of the test open.
		if err := cmd.Start(); err != nil {
			os.Exit(1)
		}
		os.Stdout.WriteString(strconv.Itoa(cmd.Process.Pid) + "\n")
		os.Exit(0)
	}
	os.Exit(3)
}
