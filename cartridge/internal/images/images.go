// Package images plans the builds of the game images: one build per game and image
// variant, with a fingerprint over everything that goes into the image, and CalVer tags.
package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/build"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
)

// Build is one entry of the build matrix of the game images: the build plus what CI publishes with it.
type Build struct {
	build.Spec
	// Readme is the README of the game (Docker Hub description).
	Readme string `json:"readme"`
	// Description is the short Docker Hub description.
	Description string `json:"description"`
}

// fingerprintLength is the length of the fingerprint in the fingerprint tag.
const fingerprintLength = 16

// CalVerPrefix returns the prefix of the CalVer tag of a build: "" for the default image,
// "<variant tag>-" for a variant.
func CalVerPrefix(b Build) string {
	if b.Variant == "" {
		return ""
	}
	return b.Tags[0] + "-"
}

// Plan returns the builds of all definitions (only: comma-separated game shorts), without CalVer tags, with the
// installer image cartridge.DefaultInstallerImage.
func Plan(root string, only string) ([]Build, error) {
	return PlanWith(root, only, cartridge.DefaultInstallerImage)
}

// PlanWith is Plan with the given installer image, e.g. DefaultInstallerImage resolved to a digest (ResolveImage):
// the installer is part of every fingerprint, so a new installer build rebuilds the images that copy steamcmd from it.
func PlanWith(root string, only string, installer string) ([]Build, error) {
	files, err := catalog.Files(root)
	if err != nil {
		return nil, err
	}
	sources, err := sourcesHash(filepath.Join(root, "cartridge"))
	if err != nil {
		return nil, err
	}
	var selected []string
	if only != "" {
		for _, short := range strings.Split(only, ",") {
			selected = append(selected, strings.TrimSpace(short))
		}
	}
	var builds []Build
	found := map[string]bool{}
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
		found[d.Short] = true
		if d.Build == nil {
			return nil, fmt.Errorf("%s: no build block", file)
		}
		readme := filepath.ToSlash(filepath.Join("games", d.Short, "README.md"))
		for _, target := range cartridge.BuildTargets(d) {
			entry := Build{
				Spec: build.Spec{
					Short: d.Short, Variant: target.Variant, Image: cartridge.ImageRepository + d.Short,
					Base: normalizeRef(target.Base), Context: contextDir(d.Short, target.Context),
					Installer: cartridge.NormalizeImage(installer), Steamcmd: slices.ContainsFunc(d.Install, func(s cartridge.InstallStage) bool { return s.Kind == cartridge.StageSteamcmd }),
				},
				Readme: readme, Description: shortDescription(d),
			}
			// Only images of steamcmd games copy steamcmd from the installer: a new installer build rebuilds only them.
			fingerprintInstaller := ""
			if entry.Steamcmd {
				fingerprintInstaller = installer
			}
			if entry.Fingerprint, err = fingerprint(root, d, data, target, sources, fingerprintInstaller); err != nil {
				return nil, err
			}
			short := entry.Fingerprint[:fingerprintLength]
			if target.Variant == "" {
				entry.Tags = []string{"latest", "fp-" + short}
			} else {
				entry.Tags = []string{target.Tag}
				if target.Default {
					entry.Tags = append(entry.Tags, "latest")
				}
				entry.Tags = append(entry.Tags, target.Tag+"-fp-"+short)
			}
			builds = append(builds, entry)
		}
	}
	for _, short := range selected {
		if !found[short] {
			return nil, fmt.Errorf("no game %q (games/%s/game.yaml)", short, short)
		}
	}
	return builds, nil
}

// selfReference matches references to the game image of a game, which Renovate updates after every build.
func selfReference(short string) *regexp.Regexp {
	return regexp.MustCompile(`(?:docker\.io/)?` + regexp.QuoteMeta(cartridge.ImageRepository+short) + `:[A-Za-z0-9_][A-Za-z0-9._-]*(?:@sha256:[a-f0-9]{64})?`)
}

