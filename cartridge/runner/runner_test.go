//go:build linux

package runner

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func openRoot(t *testing.T) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, dir
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestApplyConfigKeepsUnmanagedContent(t *testing.T) {
	root, dir := openRoot(t)
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte("# comment\nmotd=old\nother=1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	plan := &Plan{DataPath: "/data", Config: []cartridge.PlanConfigFile{
		{Path: "server.properties", Format: cartridge.FormatProperties, Values: map[string]string{"motd": "new", "port": "25565"}},
		{Path: "missing.ini", Format: "ini", Values: map[string]string{"a": "b"}, OnlyIfExists: true},
	}}
	if err := Apply(root, plan, discard); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "server.properties")); got != "# comment\nmotd=new\nother=1\nport=25565\n" {
		t.Fatalf("unexpected content %q", got)
	}
	info, err := os.Stat(filepath.Join(dir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed to %v", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.ini")); !os.IsNotExist(err) {
		t.Fatal("onlyIfExists created the file")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestApplyConfigCreateFrom(t *testing.T) {
	root, dir := openRoot(t)
	if err := os.WriteFile(filepath.Join(dir, "default.ini"), []byte("[s]\nx=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := &Plan{DataPath: "/data", Config: []cartridge.PlanConfigFile{
		{Path: "cfg/game.ini", Format: "ini", CreateFrom: "default.ini", Values: map[string]string{"s.x": "2"}},
	}}
	if err := Apply(root, plan, discard); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "cfg/game.ini")); got != "[s]\nx=2\n" {
		t.Fatalf("unexpected content %q", got)
	}
}

// A file of an addon that cannot be edited does not stop the start, and stays as it is.
func TestApplyOptionalConfig(t *testing.T) {
	root, dir := openRoot(t)
	for _, content := range []string{"{\"data\":", "{\"data\":[]}"} {
		if err := os.WriteFile(filepath.Join(dir, "addon.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		file := cartridge.PlanConfigFile{Path: "addon.json", Format: "json", Values: map[string]string{"data.key": "a"}}
		next := cartridge.PlanConfigFile{Path: "next.json", Format: "json", Values: map[string]string{"key": "a"}}
		if err := Apply(root, &Plan{DataPath: "/data", Config: []cartridge.PlanConfigFile{file}}, discard); err == nil {
			t.Fatalf("no error for %s", content)
		}
		file.Optional = true
		if err := Apply(root, &Plan{DataPath: "/data", Config: []cartridge.PlanConfigFile{file, next}}, discard); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dir, "addon.json")); got != content {
			t.Errorf("content %s", got)
		}
		if got := readFile(t, filepath.Join(dir, "next.json")); got != `{"key":"a"}` {
			t.Errorf("the next file: %s", got)
		}
	}
}

func TestApplyRefusesToEscapeTheDataDirectory(t *testing.T) {
	root, dir := openRoot(t)
	outside := t.TempDir()
	// A game server can create symlinks to anywhere.
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "passwd.properties")); err != nil {
		t.Fatal(err)
	}
	for _, plan := range []*Plan{
		{DataPath: "/data", Hooks: []cartridge.PlanHookOp{{WriteFile: &cartridge.WriteFile{Path: "escape/x", Content: "x"}}}},
		{DataPath: "/data", Hooks: []cartridge.PlanHookOp{{EnsureDir: &cartridge.EnsureDir{Path: "escape/dir"}}}},
		{DataPath: "/data", Config: []cartridge.PlanConfigFile{{Path: "passwd.properties", Format: cartridge.FormatProperties, Values: map[string]string{"a": "b"}}}},
	} {
		if err := Apply(root, plan, discard); err == nil {
			t.Fatalf("plan %+v escaped the data directory", plan)
		}
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatalf("wrote outside of the data directory: %v", entries)
	}
}

