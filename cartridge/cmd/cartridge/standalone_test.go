package main

import (
	"bytes"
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
	sum, err := fingerprint(t.TempDir(), d, doc, cartridge.BuildTargets(d)[0], "sources")
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestFingerprintIgnoresReferencesToTheImageItself(t *testing.T) {
	const digest = "@sha256:1111111111111111111111111111111111111111111111111111111111111111"
	const other = "@sha256:2222222222222222222222222222222222222222222222222222222222222222"
	base := "ghcr.io/pelican-eggs/yolks:debian" + digest

	// Renovate bumps the reference to the standalone image after every build: no new build.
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
	hub := &hubClient{client: server.Client(), base: server.URL}
	now := time.Date(2026, 11, 29, 23, 0, 0, 0, time.UTC)
	for prefix, want := range map[string]string{"": "2026.11.29.2", "java21-": "java21-2026.11.29.1", "java17-": "java17-2026.11.29"} {
		got, err := hub.nextCalver(context.Background(), "ipshosting/demo", prefix, now)
		if err != nil || got != want {
			t.Errorf("prefix %q: got %q %v, want %q", prefix, got, err, want)
		}
	}
}

// The READMEs of the catalog are generated; CI runs `cartridge readme -check` too.
func TestCatalogReadmesAreCurrent(t *testing.T) {
	files, err := catalog("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		existing, _ := os.ReadFile(filepath.Join(filepath.Dir(file), "README.md"))
		if !bytes.Equal(existing, gameReadme(d)) {
			t.Errorf("%s: README not current, run: go run ./cmd/cartridge readme -root ..", d.Short)
		}
	}
}
