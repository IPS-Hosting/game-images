package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/build"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/images"
	"github.com/ips-hosting/game-images/cartridge/internal/readme"
	"github.com/ips-hosting/game-images/cartridge/internal/registry"
)

// runCatalog runs the commands on the whole repository. The repository root is found from the working directory
// upwards (-root overrides it).
func runCatalog(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	command, args := args[0], args[1:]
	if command == "integration" {
		return runIntegration(args)
	}
	// catalog images check: a subcommand of images, like catalog check.
	if command == "images" && len(args) > 0 && args[0] == "check" {
		command, args = "images check", args[1:]
	}
	flags := flag.NewFlagSet("catalog "+command, flag.ContinueOnError)
	rootFlag := flags.String("root", "", "repository root (default: found from the working directory)")
	all := flags.Bool("all", false, "plan: include images whose fingerprint is already published")
	only := flags.String("only", "", "plan: comma-separated game shorts (default: every game)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	root := *rootFlag
	if root == "" {
		var err error
		if root, err = catalog.Root("."); err != nil {
			return err
		}
	}
	if flags.NArg() > 0 && command != "build" {
		return errUsage
	}
	switch command {
	case "check":
		return catalogCheck(root)
	case "generate":
		return catalogGenerate(root)
	case "images":
		return catalogImages(root, false)
	case "images check":
		return catalogImages(root, true)
	case "plan":
		return catalogPlan(root, *all, *only)
	case "build":
		if flags.NArg() != 1 {
			return errUsage
		}
		return catalogBuild(root, flags.Arg(0))
	}
	return errUsage
}

// catalogCheck checks every definition (see checkFile) and the game list of the repository README.
func catalogCheck(root string) error {
	files, err := catalog.Files(root)
	if err != nil {
		return err
	}
	failed := 0
	var definitions []*cartridge.Definition
	for _, file := range files {
		if err := checkFile(root, file); err != nil {
			failed++
			for _, line := range strings.Split(err.Error(), "\n") {
				fmt.Printf("::error file=%s::%s\n", displayPath(root, file), line)
			}
			continue
		}
		data, _ := os.ReadFile(file)
		d, _ := cartridge.Parse(data)
		definitions = append(definitions, d)
		fmt.Printf("ok %s\n", displayPath(root, file))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d definition(s) invalid", failed, len(files))
	}
	// Every directory below games/ is a game: the tools that walk games/*/ would take anything else for one.
	nonGames, err := catalog.NonGames(root)
	if err != nil {
		return err
	}
	for _, dir := range nonGames {
		fmt.Printf("::error file=%s::not a game (no %s); files for several games belong outside games/, e.g. %s/\n", dir, catalog.DefinitionFile, catalog.ConsoleCommandCatalogDir)
	}
	if len(nonGames) > 0 {
		return fmt.Errorf("%d director(ies) below games/ without a game", len(nonGames))
	}
	// The bases of the Dockerfiles (game build contexts, own base images, the game image) are pinned and allowed like
	// the images of the definitions; `catalog images check` checks that they exist.
	_, problems, err := catalog.CheckDockerfileBases(root)
	if err != nil {
		return err
	}
	for _, problem := range problems {
		fmt.Printf("::error::%s\n", problem)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d Dockerfile base(s) not pinned or not allowed", len(problems))
	}
	// A shared catalog of console commands that no game includes is a mistake (a typo in include is an error of
	// the game).
	catalogs, err := catalog.ConsoleCommandCatalogs(root)
	if err != nil {
		return err
	}
	unused, err := catalog.UnusedConsoleCommandCatalogs(root, catalogs)
	if err != nil {
		return err
	}
	for _, name := range unused {
		fmt.Printf("::error file=%s/%s.yaml::no game includes this catalog of console commands\n", catalog.ConsoleCommandCatalogDir, name)
	}
	if len(unused) > 0 {
		return fmt.Errorf("%d unused catalog(s) of console commands", len(unused))
	}
	existing, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		return err
	}
	list, err := readme.List(existing, definitions)
	if err != nil {
		return err
	}
	if !bytes.Equal(existing, list) {
		fmt.Println("::error file=README.md::the game list is not current, run: cartridge catalog generate")
		return fmt.Errorf("README.md is not current")
	}
	fmt.Printf("%d definition(s) valid\n", len(files))
	return nil
}

