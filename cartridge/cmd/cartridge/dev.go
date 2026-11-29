package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/registry"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// runValidate checks every definition of the catalog: schema, semantics, default render, the
// short name and the build contexts (CI).
func runValidate(args []string) error {
	flags := flag.NewFlagSet("validate", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	_ = flags.Parse(args)

	files, err := catalog.Files(*root)
	if err != nil {
		return err
	}

	failed := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(*root, file)
		definition, err := parseFile(data)
		if err == nil {
			if dir := filepath.Base(filepath.Dir(file)); definition.Short != dir {
				err = fmt.Errorf("short %q must equal the directory name %q", definition.Short, dir)
			} else {
				err = checkBuildContexts(*root, definition)
			}
		}
		if err != nil {
			failed++
			for _, line := range strings.Split(err.Error(), "\n") {
				// GitHub Actions annotation format, readable in a terminal too.
				fmt.Printf("::error file=%s::%s\n", rel, line)
			}
			continue
		}
		fmt.Printf("ok %s\n", rel)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d definition(s) invalid", failed, len(files))
	}
	fmt.Printf("%d definition(s) valid\n", len(files))
	return nil
}

type settingFlags map[string]string

func (s settingFlags) String() string { return "" }

func (s settingFlags) Set(value string) error {
	key, val, ok := strings.Cut(value, "=")
	if !ok {
		return fmt.Errorf("expected key=value, got %q", value)
	}
	s[key] = val
	return nil
}

// runRender prints the start plan (or with -install the install plan) of a definition as JSON.
func runRender(args []string) error {
	flags := flag.NewFlagSet("render", flag.ExitOnError)
	settings := settingFlags{}
	flags.Var(settings, "set", "setting value key=value (repeatable)")
	install := flags.Bool("install", false, "render the install plan instead of the start plan")
	validateFiles := flags.Bool("validate", false, "with -install: request file validation")
	_ = flags.Parse(args)
	if flags.NArg() != 1 {
		usage()
	}

	data, err := os.ReadFile(flags.Arg(0))
	if err != nil {
		return err
	}
	definition, err := parseFile(data)
	if err != nil {
		return err
	}
	values := cartridge.DefaultValues(definition)
	for key, value := range settings {
		values.Settings[key] = value
	}

	var plan any
	if *install {
		plan, err = cartridge.RenderInstall(definition, values, cartridge.InstallOptions{Validate: *validateFiles})
	} else {
		plan, err = cartridge.Render(definition, values)
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(plan)
}

// parseFile runs the JSON schema check and the strict parse with semantic checks.
func parseFile(data []byte) (*cartridge.Definition, error) {
	if err := schema.ValidateSchema(data); err != nil {
		return nil, err
	}
	return cartridge.Parse(data)
}

// runImages prints every digest-pinned image reference of the catalog once (input for
// mirroring into the platform registry). With -check it verifies against the registries,
// without pulling, that every pinned digest exists (an index must contain linux/amd64) and
// that every own tag exists; a missing own tag is only a warning.
func runImages(args []string) error {
	flags := flag.NewFlagSet("images", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	check := flags.Bool("check", false, "check the references against the registries")
	_ = flags.Parse(args)

	files, err := catalog.Files(*root)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var refs []string
	add := func(image string) {
		if !seen[image] && (strings.Contains(image, "@sha256:") || *check) {
			seen[image] = true
			refs = append(refs, image)
		}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		definition, err := cartridge.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for _, image := range definition.Images() {
			add(image)
		}
		for _, stage := range definition.Install {
			if stage.Image == "" {
				add(cartridge.DefaultInstallerImage)
			}
		}
	}
	sort.Strings(refs)
	if !*check {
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

// checkBuildContexts requires the build block of catalog definitions and the Dockerfile of every build context.
func checkBuildContexts(root string, d *cartridge.Definition) error {
	if d.Build == nil {
		return errors.New("/build: catalog definitions need a build block (standalone image)")
	}
	for _, target := range cartridge.BuildTargets(d) {
		if target.Context == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, target.Context, "Dockerfile")); err != nil {
			return fmt.Errorf("/build: context %s has no Dockerfile", target.Context)
		}
	}
	return nil
}
