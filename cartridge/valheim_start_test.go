//go:build unix

package cartridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestValheimStartsWithoutExecutableBit runs the start command of the Valheim definition in a data directory whose
// server binary lost its executable bit (0600, as restores of older backups left it). The start must make the binary
// executable again instead of failing with "exec: ./valheim_server.x86_64: Permission denied".
func TestValheimStartsWithoutExecutableBit(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "games", "valheim", "game.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Render(d, Values{
		Ports: map[string]PortInfo{
			"game":  {Container: 2456, Exposed: 2456, Protocol: "UDP"},
			"query": {Container: 2457, Exposed: 2457, Protocol: "UDP"},
		},
		Timezone: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}

	data := t.TempDir()
	binary := filepath.Join(data, "valheim_server.x86_64")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\necho valheim started\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(plan.Command[0], plan.Command[1:]...)
	cmd.Dir = data
	cmd.Env = append(os.Environ(), "HOME="+data)
	for name, value := range plan.Env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "valheim started") {
		t.Fatalf("the server binary did not run:\n%s", out)
	}
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Errorf("mode %v, want the executable bit for the owner", info.Mode().Perm())
	}
}
