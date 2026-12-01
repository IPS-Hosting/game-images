package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDockerfileBases(t *testing.T) {
	root := t.TempDir()
	digest := "@sha256:" + strings.Repeat("a", 64)
	files := map[string]string{
		"games/a/Dockerfile": "FROM docker.io/library/eclipse-temurin:25" + digest + " AS jre\nFROM jre AS again\n" +
			"FROM --platform=linux/amd64 docker.io/library/ubuntu:24.04" + digest + "\nCOPY --from=jre /a /a\n" +
			"COPY --from=mcr.microsoft.com/dotnet/aspnetcore:8.0" + digest + " /usr/share/dotnet /usr/share/dotnet\n",
		"games/b/Dockerfile":         "FROM ubuntu:24.04\n",
		"games/c/Dockerfile":         "FROM evil.example.com/x:1" + digest + "\n",
		"cartridge/image/Dockerfile": "ARG BASE\nFROM ${BASE}\n",
		".github/x/Dockerfile":       "FROM ignored\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bases, problems, err := CheckDockerfileBases(root)
	if err != nil {
		t.Fatal(err)
	}
	var images []string
	for _, base := range bases {
		images = append(images, base.Image)
	}
	if len(bases) != 5 {
		t.Fatalf("bases %v", images)
	}
	// Not pinned; not allowed (two: the registry of games/c and Microsoft's, which is not on the allowlist).
	if len(problems) != 3 || !strings.Contains(problems[0], "games/a/Dockerfile:5") || !strings.Contains(problems[1], "games/b/Dockerfile:1") ||
		!strings.Contains(problems[2], "games/c/Dockerfile:1") {
		t.Fatalf("problems %v", problems)
	}
}
