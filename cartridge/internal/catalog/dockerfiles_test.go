package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

func TestCheckDockerfileBases(t *testing.T) {
	root := t.TempDir()
	digest := "@sha256:" + strings.Repeat("a", 64)
	files := map[string]string{
		"games/a/Dockerfile": "FROM docker.io/library/eclipse-temurin:25" + digest + " AS jre\nFROM jre AS again\n" +
			"FROM --platform=linux/amd64 docker.io/library/ubuntu:24.04" + digest + "\nCOPY --from=jre /a /a\n" +
			"COPY --from=mcr.microsoft.com/dotnet/aspnet:8.0" + digest + " /usr/share/dotnet /usr/share/dotnet\n",
		"games/b/Dockerfile":         "FROM ubuntu:24.04\n",
		"games/c/Dockerfile":         "FROM evil.example.com/x:1" + digest + "\n",
		"cartridge/image/Dockerfile": "ARG BASE\nFROM ${BASE}\n",
		".github/x/Dockerfile":       "FROM ignored\n",
		"bases/pause/Dockerfile": "FROM docker.io/library/golang:1.26" + digest + " AS build\nCOPY --from=tools . ./\n" +
			"FROM scratch\nCOPY --from=build /out/pause /pause\n",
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
	if len(bases) != 6 {
		t.Fatalf("bases %v", images)
	}
	// Not pinned (games/b); not allowed (games/c). The .NET runtime of Microsoft is allowed in Dockerfiles only.
	if len(problems) != 2 || !strings.Contains(problems[0], "games/b/Dockerfile:1") || !strings.Contains(problems[1], "games/c/Dockerfile:1") {
		t.Fatalf("problems %v", problems)
	}
	if err := cartridge.CheckImage("mcr.microsoft.com/dotnet/aspnet:8.0" + digest); err == nil {
		t.Fatal("a definition may use an image of mcr.microsoft.com")
	}
}
