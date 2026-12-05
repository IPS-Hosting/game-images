package cartridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeSteamcmd prepares a steamcmd directory whose steamcmd.sh logs its arguments and exits with the
// next code of codes (0 once they run out), and returns the environment for the wrapper of the
// installer image (installer/steamcmd) and the path of the argument log.
func fakeSteamcmd(t *testing.T, codes ...string) ([]string, string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the wrapper of the installer image needs GNU cp and timeout (Linux)")
	}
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
	// The warm-up (+login anonymous +quit) succeeds and takes no code of the queue.
	script := `#!/bin/sh
echo "$*" >>"` + calls + `"
case "$*" in "+login anonymous +quit") exit 0 ;; esac
code=$(head -n 1 "` + queue + `")
tail -n +2 "` + queue + `" >"` + queue + `.next" && mv "` + queue + `.next" "` + queue + `"
exit "${code:-0}"
`
	if err := os.WriteFile(filepath.Join(src, "steamcmd.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(),
		"STEAMCMD_DIR="+src,
		"IPS_STEAMCMD_RUNTIME="+filepath.Join(dir, "rt"),
		"HOME="+filepath.Join(dir, "home"),
		// Leading zeros must not be read as octal; "000" is a delay of 0.
		"IPS_STEAMCMD_RETRY_DELAY=000",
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
	env, calls := fakeSteamcmd(t, "8", "8", "8", "8", "0")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
		t.Fatalf("exit code %d, want 0 on the fifth attempt", code)
	}
	if got := len(readCalls(t, calls)); got != 6 {
		t.Fatalf("%d steamcmd runs, want the warm-up and 5 attempts", got)
	}

	env, calls = fakeSteamcmd(t, "8", "8", "8", "8", "8", "0")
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
	env, calls := fakeSteamcmd(t, "5", "0")
	if code := runWrapper(t, env, "+runscript", "/x"); code != 5 {
		t.Fatalf("exit code %d, want 5", code)
	}
	if got := len(readCalls(t, calls)); got != 2 {
		t.Fatalf("%d steamcmd runs, want the warm-up and 1 attempt", got)
	}
}

func TestInstallerSteamcmdRepeatsFailedWarmUp(t *testing.T) {
	env, calls := fakeSteamcmd(t)
	// A steamcmd.sh of the runtime copy whose warm-up fails: the marker must not be written.
	rt := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "IPS_STEAMCMD_RUNTIME="); ok {
			rt = v
		}
	}
	if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if err := os.Remove(filepath.Join(rt, ".ips-warm")); err != nil {
		t.Fatal(err)
	}
	failing := "#!/bin/sh\necho \"$*\" >>\"" + calls + "\"\ncase \"$*\" in \"+login anonymous +quit\") exit 1 ;; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(rt, "steamcmd.sh"), []byte(failing), 0o755); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if code := runWrapper(t, env, "+runscript", "/x"); code != 0 {
			t.Fatalf("exit code %d, want 0 after a failed warm-up", code)
		}
	}
	if _, err := os.Stat(filepath.Join(rt, ".ips-warm")); err == nil {
		t.Fatal("marker written after a failed warm-up")
	}
	got := readCalls(t, calls)
	want := []string{"+login anonymous +quit", "+runscript /x", "+login anonymous +quit", "+runscript /x", "+login anonymous +quit", "+runscript /x"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q, want %q", got, want)
	}
}
