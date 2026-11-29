package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

// imageBuild is one entry of the build matrix of the standalone images.
type imageBuild struct {
	Short   string `json:"short"`
	Variant string `json:"variant"`
	// Image is the repository (ipshosting/<short>).
	Image   string `json:"image"`
	Base    string `json:"base"`
	Context string `json:"context"`
	// Steamcmd is true when the definition has steamcmd stages: the image then gets steamcmd of the installer image.
	Steamcmd    bool   `json:"steamcmd"`
	Installer   string `json:"installer"`
	Fingerprint string `json:"fingerprint"`
	// Tags are all tags of the build: the CalVer build tag, the moving tag, latest for the default and the fingerprint
	// tag. The first tag is the CalVer build tag.
	Tags []string `json:"tags"`
	// Readme is the README of the game (Docker Hub description).
	Readme string `json:"readme"`
	// Description is the short Docker Hub description.
	Description string `json:"description"`
}

// fingerprintLength is the length of the fingerprint in the fingerprint tag.
const fingerprintLength = 16

// imagesPlan prints the build matrix of the standalone images whose fingerprint has no image yet.
func imagesPlan(args []string) error {
	flags := flag.NewFlagSet("images plan", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	all := flags.Bool("all", false, "include images whose fingerprint is already published")
	only := flags.String("only", "", "comma-separated game shorts to plan (default: all)")
	_ = flags.Parse(args)

	builds, err := planBuilds(*root, *only)
	if err != nil {
		return err
	}
	hub := &hubClient{client: &http.Client{Timeout: 20 * time.Second}, base: "https://hub.docker.com"}
	ctx := context.Background()
	var out []imageBuild
	for _, build := range builds {
		fingerprintTag := build.Tags[len(build.Tags)-1]
		if !*all {
			exists, err := hub.tagExists(ctx, build.Image, fingerprintTag)
			if err != nil {
				return err
			}
			if exists {
				fmt.Fprintf(os.Stderr, "up to date: %s:%s\n", build.Image, fingerprintTag)
				continue
			}
		}
		calver, err := hub.nextCalver(ctx, build.Image, calverPrefix(build), time.Now().UTC())
		if err != nil {
			return err
		}
		build.Tags = append([]string{calver}, build.Tags...)
		out = append(out, build)
	}
	if out == nil {
		out = []imageBuild{}
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func calverPrefix(build imageBuild) string {
	if build.Variant == "" {
		return ""
	}
	return build.Tags[0] + "-"
}

// planBuilds returns the builds of all definitions, without CalVer tags.
func planBuilds(root string, only string) ([]imageBuild, error) {
	files, err := catalog(root)
	if err != nil {
		return nil, err
	}
	sources, err := sourcesHash(filepath.Join(root, "cartridge"))
	if err != nil {
		return nil, err
	}
	var selected []string
	if only != "" {
		selected = strings.Split(only, ",")
	}
	var builds []imageBuild
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if selected != nil && !slices.Contains(selected, d.Short) {
			continue
		}
		if d.Build == nil {
			return nil, fmt.Errorf("%s: no build block", file)
		}
		readme := filepath.ToSlash(filepath.Join("games", d.Short, "README.md"))
		for _, target := range cartridge.BuildTargets(d) {
			build := imageBuild{
				Short: d.Short, Variant: target.Variant, Image: cartridge.StandaloneRepository + d.Short,
				Base: normalizeRef(target.Base), Context: target.Context, Installer: cartridge.NormalizeImage(cartridge.DefaultInstallerImage), Readme: readme,
				Description: shortDescription(d),
				Steamcmd:    slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Kind == cartridge.StageSteamcmd }),
			}
			if build.Fingerprint, err = fingerprint(root, d, data, target, sources); err != nil {
				return nil, err
			}
			short := build.Fingerprint[:fingerprintLength]
			if target.Variant == "" {
				build.Tags = []string{"latest", "fp-" + short}
			} else {
				build.Tags = []string{target.Tag}
				if target.Default {
					build.Tags = append(build.Tags, "latest")
				}
				build.Tags = append(build.Tags, target.Tag+"-fp-"+short)
			}
			builds = append(builds, build)
		}
	}
	return builds, nil
}

