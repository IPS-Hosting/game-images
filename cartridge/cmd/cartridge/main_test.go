package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge/internal/registry"
)

func TestReportImages(t *testing.T) {
	results := []registry.Result{
		{Ref: "ghcr.io/eggs/yolks:debian@sha256:aa", Status: registry.StatusOK, Detail: "index"},
		{Ref: "ipshosting/installer:v1", Status: registry.StatusWarn, Detail: "own tag not published yet"},
	}
	var out bytes.Buffer
	if err := reportImages(&out, results); err != nil {
		t.Fatalf("a warning must not fail: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "2 image(s): 1 ok, 1 warning(s), 0 failed") || !strings.Contains(out.String(), "::warning::ipshosting/installer:v1") {
		t.Fatalf("output:\n%s", out.String())
	}
	results = append(results, registry.Result{Ref: "ghcr.io/eggs/arm:x@sha256:bb", Status: registry.StatusFail, Detail: "no linux/amd64"})
	if err := reportImages(&out, results); err == nil {
		t.Fatalf("a failed check must fail")
	}
}