// catalogGenerate writes games/<short>/game.yaml of every game with a game.yaml.tmpl, games/<short>/README.md of every
// definition (also the Docker Hub description of ipshosting/<short>), games/<short>/console-commands.json and integration.json of every game that has their source,
// and the game list of the repository README.
func catalogGenerate(root string) error {
	files, err := catalog.Files(root)
	if err != nil {
		return err
	}
	catalogs, err := catalog.ConsoleCommandCatalogs(root)
	if err != nil {
		return err
	}
	write := func(target string, content []byte) error {
		if existing, err := os.ReadFile(target); err == nil && bytes.Equal(existing, content) {
			return nil
		}
		fmt.Printf("wrote %s\n", displayPath(root, target))
		return os.WriteFile(target, content, 0o644)
	}
	var definitions []*cartridge.Definition
	for _, file := range files {
		source, err := catalog.Source(filepath.Dir(file))
		if err != nil {
			return fmt.Errorf("%s: %w", displayPath(root, filepath.Dir(file)), err)
		}
		if source != nil {
			if err := write(file, source); err != nil {
				return err
			}
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		definitions = append(definitions, d)
		if err := write(filepath.Join(filepath.Dir(file), "README.md"), readme.Game(d)); err != nil {
			return err
		}
		commands, err := catalog.ConsoleCommands(filepath.Dir(file), d, catalogs)
		if err != nil {
			return fmt.Errorf("%s: %w", displayPath(root, filepath.Dir(file)), err)
		}
		integration, err := catalog.Integration(filepath.Dir(file), d)
		if err != nil {
			return fmt.Errorf("%s: %w", displayPath(root, filepath.Dir(file)), err)
		}
		for name, content := range map[string][]byte{catalog.ConsoleCommandsJSONFile: commands, catalog.IntegrationJSONFile: integration} {
			target := filepath.Join(filepath.Dir(file), name)
			if content != nil {
				if err := write(target, content); err != nil {
					return err
				}
			} else if err := os.Remove(target); err == nil {
				fmt.Printf("removed %s\n", displayPath(root, target))
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	rootReadme := filepath.Join(root, "README.md")
	existing, err := os.ReadFile(rootReadme)
	if err != nil {
		return err
	}
	content, err := readme.List(existing, definitions)
	if err != nil {
		return err
	}
	return write(rootReadme, content)
}

// catalogImages prints every digest-pinned image reference of the catalog once (input for mirroring into the
// platform registry). With check it verifies against the registries, without pulling, that every pinned digest
// exists (an index must contain linux/amd64) and that every own tag exists; a missing own tag is only a warning.
func catalogImages(root string, check bool) error {
	files, err := catalog.Files(root)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var refs []string
	add := func(image string) {
		if !seen[image] && (strings.Contains(image, "@sha256:") || check) {
			seen[image] = true
			refs = append(refs, image)
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for _, image := range d.Images() {
			add(image)
		}
		for _, stage := range d.Install {
			if stage.Image == "" {
				add(cartridge.DefaultInstallerImage)
			}
		}
	}
	// The bases of the Dockerfiles of the repository (FROM and COPY --from).
	bases, _, err := catalog.CheckDockerfileBases(root)
	if err != nil {
		return err
	}
	for _, base := range bases {
		add(base.Image)
	}
	sort.Strings(refs)
	if !check {
		for _, image := range refs {
			fmt.Println(image)
		}
		return nil
	}
	return reportImages(os.Stdout, registry.NewChecker().CheckAll(context.Background(), refs))
}

// reportImages prints one line per result and fails on any failed check.
func reportImages(out io.Writer, results []registry.Result) error {
	counts := map[string]int{}
	for _, result := range results {
		counts[result.Status]++
		switch result.Status {
		case registry.StatusFail:
			fmt.Fprintf(out, "::error::%s: %s\n", result.Ref, result.Detail)
		case registry.StatusWarn:
			fmt.Fprintf(out, "::warning::%s: %s\n", result.Ref, result.Detail)
		default:
			fmt.Fprintf(out, "ok %s (%s)\n", result.Ref, result.Detail)
		}
	}
	fmt.Fprintf(out, "%d image(s): %d ok, %d warning(s), %d failed\n", len(results), counts[registry.StatusOK], counts[registry.StatusWarn], counts[registry.StatusFail])
	if counts[registry.StatusFail] > 0 {
		return fmt.Errorf("%d image check(s) failed", counts[registry.StatusFail])
	}
	return nil
}

// catalogPlan prints the build matrix of the game images whose fingerprint has no image yet.
//
// Until DefaultInstallerImage is pinned by digest, the installer is resolved to the digest its tag points at now: the
// builds of one plan use the same installer, and a new installer build changes the fingerprints.
func catalogPlan(root string, all bool, only string) error {
	hub := images.NewHub(&http.Client{Timeout: 20 * time.Second})
	ctx := context.Background()
	installer, err := hub.ResolveImage(ctx, cartridge.DefaultInstallerImage)
	if err != nil {
		return err
	}
	if installer == cartridge.DefaultInstallerImage && !strings.Contains(installer, "@") {
		fmt.Fprintf(os.Stderr, "warning: %s is not published yet\n", installer)
	}
	builds, err := images.PlanWith(root, only, installer)
	if err != nil {
		return err
	}
	out := []images.Build{}
	for _, b := range builds {
		fingerprintTag := b.Tags[len(b.Tags)-1]
		if !all {
			exists, err := hub.TagExists(ctx, b.Image, fingerprintTag)
			if err != nil {
				return err
			}
			if exists {
				fmt.Fprintf(os.Stderr, "up to date: %s:%s\n", b.Image, fingerprintTag)
				continue
			}
		}
		calver, err := hub.NextCalVer(ctx, b.Image, images.CalVerPrefix(b), time.Now().UTC())
		if err != nil {
			return err
		}
		b.Tags = append([]string{calver}, b.Tags...)
		out = append(out, b)
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

// catalogBuild builds one entry of the build matrix (a JSON file) with the local container runtime (CI).
func catalogBuild(root string, entryFile string) error {
	data, err := os.ReadFile(entryFile)
	if err != nil {
		return err
	}
	var spec build.Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return fmt.Errorf("%s: %w", entryFile, err)
	}
	engine, err := build.DetectEngine()
	if err != nil {
		return err
	}
	return engine.Build(context.Background(), root, spec)
}
