//go:build linux

package runner

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/query"
)

// prGetChildSubreaper is PR_GET_CHILD_SUBREAPER of prctl(2) (see prSetChildSubreaper).
const prGetChildSubreaper = 37

const standaloneDefinition = `
apiVersion: 1
short: demo
name: Demo
run:
  imageVariants:
    setting: javaVersion
    images:
      '17': docker.io/itzg/minecraft-server:java17@sha256:0000000000000000000000000000000000000000000000000000000000000000
      '21': docker.io/itzg/minecraft-server:java21@sha256:0000000000000000000000000000000000000000000000000000000000000000
  exec: [server, '{{ .Setting "serverName" }}', '{{ (.Port "game").Container }}']
ports:
  - { identifier: game, protocol: UDP, default: 2456 }
settings:
  - { key: javaVersion, name: Java, type: STRINGENUM, default: '21', values: [{ value: '17' }, { value: '21' }] }
  - { key: serverName, name: Name, type: STRING, default: Demo }
  - { key: adminToken, name: Token, type: HIDDENSTRING, generate: { length: 12, charset: hex } }
  - { key: licenseKey, name: License, type: STRING, validation: { required: true } }
build:
  variants:
    '17': { base: docker.io/itzg/minecraft-server:java17@sha256:0000000000000000000000000000000000000000000000000000000000000000, tag: java17 }
    '21': { base: docker.io/itzg/minecraft-server:java21@sha256:0000000000000000000000000000000000000000000000000000000000000000, tag: java21 }
`

