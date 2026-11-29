// Package build builds a standalone image (cartridge SPEC §10) with the container engine of the machine: docker
// (including OrbStack, Docker Desktop and Colima) or podman. CI (`cartridge catalog build`) and developers
// (`cartridge build`) use the same code, so a local build is the image that CI publishes.
//
// This package is part of the image fingerprint: a change of it rebuilds every image.
package build

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ips-hosting/game-images/cartridge"
)

// Spec is one image build. Its JSON form is an entry of the build matrix (`cartridge catalog plan`).
type Spec struct {
	Short   string `json:"short"`
	Variant string `json:"variant"`
	// Image is the repository (ipshosting/<short>).
	Image string `json:"image"`
	// Base is the pinned base image; empty when Context is set.
	Base string `json:"base"`
	// Context is the directory with the Dockerfile of the base, relative to the repository root.
	Context string `json:"context"`
	// Steamcmd copies steamcmd of the installer image into the image.
	Steamcmd    bool   `json:"steamcmd"`
	Installer   string `json:"installer"`
	Fingerprint string `json:"fingerprint"`
	// Tags are the tags of the image (repository Image). The first one is the CalVer build tag in CI.
	Tags []string `json:"tags"`
}

// Platform is the platform of every image: the game hosts are amd64, steamcmd is x86. On arm64 machines (Apple
// silicon) the engine builds and runs the images emulated.
const Platform = "linux/amd64"

// Engine is a container engine command line (docker or podman). The standalone image is built FROM the base that the
// engine built just before, so docker needs its default builder (the docker driver of buildx), which sees local images;
// a docker-container builder would try to pull the base.
type Engine struct {
	Command string
	Stdout  io.Writer
	Stderr  io.Writer
}

// DetectEngine returns the engine of CARTRIDGE_ENGINE, else docker, else podman, whichever is installed.
func DetectEngine() (*Engine, error) {
	candidates := []string{"docker", "podman"}
	if name := os.Getenv("CARTRIDGE_ENGINE"); name != "" {
		candidates = []string{name}
	}
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			return &Engine{Command: path, Stdout: os.Stderr, Stderr: os.Stderr}, nil
		}
	}
	return nil, errors.New("no container engine found: install docker (or OrbStack, Docker Desktop) or podman, or set CARTRIDGE_ENGINE")
}

// Name is the command name of the engine (docker or podman), for commands printed to the user.
func (e *Engine) Name() string { return filepath.Base(e.Command) }

func (e *Engine) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, e.Command, args...)
	cmd.Stdout, cmd.Stderr = e.Stdout, e.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", e.Name(), args[0], err)
	}
	return nil
}

// baseCommand returns the JSON argv (entrypoint + cmd) of an image.
func (e *Engine) baseCommand(ctx context.Context, image string) ([]byte, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, e.Command, "image", "inspect", "--format", "{{json .Config.Entrypoint}}\n{{json .Config.Cmd}}", image)
	cmd.Stdout, cmd.Stderr = &out, e.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s image inspect %s: %w", e.Name(), image, err)
	}
	var argv []string
	for _, line := range bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n")) {
		var part []string
		if err := json.Unmarshal(line, &part); err != nil {
			return nil, fmt.Errorf("image %s: invalid entrypoint or cmd: %w", image, err)
		}
		argv = append(argv, part...)
	}
	if argv == nil {
		argv = []string{}
	}
	return json.Marshal(argv)
}

// Build builds the image of spec from the repository root and tags it with every tag of spec.
func (e *Engine) Build(ctx context.Context, root string, spec Spec) error {
	if len(spec.Tags) == 0 {
		return errors.New("no tags")
	}
	base := spec.Base
	if spec.Context != "" {
		base = "localhost/cartridge-base-" + spec.Short + ":build"
		if err := e.run(ctx, "build", "--platform", Platform, "-t", base, filepath.Join(root, spec.Context)); err != nil {
			return err
		}
	} else if err := e.run(ctx, "pull", "--platform", Platform, base); err != nil {
		return err
	}

	// The entrypoint of the standalone image is `cartridge run`; definitions without a command run the command of the
	// base, recorded in a file and a label.
	command, err := e.baseCommand(ctx, base)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, ".build")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "base-command.json"), command, 0o644); err != nil {
		return err
	}

	steamcmd := "0"
	if spec.Steamcmd {
		steamcmd = "1"
	}
	args := []string{"build", "--platform", Platform, "-f", filepath.Join(root, "cartridge", "image", "Dockerfile"),
		"--build-arg", "BASE=" + base,
		"--build-arg", "SHORT=" + spec.Short,
		"--build-arg", "VARIANT=" + spec.Variant,
		"--build-arg", "STEAMCMD=" + steamcmd,
		"--build-arg", "INSTALLER=" + spec.Installer,
		"--build-arg", "FINGERPRINT=" + spec.Fingerprint,
		"--build-arg", "BASE_COMMAND=" + string(command),
	}
	for _, tag := range spec.Tags {
		// Fully qualified: podman would tag a short name as localhost/....
		args = append(args, "-t", cartridge.NormalizeImage(spec.Image+":"+tag))
	}
	return e.run(ctx, append(args, root)...)
}