// fingerprint hashes everything that ends up in a game image: the definition (without references to the image
// itself, so that the Renovate update of such a reference after a build does not trigger the next build), the base or
// the build context, the sources of the runner, the generic Dockerfile and the context filter.
func fingerprint(root string, d *cartridge.Definition, definition []byte, target cartridge.BuildTarget, sources string, installer string) (string, error) {
	hash := sha256.New()
	write := func(parts ...string) {
		for _, part := range parts {
			fmt.Fprintf(hash, "%d:%s\n", len(part), part)
		}
	}
	write("cartridge-image-v1", sources, target.Variant, target.Base, target.Context, installer)
	write(selfReference(d.Short).ReplaceAllString(string(definition), "SELF"))
	// The context filter shapes the image, too (the build code itself is part of the sources).
	for _, name := range []string{".dockerignore"} {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		write(name, string(content))
	}
	if target.Context != "" {
		dir := contextDir(d.Short, target.Context)
		// The definition is hashed above (without self references) and the README is generated from it: hashing them
		// again as part of a context in the game directory would bring back the build loop. The cover and the file
		// schemas are for the platform only (catalog.InImage).
		inImage := func(string) bool { return true }
		if target.Context == "." {
			inImage = catalog.InImage
		}
		contextHash, err := treeHash(filepath.Join(root, dir), inImage)
		if err != nil {
			return "", fmt.Errorf("build context %s: %w", dir, err)
		}
		write(contextHash)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// sourcesHash hashes the cartridge sources that end up in the images (the runner, the cartridge binary and the image
// Dockerfile). The development commands are left out (internal/readme, internal/registry, internal/images,
// internal/catalog, internal/consolecommands, internal/gen, internal/boottest, internal/importer,
// internal/integrationtest, integration, checkcondition.go and the command files other than
// cmd/cartridge/main.go): they are part of the binary but not used inside an image, and a change of them must not
// rebuild every image. Tests, test data and documentation are left out too.
func sourcesHash(dir string) (string, error) {
	return treeHash(dir, func(rel string) bool {
		for _, dev := range []string{"internal/readme/", "internal/registry/", "internal/images/", "internal/catalog/", "internal/consolecommands/", "internal/gen/", "internal/boottest/", "internal/importer/", "internal/integrationtest/", "integration/", "checkcondition.go"} {
			if strings.HasPrefix(rel, dev) {
				return false
			}
		}
		switch {
		case strings.HasPrefix(rel, "cmd/cartridge/") && rel != "cmd/cartridge/main.go",
			strings.HasSuffix(rel, "_test.go"), strings.HasPrefix(rel, "testdata/"), strings.Contains(rel, "/testdata/"),
			strings.HasSuffix(rel, ".md"):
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

// NewHub returns a Docker Hub client with the given HTTP client.
func NewHub(client *http.Client) *Hub {
	return &Hub{client: client, base: "https://hub.docker.com", sleep: sleepContext}
}

// Hub reads tags from the Docker Hub API. Unlike manifest requests, tag lookups do not count as pulls.
type Hub struct {
	client *http.Client
	base   string
	// sleep waits between retries (a variable for tests).
	sleep func(ctx context.Context, d time.Duration) error
}

// hubAttempts is how often a request is sent when Docker Hub limits the rate (429) or has a temporary error (5xx).
// The plan asks for the tags of every image, which the anonymous rate limit of the Hub API does not always allow.
const hubAttempts = 6

// do sends a GET request and retries it on 429 and 5xx: after Retry-After when Docker Hub sends it, else after 2, 4,
// 8, 16 and 32 seconds.
func (h *Hub) do(request *http.Request) (*http.Response, error) {
	sleep := h.sleep
	if sleep == nil {
		sleep = sleepContext
	}
	for attempt := 1; ; attempt++ {
		response, err := h.client.Do(request)
		if err != nil {
			return nil, err
		}
		retry := response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500
		if !retry || attempt == hubAttempts {
			return response, nil
		}
		wait := time.Duration(1<<attempt) * time.Second
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = min(time.Duration(seconds)*time.Second, 2*time.Minute)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
		response.Body.Close()
		if err := sleep(request.Context(), wait); err != nil {
			return nil, err
		}
	}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (h *Hub) TagExists(ctx context.Context, repository string, tag string) (bool, error) {
	namespace, name, _ := strings.Cut(repository, "/")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base+"/v2/namespaces/"+namespace+"/repositories/"+name+"/tags/"+url.PathEscape(tag), nil)
	if err != nil {
		return false, err
	}
	response, err := h.do(request)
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

// ResolveImage pins a Docker Hub reference that has a tag but no digest to the digest the tag points at now
// (repository:tag@sha256:…). Pinned references and tags that are not published yet are returned unchanged.
func (h *Hub) ResolveImage(ctx context.Context, ref string) (string, error) {
	if strings.Contains(ref, "@") {
		return ref, nil
	}
	name, tag, ok := strings.Cut(strings.TrimPrefix(ref, "docker.io/"), ":")
	if !ok || !strings.Contains(name, "/") || strings.Contains(strings.SplitN(name, "/", 2)[0], ".") {
		return "", fmt.Errorf("%s: not a Docker Hub reference with a tag", ref)
	}
	namespace, repository, _ := strings.Cut(name, "/")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, h.base+"/v2/namespaces/"+namespace+"/repositories/"+repository+"/tags/"+url.PathEscape(tag), nil)
	if err != nil {
		return "", err
	}
	response, err := h.do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNotFound:
		return ref, nil
	case http.StatusOK:
	default:
		return "", fmt.Errorf("Docker Hub answered %s for %s", response.Status, ref)
	}
	var body struct {
		Digest string `json:"digest"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body); err != nil {
		return "", fmt.Errorf("%s: %w", ref, err)
	}
	if !digestPattern.MatchString(body.Digest) {
		return "", fmt.Errorf("%s: Docker Hub returned no digest", ref)
	}
	return ref + "@" + body.Digest, nil
}

var digestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// NextCalVer returns the next free CalVer build tag <prefix>YYYY.MM.DD[.N]. Build tags are never overwritten.
func (h *Hub) NextCalVer(ctx context.Context, repository string, prefix string, now time.Time) (string, error) {
	base := prefix + now.Format("2006.01.02")
	tag := base
	for n := 1; ; n++ {
		exists, err := h.TagExists(ctx, repository, tag)
		if err != nil || !exists {
			return tag, err
		}
		tag = fmt.Sprintf("%s.%d", base, n)
	}
}

// contextDir returns the build context relative to the repository root ("" without a context).
func contextDir(short string, context string) string {
	if context == "" {
		return ""
	}
	return cartridge.BuildContextDir(short, context)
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