func TestStandaloneValuesFromTheEnvironment(t *testing.T) {
	d, err := cartridge.Parse([]byte(standaloneDefinition))
	if err != nil {
		t.Fatal(err)
	}
	root, dir := openRoot(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Setenv(envVariant, "21")
	t.Setenv("SERVER_NAME", "My server")
	t.Setenv(cartridge.PortEnvName("game"), "3000")

	// A required setting without a value names its variable.
	if _, err := standaloneValues(d, root, nil, log); err == nil || !strings.Contains(err.Error(), "LICENSE_KEY") {
		t.Fatalf("missing required setting: %v", err)
	}
	t.Setenv("LICENSE_KEY", "abc")
	values, err := standaloneValues(d, root, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if values.Settings["serverName"] != "My server" || values.Settings["javaVersion"] != "21" {
		t.Fatalf("settings %v", values.Settings)
	}
	if port := values.Ports["game"]; port.Container != 3000 || port.Exposed != 3000 {
		t.Fatalf("port %+v", port)
	}

	// Generated values are created once and kept.
	token := values.Settings["adminToken"]
	if len(token) != 12 {
		t.Fatalf("generated token %q", token)
	}
	if info, err := os.Stat(filepath.Join(dir, generatedFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("generated settings file: %v %v", info, err)
	}
	again, err := standaloneValues(d, root, nil, log)
	if err != nil || again.Settings["adminToken"] != token {
		t.Fatalf("generated token changed: %q %v", again.Settings["adminToken"], err)
	}
	// An explicitly empty variable keeps the setting empty.
	t.Setenv("ADMIN_TOKEN", "")
	if empty, err := standaloneValues(d, root, nil, log); err != nil || empty.Settings["adminToken"] != "" {
		t.Fatalf("empty variable: %q %v", empty.Settings["adminToken"], err)
	}
	_ = os.Unsetenv("ADMIN_TOKEN")

	// A variable with its image value belongs to the base image, not to the user.
	values, err = standaloneValues(d, root, map[string]string{"SERVER_NAME": "My server"}, log)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := values.Settings["serverName"]; ok {
		t.Fatal("image variable taken as a setting")
	}

	// The variant is fixed by the image.
	t.Setenv("JAVA_VERSION", "17")
	if _, err := standaloneValues(d, root, nil, log); err == nil || !strings.Contains(err.Error(), "17: java17") {
		t.Fatalf("other variant: %v", err)
	}
}

func TestEnvNames(t *testing.T) {
	for key, want := range map[string]string{
		"serverName": "SERVER_NAME", "maxPlayers": "MAX_PLAYERS", "max-players": "MAX_PLAYERS", "rcon.port": "RCON_PORT",
		"enableRCON": "ENABLE_RCON", "RCONPassword": "RCON_PASSWORD", "slots": "SLOTS", "map2": "MAP2",
		"hostname": "CARTRIDGE_SETTING_HOSTNAME", "path": "CARTRIDGE_SETTING_PATH",
	} {
		if got := cartridge.EnvName(key); got != want {
			t.Errorf("EnvName(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestSuperviseTranslatesTheStop(t *testing.T) {
	dir := t.TempDir()
	sendTerm := func(ready string) {
		for range 100 {
			if _, err := os.Stat(ready); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	// via: command, the command reaches the stdin of the server, a terminal (srcds prints nothing on a pipe).
	go sendTerm(filepath.Join(dir, "ready"))
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; [ -t 0 ] || exit 2; touch ready; read a; read b; [ "$a $b" = "save save-and-quit" ] && exit 5; exit 1`},
		Dir:     dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"save", "save-and-quit"}},
	})
	if err != nil || code != 5 {
		t.Fatalf("stop command: code %d, %v", code, err)
	}

	// via: signal, SIGTERM becomes the stop signal of the definition.
	go sendTerm(filepath.Join(dir, "ready2"))
	code, err = supervise(process{
		Command: []string{"/bin/sh", "-c", `trap 'exit 1' TERM; trap 'exit 6' INT; touch ready2; while :; do sleep 0.05; done`},
		Dir:     dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopSignal, Signal: "SIGINT"},
	})
	if err != nil || code != 6 {
		t.Fatalf("stop signal: code %d, %v", code, err)
	}
}

// In the pod of the platform the runner is not PID 1, so it is a subreaper: a process that the game daemonizes is
// reparented to the runner instead of the infra container, and supervise collects it. The exit code stays the game's.
func TestSuperviseReapsOrphansAsSubreaper(t *testing.T) {
	if os.Getpid() == 1 {
		t.Skip("the test runs as PID 1")
	}
	t.Cleanup(func() { _, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 0, 0) })
	dir := t.TempDir()
	// The orphan writes its parent (field 4 of /proc/self/stat) after the middle process exited.
	orphan := `sleep 0.3; cut -d' ' -f4 /proc/$$/stat > ppid`
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `sh -c 'sh -c "$1" & echo $! > orphan' middle "$1"; sleep 1.5; exit 7`, "game", orphan},
		Dir:     dir, Env: os.Environ(),
	})
	if err != nil || code != 7 {
		t.Fatalf("exit code %d, %v", code, err)
	}
	var subreaper int32
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, prGetChildSubreaper, uintptr(unsafe.Pointer(&subreaper)), 0); errno != 0 || subreaper != 1 {
		t.Fatalf("PR_GET_CHILD_SUBREAPER = %d, %v", subreaper, errno)
	}
	pid := strings.TrimSpace(readFile(t, filepath.Join(dir, "orphan")))
	if ppid := strings.TrimSpace(readFile(t, filepath.Join(dir, "ppid"))); ppid != strconv.Itoa(os.Getpid()) {
		t.Fatalf("the orphan %s had the parent %s, not the runner %d", pid, ppid, os.Getpid())
	}
	// Collected while the game ran: a zombie would keep /proc/<pid>.
	if _, err := os.Stat("/proc/" + pid); !os.IsNotExist(err) {
		state, _ := os.ReadFile("/proc/" + pid + "/stat")
		t.Fatalf("the orphan %s was not collected: %s", pid, state)
	}
}

func TestChildEnvDropsSteamCredentials(t *testing.T) {
	t.Setenv(envSteamUser, "user")
	t.Setenv(envSteamPass, "secret")
	for _, entry := range childEnv(map[string]string{"HOME": "/data"}) {
		if strings.HasPrefix(entry, "STEAM_") {
			t.Fatalf("credential in the child environment: %s", entry)
		}
	}
}

func TestChownTreeStaysInsideTheTree(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	for _, sub := range []string{"a/b", "c"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a/b/f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Symlinks to the outside are changed themselves (lchown), never followed.
	if err := os.Symlink(outside, filepath.Join(dir, "c/out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "passwd")); err != nil {
		t.Fatal(err)
	}
	if err := chownTree(dir, os.Getuid(), os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if err := chownTree(filepath.Join(dir, "missing"), os.Getuid(), os.Getgid()); err == nil {
		t.Fatal("a missing tree must fail")
	}
}

func TestSuperviseStopsOverRconFallsBackAndKills(t *testing.T) {
	dir := t.TempDir()
	sendTerm := func(ready string) {
		for range 100 {
			if _, err := os.Stat(ready); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	saved := rconSend
	t.Cleanup(func() { rconSend = saved })
	console := &cartridge.PlanConsole{Via: cartridge.ConsoleRcon, Port: &cartridge.PortInfo{Container: 25575}, Password: "secret"}

	// via: command with an RCON console: the command goes over RCON to the container port on the loopback address.
	sent := make(chan string, 2)
	rconSend = func(host string, port uint16, password string, command string) error {
		sent <- host + ":" + strconv.Itoa(int(port)) + " " + password + " " + command
		if command == "save-and-quit" {
			_ = os.WriteFile(filepath.Join(dir, "stop"), nil, 0o644)
		}
		return nil
	}
	go sendTerm(filepath.Join(dir, "ready"))
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; touch ready; while [ ! -e stop ]; do sleep 0.05; done; exit 5`},
		Dir:     dir, Env: os.Environ(), Console: console,
		Stop: &cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"save", "save-and-quit"}, Signal: "SIGINT", TimeoutSeconds: 10},
	})
	if err != nil || code != 5 || <-sent != "127.0.0.1:25575 secret save" || <-sent != "127.0.0.1:25575 secret save-and-quit" {
		t.Fatalf("rcon stop: code %d, %v", code, err)
	}

	// RCON not reachable: the stop signal of the definition instead.
	rconSend = func(string, uint16, string, string) error {
		return fmt.Errorf("%w: connection refused", query.ErrRconNotSent)
	}
	go sendTerm(filepath.Join(dir, "ready2"))
	code, err = supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; trap 'exit 6' INT; touch ready2; while :; do sleep 0.05; done`},
		Dir:     dir, Env: os.Environ(), Console: console,
		Stop: &cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"save-and-quit"}, Signal: "SIGINT", TimeoutSeconds: 10},
	})
	if err != nil || code != 6 {
		t.Fatalf("rcon fallback: code %d, %v", code, err)
	}

	// A game that ignores the stop is killed after the timeout.
	go sendTerm(filepath.Join(dir, "ready3"))
	start := time.Now()
	code, err = supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; touch ready3; while :; do sleep 0.05; done`},
		Dir:     dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopSignal, Signal: "SIGTERM", TimeoutSeconds: 1},
	})
	if err != nil || code != 137 || time.Since(start) > 8*time.Second {
		t.Fatalf("kill after timeout: code %d, %v after %s", code, err, time.Since(start))
	}
}