// selfReference matches references to the standalone image of a game, which Renovate updates after every build.
func selfReference(short string) *regexp.Regexp {
	return regexp.MustCompile(`(?:docker\.io/)?` + regexp.QuoteMeta(cartridge.StandaloneRepository+short) + `:[A-Za-z0-9_][A-Za-z0-9._-]*(?:@sha256:[a-f0-9]{64})?`)
}

// fingerprint hashes everything that ends up in a standalone image: the definition (without references to the image
// itself, so that the Renovate update of such a reference after a build does not trigger the next build), the base or
// the build context, the sources of ips-init, the generic Dockerfile, the build script and the context filter.
func fingerprint(root string, d *cartridge.Definition, definition []byte, target cartridge.BuildTarget, sources string) (string, error) {
	hash := sha256.New()
	write := func(parts ...string) {
		for _, part := range parts {
			fmt.Fprintf(hash, "%d:%s\n", len(part), part)
		}
	}
	write("cartridge-image-v1", sources, target.Variant, target.Base, target.Context, cartridge.DefaultInstallerImage)
	write(selfReference(d.Short).ReplaceAllString(string(definition), "SELF"))
	// The build script and the context filter shape the image, too.
	for _, name := range []string{".github/scripts/build-image.sh", ".dockerignore"} {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		write(name, string(content))
	}
	if target.Context != "" {
		contextHash, err := treeHash(filepath.Join(root, target.Context), nil)
		if err != nil {
			return "", fmt.Errorf("build context %s: %w", target.Context, err)
		}
		write(contextHash)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// sourcesHash hashes the cartridge sources that end up in the images (ips-init and the image Dockerfile), without
// tests and without the CLI.
func sourcesHash(dir string) (string, error) {
	return treeHash(dir, func(rel string) bool {
		switch {
		case strings.HasPrefix(rel, "cmd/cartridge/"), strings.HasPrefix(rel, "internal/"), strings.HasSuffix(rel, "_test.go"),
			strings.HasPrefix(rel, "testdata/"), strings.HasSuffix(rel, ".md"):
			return false
		}
		return true
	})
}

// treeHash hashes the regular files of a directory (names, modes and contents) in a stable order.
func treeHash(dir string, include func(rel string) bool) (string, error) {
	hash := sha256.New()
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, name)
		rel = filepath.ToSlash(rel)
		if entry.IsDir() || (include != nil && !include(rel)) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		fmt.Fprintf(hash, "%s %o %d\n", rel, info.Mode().Perm()&0o111, info.Size())
		_, err = io.Copy(hash, f)
		return err
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// hubClient reads tags from the Docker Hub API. Unlike manifest requests, tag lookups do not count as pulls.
type hubClient struct {
	client *http.Client
	base   string
}

func (h *hubClient) tagExists(ctx context.Context, repository string, tag string) (bool, error) {
	namespace, name, _ := strings.Cut(repository, "/")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base+"/v2/namespaces/"+namespace+"/repositories/"+name+"/tags/"+url.PathEscape(tag), nil)
	if err != nil {
		return false, err
	}
	response, err := h.client.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("Docker Hub answered %s for %s:%s", response.Status, repository, tag)
}

// nextCalver returns the next free CalVer build tag <prefix>YYYY.MM.DD[.N]. Build tags are never overwritten.
func (h *hubClient) nextCalver(ctx context.Context, repository string, prefix string, now time.Time) (string, error) {
	base := prefix + now.Format("2006.01.02")
	tag := base
	for n := 1; ; n++ {
		exists, err := h.tagExists(ctx, repository, tag)
		if err != nil || !exists {
			return tag, err
		}
		tag = fmt.Sprintf("%s.%d", base, n)
	}
}

// normalizeRef returns the fully qualified reference (docker.io/...): podman does not resolve short names without a
// prompt.
func normalizeRef(ref string) string {
	if ref == "" {
		return ""
	}
	return cartridge.NormalizeImage(ref)
}

// shortDescription is the Docker Hub short description (at most 100 characters).
func shortDescription(d *cartridge.Definition) string {
	text := d.Name.Text("en") + " dedicated server: one docker run, configured with environment variables"
	if len(text) > 100 {
		text = d.Name.Text("en") + " dedicated server"
	}
	return text
}
