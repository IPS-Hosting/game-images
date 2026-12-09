//go:build unix

package cartridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runMinecraftStart renders the Minecraft definition with the settings and runs its start shell in data, with the
// entrypoint of the image replaced by env: it returns the environment the image would start with.
func runMinecraftStart(t *testing.T, data string, settings map[string]string) map[string]string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "games", "minecraft", "game.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Render(d, Values{
		Settings: settings,
		Ports: map[string]PortInfo{
			"game":  {Container: 25565, Exposed: 25565, Protocol: "UDP"},
			"query": {Container: 25565, Exposed: 25565, Protocol: "TCP"},
			"rcon":  {Container: 25575, Exposed: 25575, Protocol: "TCP"},
		},
		Server:   ServerInfo{RamMB: 4096, CpuThreads: 2},
		Timezone: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	command := append([]string(nil), plan.Command...)
	last := len(command) - 1
	if !strings.Contains(command[last], "exec /image/scripts/start") {
		t.Fatalf("the start shell does not end with the entrypoint of the image:\n%s", command[last])
	}
	command[last] = strings.Replace(command[last], "exec /image/scripts/start", "exec env", 1)

	cmd := exec.Command(command[0], command[1:]...)
	cmd.Dir = data
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + data}
	for name, value := range plan.Env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("start failed: %v\n%s", err, out)
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, value, ok := strings.Cut(line, "="); ok {
			env[name] = value
		}
	}
	return env
}

// A CurseForge modpack that the panel installed with a server pack starts from the downloaded server pack, without a
// key of the customer.
func TestMinecraftStartsTheServerPack(t *testing.T) {
	// The shell reports the physical path (macOS: /var is /private/var).
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(data, "modpack-server"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "modpack-server", "pack-server-1.0.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := runMinecraftStart(t, data, map[string]string{
		"eula":         "1",
		"type":         "CurseForge",
		"cfModpack":    "some-pack",
		"cfServerPack": `["1000:2000"]`,
		"cfApiKey":     "customer-key",
	})
	if env["TYPE"] != "CURSEFORGE" {
		t.Errorf("TYPE = %q, want CURSEFORGE", env["TYPE"])
	}
	if want := filepath.Join(data, "modpack-server", "pack-server-1.0.zip"); env["CF_SERVER_MOD"] != want {
		t.Errorf("CF_SERVER_MOD = %q, want %q", env["CF_SERVER_MOD"], want)
	}
	for _, name := range []string{"CF_API_KEY", "CF_SLUG", "MC_CF_SERVER_PACK_DIR"} {
		if value, ok := env[name]; ok {
			t.Errorf("%s = %q, want it unset", name, value)
		}
	}
}

// Existing CurseForge servers without a server pack keep downloading the modpack with their own key.
func TestMinecraftKeepsTheCustomerKeyWithoutServerPack(t *testing.T) {
	env := runMinecraftStart(t, t.TempDir(), map[string]string{
		"eula":      "1",
		"type":      "CurseForge",
		"cfModpack": "some-pack",
		"cfApiKey":  "customer-key",
	})
	if env["TYPE"] != "AUTO_CURSEFORGE" || env["CF_API_KEY"] != "customer-key" || env["CF_SLUG"] != "some-pack" {
		t.Errorf("TYPE %q, CF_API_KEY %q, CF_SLUG %q; want AUTO_CURSEFORGE with the key and slug of the customer",
			env["TYPE"], env["CF_API_KEY"], env["CF_SLUG"])
	}
	if _, ok := env["CF_SERVER_MOD"]; ok {
		t.Error("CF_SERVER_MOD is set without a server pack")
	}
}

// A server pack that is listed but was not downloaded leaves the start as before.
func TestMinecraftWithoutDownloadedServerPack(t *testing.T) {
	env := runMinecraftStart(t, t.TempDir(), map[string]string{
		"eula":         "1",
		"type":         "CurseForge",
		"cfModpack":    "some-pack",
		"cfServerPack": `["1000:2000"]`,
	})
	if env["TYPE"] != "AUTO_CURSEFORGE" {
		t.Errorf("TYPE = %q, want AUTO_CURSEFORGE", env["TYPE"])
	}
}