func TestHooks(t *testing.T) {
	root, dir := openRoot(t)
	if err := os.MkdirAll(filepath.Join(dir, "defaults/sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "defaults/sub/a.txt"), []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "customer"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := &Plan{DataPath: "/data", Hooks: []cartridge.PlanHookOp{
		{EnsureDir: &cartridge.EnsureDir{Path: "logs/old"}},
		{CopyIfMissing: &cartridge.CopyIfMissing{From: "defaults", To: "config"}},
		{CopyIfMissing: &cartridge.CopyIfMissing{From: "defaults/sub/a.txt", To: "customer"}},
		{Replace: &cartridge.Replace{Path: "config/sub/a.txt", Pattern: `w(or)ld`, Replacement: "W${1}LD"}},
		{Symlink: &cartridge.Symlink{Target: "config/sub", Link: "links/sub"}},
		{Symlink: &cartridge.Symlink{Target: "config", Link: "customer"}},
		{WriteFile: &cartridge.WriteFile{Path: "run.sh", Content: "#!/bin/sh\n", Mode: "0755"}},
	}}
	if err := Apply(root, plan, discard); err != nil {
		t.Fatal(err)
	}
	// Applying a plan twice is idempotent.
	if err := Apply(root, plan, discard); err != nil {
		t.Fatal(err)
	}

	if got := readFile(t, filepath.Join(dir, "config/sub/a.txt")); got != "hello W${1}LD" {
		t.Fatalf("copy+replace: %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "customer")); got != "keep" {
		t.Fatalf("customer file was changed: %q", got)
	}
	if link, err := os.Readlink(filepath.Join(dir, "links/sub")); err != nil || link != "../config/sub" {
		t.Fatalf("symlink: %q %v", link, err)
	}
	if got := readFile(t, filepath.Join(dir, "links/sub/a.txt")); got != "hello W${1}LD" {
		t.Fatalf("symlink does not resolve: %q", got)
	}
	// The second apply replaces the link instead of following it into the directory
	// (`ln -sf` without -n created Mods/Mods in the legacy ARK image, game-images#82).
	if _, err := os.Lstat(filepath.Join(dir, "config/sub/sub")); !os.IsNotExist(err) {
		t.Fatalf("symlink created inside the target directory: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "run.sh")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("writeFile mode: %v %v", info, err)
	}
	if info, err := os.Stat(filepath.Join(dir, "logs/old")); err != nil || !info.IsDir() {
		t.Fatalf("ensureDir: %v", err)
	}
}

func TestCopyIfMissingRetriesAFailedCopy(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads unreadable files")
	}
	root, dir := openRoot(t)
	if err := os.MkdirAll(filepath.Join(dir, "defaults"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, "defaults", name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	unreadable := filepath.Join(dir, "defaults", "b.txt")
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	plan := &Plan{DataPath: "/data", Hooks: []cartridge.PlanHookOp{{CopyIfMissing: &cartridge.CopyIfMissing{From: "defaults", To: "config"}}}}
	if err := Apply(root, plan, discard); err == nil {
		t.Fatal("copy of an unreadable file succeeded")
	}
	// Neither a half-copied target nor the temporary copy is left behind.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left behind: %v", entries)
	}
	if err := os.Chmod(unreadable, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Apply(root, plan, discard); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "config/b.txt")); got != "b.txt" {
		t.Fatalf("second copy: %q", got)
	}
}

func TestParseModeRejectsSpecialBits(t *testing.T) {
	for _, mode := range []string{"4755", "1777", "abc", "0800"} {
		if _, err := parseMode(mode); err == nil {
			t.Fatalf("mode %s accepted", mode)
		}
	}
}

func TestReadPlanChecksPaths(t *testing.T) {
	dir := t.TempDir()
	write := func(plan Plan) string {
		content, _ := json.Marshal(plan)
		name := filepath.Join(dir, "plan.json")
		if err := os.WriteFile(name, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	if _, err := ReadPlan(write(Plan{DataPath: "/home/container", WorkingDir: "/home/container/bin"})); err != nil {
		t.Fatal(err)
	}
	for _, plan := range []Plan{
		{DataPath: "relative"},
		{DataPath: "/"},
		{DataPath: "/home/container", WorkingDir: "/home/other"},
		{DataPath: "/home/container", WorkingDir: "/home/container/../x"},
	} {
		if _, err := ReadPlan(write(plan)); err == nil {
			t.Fatalf("plan %+v accepted", plan)
		}
	}
}

func TestRunAsInitReturnsTheExitCode(t *testing.T) {
	dir := t.TempDir()
	code, err := runAsInit(&Plan{DataPath: dir, WorkingDir: dir, Command: []string{"/bin/sh", "-c", "sleep 0.1 & exit 7"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if code != 7 {
		t.Fatalf("exit code %d", code)
	}
}

func TestRunAsInitForwardsSignals(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	go func() {
		// Wait until the trap is installed, then send SIGTERM to the runner (this process), like docker stop does.
		for range 100 {
			if _, err := os.Stat(ready); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	code, err := runAsInit(&Plan{DataPath: dir, WorkingDir: dir, Command: []string{
		"/bin/sh", "-c", `trap 'exit 42' TERM; touch ready; while :; do sleep 0.05; done`,
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if code != 42 {
		t.Fatalf("exit code %d", code)
	}
}

func TestWriteFileIfMissing(t *testing.T) {
	root, dir := openRoot(t)
	if err := os.WriteFile(filepath.Join(dir, "existing.cfg"), []byte("customer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := &Plan{DataPath: "/data", Hooks: []cartridge.PlanHookOp{
		{WriteFile: &cartridge.WriteFile{Path: "existing.cfg", Content: "default\n", Mode: "0644", IfMissing: true}},
		{WriteFile: &cartridge.WriteFile{Path: "new.cfg", Content: "default\n", Mode: "0644", IfMissing: true}},
		{WriteFile: &cartridge.WriteFile{Path: "always.cfg", Content: "v2\n", Mode: "0644"}},
	}}
	if err := os.WriteFile(filepath.Join(dir, "always.cfg"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Apply(root, plan, discard); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"existing.cfg": "customer\n", "new.cfg": "default\n", "always.cfg": "v2\n"} {
		if got := readFile(t, filepath.Join(dir, name)); got != want {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestConfigTypesRoundTripThroughThePlan(t *testing.T) {
	root, dir := openRoot(t)
	plan := &Plan{DataPath: "/data", Config: []cartridge.PlanConfigFile{{
		Path: "config.json", Format: cartridge.FormatJSON,
		Values: map[string]string{"server.pin": "1234", "server.port": "27015"},
		Types:  map[string]string{"server.pin": cartridge.TypeString, "server.port": cartridge.TypeNumber},
	}}}
	content, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	planFile := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(planFile, content, 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := ReadPlan(planFile)
	if err != nil {
		t.Fatal(err)
	}
	if read.Config[0].Types["server.pin"] != cartridge.TypeString {
		t.Fatalf("types lost in the plan: %+v", read.Config[0])
	}
	if err := Apply(root, read, discard); err != nil {
		t.Fatal(err)
	}
	var document struct {
		Server map[string]any `json:"server"`
	}
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "config.json"))), &document); err != nil {
		t.Fatal(err)
	}
	if document.Server["pin"] != "1234" {
		t.Fatalf("the STRING value became %#v", document.Server["pin"])
	}
	if document.Server["port"] != float64(27015) {
		t.Fatalf("the NUMBER value became %#v", document.Server["port"])
	}
}
