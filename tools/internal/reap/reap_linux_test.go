//go:build linux

package reap

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// prSetChildSubreaper is PR_SET_CHILD_SUBREAPER of prctl(2). The syscall package defines it only for some
// architectures (not for amd64), and its value is the same on all of them.
const prSetChildSubreaper = 36

// An orphan of the namespace is reparented to its init process. The test process stands in for PID 1 as a subreaper:
// the orphan of a helper becomes its child, and Loop collects it once it exits.
func TestLoopCollectsOrphans(t *testing.T) {
	setSubreaper(t, 1)
	t.Cleanup(func() { setSubreaper(t, 0) })
	signals := Notify()
	defer signal.Stop(signals)

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), helperEnv+"=spawn-orphan")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("helper output %q", out)
	}
	if ppid := parentOf(t, orphan); ppid != os.Getpid() {
		t.Fatalf("the orphan %d has the parent %d, not the test process %d", orphan, ppid, os.Getpid())
	}

	done := make(chan struct{})
	go func() { Loop(signals); close(done) }()
	// The orphan sleeps 500 ms. A zombie keeps /proc/<pid> until it is collected.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat("/proc/" + strconv.Itoa(orphan)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the orphan %d was not collected (state %s)", orphan, stateOf(orphan))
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

func setSubreaper(t *testing.T, value uintptr) {
	t.Helper()
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, value, 0); errno != 0 {
		t.Fatalf("prctl(PR_SET_CHILD_SUBREAPER): %v", errno)
	}
}

// statFields returns the fields of /proc/<pid>/stat after the command name.
func statFields(pid int) []string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return nil
	}
	_, rest, _ := strings.Cut(string(data), ") ")
	return strings.Fields(rest)
}

func parentOf(t *testing.T, pid int) int {
	t.Helper()
	fields := statFields(pid)
	if len(fields) < 2 {
		t.Fatalf("no /proc/%d/stat", pid)
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		t.Fatal(err)
	}
	return ppid
}

func stateOf(pid int) string {
	if fields := statFields(pid); len(fields) > 0 {
		return fields[0]
	}
	return "gone"
}
