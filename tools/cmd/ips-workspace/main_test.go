package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRunRejectsOtherCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"sleep"}, {"hold", "extra"}} {
		var stderr bytes.Buffer
		if code := run(args, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("run(%q) = %d, stderr %q; want 2 with the usage", args, code, stderr.String())
		}
	}
}

// hold creates HOME and runs until SIGTERM.
func TestHoldCreatesHomeAndExitsOnTerm(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".ips-hosting", "workspace", "home")
	t.Setenv("HOME", home)
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run([]string{"hold"}, &stderr) }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if info, err := os.Stat(home); err == nil {
			if !info.IsDir() || info.Mode().Perm() != 0o700 {
				t.Fatalf("HOME %v", info.Mode())
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("HOME was not created")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case code := <-done:
		t.Fatalf("hold returned %d before SIGTERM", code)
	case <-time.After(100 * time.Millisecond):
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit code %d, stderr %q", code, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hold did not exit on SIGTERM")
	}
}