func TestStartPlan(t *testing.T) {
	plan := &cartridge.StartPlan{
		DataPath: "/data", WorkingDir: "/data/bin", Stop: cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"quit"}},
		Console: cartridge.PlanConsole{Via: cartridge.ConsoleStdin},
		Mods: []cartridge.PlanMods{
			{Provider: cartridge.ModProviderCurseForge, Dir: "mods"},
			{Provider: cartridge.ModProviderSteamWorkshop, Dir: "workshop", Stage: &cartridge.PlanStage{Kind: cartridge.StageSteamcmd}},
		},
	}
	got := StartPlan(plan, []string{"./server"})
	if got.Stop == nil || len(got.Stop.Commands) != 1 || got.Stop.Commands[0] != "quit" || got.Console == nil || got.Console.Via != cartridge.ConsoleStdin {
		t.Fatalf("stop %+v console %+v", got.Stop, got.Console)
	}
	if len(got.Mods) != 1 || got.Mods[0].Dir != "workshop" || got.Mods[0].Stage != nil || plan.Mods[1].Stage == nil {
		t.Fatalf("mods %+v", got.Mods)
	}
}

func TestEnterWriterTurnsLineFeedsIntoCarriageReturns(t *testing.T) {
	var out strings.Builder
	n, err := enterWriter{&out}.Write([]byte("quit\nsave\n"))
	if err != nil || n != 10 || out.String() != "quit\rsave\r" {
		t.Fatalf("%d %v %q", n, err, out.String())
	}
}

func TestSuperviseEnterCR(t *testing.T) {
	dir := t.TempDir()
	go func() {
		for range 100 {
			if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	// console.enter: cr (Rust): the terminal keeps the carriage return of Enter (no ICRNL).
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; stty -a | grep -q -- -icrnl || exit 2; stty -icanon -echo || exit 3; ` +
			`touch ready; [ "$(head -c 5 | od -An -tx1 | tr -d ' \n')" = "717569740d" ] && exit 5; exit 1`},
		Dir: dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"quit"}},
		Console: &cartridge.PlanConsole{Via: cartridge.ConsoleStdin, Enter: cartridge.EnterCR},
	})
	if err != nil || code != 5 {
		t.Fatalf("code %d, %v", code, err)
	}
}

func TestSuperviseControllingTerminal(t *testing.T) {
	dir := t.TempDir()
	go func() {
		for range 100 {
			if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	// console.terminal: controlling with enter: cr (Rust): the game reads the stop command from /dev/tty, set up
	// non-canonical like the Mono console driver does.
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; exec 3</dev/tty || exit 3; ` +
			`stty -icanon -echo <&3 || exit 2; touch ready; [ "$(head -c 5 <&3 | od -An -tx1 | tr -d ' \n')" = "717569740d" ] && exit 5; exit 1`},
		Dir: dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopCommand, Commands: []string{"quit"}},
		Console: &cartridge.PlanConsole{Via: cartridge.ConsoleStdin, Enter: cartridge.EnterCR, Controlling: true},
	})
	if err != nil || code != 5 {
		t.Fatalf("code %d, %v", code, err)
	}
}
