package cartridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSteamcmd prepares a steamcmd directory whose steamcmd.sh logs its arguments and exits with the
// next code of codes (0 once they run out), and returns the environment for the wrapper of the
// installer image (installer/steamcmd) and the path of the argument log.
func fakeSteamcmd(t *testing.T, codes ...string) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(dir, "calls")
	queue := filepath.Join(dir, "codes")
	if err := os.WriteFile(queue, []byte(strings.Join(codes, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
echo "$*" >>"` + calls + `"
code=$(head -n 1 "` + queue + `")
tail -n +2 "` + queue + `" >"` + queue + `.next" && mv "` + queue + `.next" "` + queue + `"
case "$*" in "+login anonymous +quit") exit 0 ;; esac
exit "${code:-0}"
`
	if err := os.WriteFile(filepath.Join(src, "steamcmd.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(),
		"STEAMCMD_DIR="+src,
		"IPS_STEAMCMD_RUNTIME="+filepath.Join(dir, "rt"),
		"HOME="+filepath.Join(dir, "home"),
		"IPS_STEAMCMD_RETRY_DELAY=0",
	)
	return env, calls
}

func runWrapper(t *testing.T, env []string, args ...string) int {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"../installer/steamcmd"}, args...)...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	t.Logf("wrapper output:\n%s", out)
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return 0
}

func readCalls(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestInstallerSteamcmdWarmsUpOncePerRuntime(t *testing.T) {
	env, calls := fakeSteamcmd(t)
	if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	got := readCalls(t, calls)
	want := []string{"+login anonymous +quit", "+runscript /x", "+runscript /x"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func TestInstallerSteamcmdRetriesExitCode8FourTimes(t *testing.T) {
	// The queue starts with the code of the warm-up, which the fake ignores.
	env, calls := fakeSteamcmd(t, "0", "8", "8", "8", "8", "0")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
		t.Fatalf("exit code %d, want 0 on the fifth attempt", code)
	}
	if got := len(readCalls(t, calls)); got != 6 {
		t.Fatalf("%d steamcmd runs, want the warm-up and 5 attempts", got)
	}

	env, calls = fakeSteamcmd(t, "0", "8", "8", "8", "8", "8", "0")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 8 {
		t.Fatalf("exit code %d, want 8 after 5 attempts", code)
	}
	if got := len(readCalls(t, calls)); got != 6 {
		t.Fatalf("%d steamcmd runs, want the warm-up and 5 attempts", got)
	}
}

func TestInstallerSteamcmdNoRetry(t *testing.T) {
	env, calls := fakeSteamcmd(t, "8", "0")
	env = append(env, "IPS_STEAMCMD_NO_RETRY=1")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 8 {
		t.Fatalf("exit code %d, want 8", code)
	}
	if got := readCalls(t, calls); len(got) != 1 || got[0] != "+runscript /x" {
		t.Fatalf("calls %q, want one run without warm-up", got)
	}
}

func TestInstallerSteamcmdOtherCodesFailAtOnce(t *testing.T) {
	env, calls := fakeSteamcmd(t, "0", "5", "0")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 5 {
		t.Fatalf("exit code %d, want 5", code)
	}
	if got := len(readCalls(t, calls)); got != 2 {
		t.Fatalf("%d steamcmd runs, want the warm-up and 1 attempt", got)
	}
}
