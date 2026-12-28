package images

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

const fingerprintDefinition = `
apiVersion: 1
short: demo
name: Demo
run:
  image: %s
  exec: [server]
build:
  base: %s
`

func fingerprintOf(t *testing.T, runImage string, base string) string {
	t.Helper()
	doc := []byte(strings.Replace(strings.Replace(fingerprintDefinition, "%s", runImage, 1), "%s", base, 1))
	d, err := cartridge.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := fingerprint(t.TempDir(), d, doc, cartridge.BuildTargets(d)[0], "sources", cartridge.DefaultInstallerImage)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestFingerprintIgnoresReferencesToTheImageItself(t *testing.T) {
	const digest = "@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	const other = "@sha256:2222222222222222222222222222222222222222222222222222222222222222"
	base := "ghcr.io/pelican-eggs/yolks:debian" + digest

	// Renovate bumps the reference to the game image after every build: no new build.
	first := fingerprintOf(t, "ipshosting/demo:2026.11.29"+digest, base)
	if second := fingerprintOf(t, "docker.io/ipshosting/demo:2026.11.30"+other, base); second != first {
		t.Fatal("a new self reference changed the fingerprint")
	}
	// A new base is a new image.
	if fingerprintOf(t, "ipshosting/demo:2026.11.29"+digest, "ghcr.io/pelican-eggs/yolks:debian"+other) == first {
		t.Fatal("a new base kept the fingerprint")
	}
}

func TestNextCalver(t *testing.T) {
	published := map[string]bool{"2026.11.29": true, "2026.11.29.1": true, "java21-2026.11.29": true}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if published[filepath.Base(r.URL.Path)] {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	hub := &Hub{client: server.Client(), base: server.URL}
	now := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
	for prefix, want := range map[string]string{"": "2026.11.29.2", "java21-": "java21-2026.11.29.1", "java17-": "java17-2026.11.29"} {
		got, err := hub.NextCalVer(context.Background(), "ipshosting/demo", prefix, now)
		if err != nil || got != want {
			t.Errorf("prefix %q: got %q %v, want %q", prefix, got, err, want)
		}
	}
}

func TestSourcesHashCoversOnlyTheRuntime(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		name := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"types.go", "runner/run.go", "cmd/cartridge/main.go", "cmd/cartridge/dev.go", "internal/readme/readme.go", "image/Dockerfile"} {
		write(rel, "a")
	}
	base, err := sourcesHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	for rel, wantChange := range map[string]bool{
		"cmd/cartridge/dev.go": false, "internal/readme/readme.go": false, "internal/registry/registry.go": false,
		"runner/run_test.go": false, "SPEC.md": false, "configfile/testdata/x.xml": false,
		"types.go": true, "runner/run.go": true, "cmd/cartridge/main.go": true, "image/Dockerfile": true,
		"internal/configkey/configkey.go": true, "internal/build/build.go": true, "cmd/cartridge/catalog.go": false,
		"internal/boottest/boottest.go": false, "integration/engine.go": false, "checkcondition.go": false, "query/client.go": true,
		"internal/consolecommands/consolecommands.go": false, "internal/consolecommands/console-commands.v1.json": false,
	} {
		write(rel, "b")
		got, err := sourcesHash(dir)
		if err != nil {
			t.Fatal(err)
		}
		if changed := got != base; changed != wantChange {
			t.Errorf("%s: fingerprint changed = %v, want %v", rel, changed, wantChange)
		}
		base = got
	}
}

func TestFingerprintOfAContextInTheGameDirectory(t *testing.T) {
	const definition = "apiVersion: 1\nshort: demo\nname: Demo\nrun:\n  image: ipshosting/demo:%s@sha256:1111111111111111111111111111111111111111111111111111111111111111\n  exec: [server]\nbuild:\n  context: .\n"
	root := t.TempDir()
	dir := filepath.Join(root, "games", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sum := func(tag string) string {
		t.Helper()
		doc := []byte(strings.Replace(definition, "%s", tag, 1))
		write("game.yaml", string(doc))
		d, err := cartridge.Parse(doc)
		if err != nil {
			t.Fatal(err)
		}
		fp, err := fingerprint(root, d, doc, cartridge.BuildTargets(d)[0], "sources", cartridge.DefaultInstallerImage)
		if err != nil {
			t.Fatal(err)
		}
		return fp
	}
	write("Dockerfile", "FROM scratch\n")
	write("README.md", "a")
	first := sum("2026.11.29")
	// The self reference in game.yaml and the generated README are not part of the context hash.
	write("README.md", "b")
	if sum("2026.11.30") != first {
		t.Fatal("the definition or the README changed the fingerprint through the build context")
	}
	write("Dockerfile", "FROM scratch\nENV A=1\n")
	if sum("2026.11.30") == first {
		t.Fatal("a new Dockerfile kept the fingerprint")
	}
}

func TestPlanRejectsUnknownGames(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	builds, err := Plan(root, "terraria, valheim")
	if err != nil {
		t.Fatal(err)
	}
	if len(builds) != 2 || builds[0].Short != "terraria" || builds[1].Short != "valheim" {
		t.Fatalf("unexpected builds %+v", builds)
	}
	// A typo in the only input of the workflow must fail instead of planning nothing.
	if _, err := Plan(root, "terraria,valhiem"); err == nil || !strings.Contains(err.Error(), "valhiem") {
		t.Fatalf("expected an error for the unknown game, got %v", err)
	}
}

func TestResolveImage(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/namespaces/ipshosting/repositories/installer/tags/v1":
			w.Write([]byte(`{"name":"v1","digest":"` + digest + `"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	hub := &Hub{client: server.Client(), base: server.URL}
	ctx := t.Context()
	if got, err := hub.ResolveImage(ctx, "ipshosting/installer:v1"); err != nil || got != "ipshosting/installer:v1@"+digest {
		t.Fatalf("resolved %q %v", got, err)
	}
	if got, err := hub.ResolveImage(ctx, "ipshosting/installer:v2"); err != nil || got != "ipshosting/installer:v2" {
		t.Fatalf("unpublished %q %v", got, err)
	}
	pinned := "ipshosting/installer:2026.12.01@" + digest
	if got, err := hub.ResolveImage(ctx, pinned); err != nil || got != pinned {
		t.Fatalf("pinned %q %v", got, err)
	}
	if _, err := hub.ResolveImage(ctx, "ghcr.io/x/y:v1"); err == nil {
		t.Fatal("non-hub reference accepted")
	}
}

func TestFingerprintFollowsTheInstaller(t *testing.T) {
	doc := []byte(strings.Replace(strings.Replace(fingerprintDefinition, "%s", "ghcr.io/pelican-eggs/yolks:debian@sha256:"+strings.Repeat("1", 64), 1), "%s", "ghcr.io/pelican-eggs/yolks:debian@sha256:"+strings.Repeat("1", 64), 1))
	d, err := cartridge.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := fingerprint(t.TempDir(), d, doc, cartridge.BuildTargets(d)[0], "sources", "ipshosting/installer:v1@sha256:"+strings.Repeat("a", 64))
	b, _ := fingerprint(t.TempDir(), d, doc, cartridge.BuildTargets(d)[0], "sources", "ipshosting/installer:v1@sha256:"+strings.Repeat("b", 64))
	if a == b {
		t.Fatal("a new installer build kept the fingerprint")
	}
}

func TestHubRetriesRateLimits(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	var waits []time.Duration
	hub := &Hub{client: server.Client(), base: server.URL, sleep: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	exists, err := hub.TagExists(t.Context(), "ipshosting/valheim", "fp-1")
	if err != nil || !exists || calls != 3 || len(waits) != 2 || waits[0] != 7*time.Second {
		t.Fatalf("exists %v err %v calls %d waits %v", exists, err, calls, waits)
	}

	// Still limited after every attempt: the error names the status.
	calls = -100
	waits = nil
	if _, err := hub.TagExists(t.Context(), "ipshosting/valheim", "fp-1"); err == nil || !strings.Contains(err.Error(), "429") || len(waits) != hubAttempts-1 {
		t.Fatalf("err %v waits %v", err, waits)
	}
}
