//go:build linux

package runner

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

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

	// via: command, the command reaches the stdin of the server.
	go sendTerm(filepath.Join(dir, "ready"))
	code, err := supervise(process{
		Command: []string{"/bin/sh", "-c", `trap '' TERM; touch ready; read line; [ "$line" = "save-and-quit" ] && exit 5; exit 1`},
		Dir:     dir, Env: os.Environ(), Stop: &cartridge.Stop{Via: cartridge.StopCommand, Command: "save-and-quit"},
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
