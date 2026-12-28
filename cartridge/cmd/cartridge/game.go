package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/build"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/images"
	"github.com/ips-hosting/game-images/cartridge/internal/readme"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// runCheck checks definitions: schema, semantics and the default render; for definitions of the catalog also the
// directory name, the build context, the cover, the config schemas, the console commands and the generated files.
func runCheck(args []string) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}
	files, err := catalog.Resolve(flags.Args())
	if err != nil {
		return err
	}
	failed := 0
	for _, file := range files {
		// The repository of the definition, not of the working directory ("" outside of a repository).
		root, _ := catalog.Root(filepath.Dir(file))
		if err := checkFile(root, file); err != nil {
			failed++
			for _, line := range strings.Split(err.Error(), "\n") {
				// GitHub Actions annotation format, readable in a terminal too.
				fmt.Printf("::error file=%s::%s\n", displayPath(root, file), line)
			}
			continue
		}
		fmt.Printf("ok %s\n", displayPath(root, file))
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d definition(s) invalid", failed, len(files))
	}
	fmt.Printf("%d definition(s) valid\n", len(files))
	return nil
}

// checkFile checks one definition. root is the repository root ("" outside the repository).
func checkFile(root string, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	d, err := parseFile(data)
	if err != nil {
		return err
	}
	if root == "" || !catalog.InCatalog(root, file) {
		return nil
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	if dir := filepath.Base(filepath.Dir(abs)); d.Short != dir {
		return fmt.Errorf("short %q must equal the directory name %q", d.Short, dir)
	}
	if err := catalog.CheckSource(filepath.Dir(abs)); err != nil {
		return err
	}
	if err := checkBuildContexts(root, d); err != nil {
		return err
	}
	if err := catalog.CheckCover(filepath.Dir(abs)); err != nil {
		return err
	}
	if err := catalog.CheckCoverCredit(filepath.Dir(abs)); err != nil {
		return err
	}
	if _, err := catalog.ConfigSchemas(filepath.Dir(abs), d); err != nil {
		return err
	}
	if _, err := catalog.ModCatalogs(filepath.Dir(abs), d); err != nil {
		return err
	}
	catalogs, err := catalog.ConsoleCommandCatalogs(root)
	if err != nil {
		return err
	}
	if err := catalog.CheckConsoleCommands(filepath.Dir(abs), d, catalogs); err != nil {
		return err
	}
	if err := catalog.CheckIntegration(filepath.Dir(abs), d); err != nil {
		return err
	}
	existing, _ := os.ReadFile(filepath.Join(filepath.Dir(file), "README.md"))
	if !bytes.Equal(existing, readme.Game(d)) {
		return errors.New("README.md is not current, run: cartridge catalog generate")
	}
	return nil
}

// checkBuildContexts requires the build block of catalog definitions and the Dockerfile of every build context.
func checkBuildContexts(root string, d *cartridge.Definition) error {
	if d.Build == nil {
		return errors.New("/build: catalog definitions need a build block (game image)")
	}
	for _, target := range cartridge.BuildTargets(d) {
		if target.Context == "" {
			continue
		}
		dir := cartridge.BuildContextDir(d.Short, target.Context)
		if _, err := os.Stat(filepath.Join(root, dir, "Dockerfile")); err != nil {
			return fmt.Errorf("/build: context %s has no Dockerfile", dir)
		}
	}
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
	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	settings := settingFlags{}
	flags.Var(settings, "set", "setting value key=value (repeatable)")
	install := flags.Bool("install", false, "render the install plan instead of the start plan")
	validateFiles := flags.Bool("validate", false, "with -install: request file validation")
	if err := flags.Parse(args); err != nil {
		return err
	}
	d, _, err := singleDefinition(flags.Args())
	if err != nil {
		return err
	}
	values := cartridge.DefaultValues(d)
	for key, value := range settings {
		values.Settings[key] = value
	}

	var plan any
	if *install {
		plan, err = cartridge.RenderInstall(d, values, cartridge.InstallOptions{Validate: *validateFiles})
	} else {
		plan, err = cartridge.Render(d, values)
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(plan)
}

// runBuild builds the game image of a catalog definition with the local container engine, tags it
// ipshosting/<short>:dev (<variant tag>-dev for a variant) and prints the command that runs it.
func runBuild(args []string) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	variant := flags.String("variant", "", "variant tag (e.g. java21); default: the default variant")
	if err := flags.Parse(args); err != nil {
		return err
	}
	d, file, err := singleDefinition(flags.Args())
	if err != nil {
		return err
	}
	engine, err := build.DetectEngine()
	if err != nil {
		return err
	}
	image, _, err := buildDev(context.Background(), engine, d, file, *variant)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\nBuilt %s. Run it with:\n\n", image)
	fmt.Print(readme.RunCommand(d, engine.Name(), image))
	return nil
}

// buildDev builds the game image of a variant ("": the default) of a catalog definition, tagged
// ipshosting/<short>:dev (<variant tag>-dev for a variant). It returns the image and the value of the variant setting.
func buildDev(ctx context.Context, engine *build.Engine, d *cartridge.Definition, file string, variant string) (string, string, error) {
	root, err := catalog.Root(filepath.Dir(file))
	if err != nil {
		return "", "", err
	}
	if !catalog.InCatalog(root, file) {
		return "", "", fmt.Errorf("%s: building needs the definition at games/<short>/game.yaml of the repository", file)
	}
	builds, err := images.Plan(root, d.Short)
	if err != nil {
		return "", "", err
	}
	index := slices.IndexFunc(builds, func(b images.Build) bool {
		if variant == "" {
			return slices.Contains(b.Tags, "latest")
		}
		return b.Tags[0] == variant
	})
	if index < 0 {
		return "", "", fmt.Errorf("%s has no variant %q", d.Short, variant)
	}
	spec := builds[index].Spec
	tag := "dev"
	if spec.Variant != "" {
		tag = spec.Tags[0] + "-dev"
	}
	spec.Tags = []string{tag}
	if err := engine.Build(ctx, root, spec); err != nil {
		return "", "", err
	}
	return cartridge.NormalizeImage(spec.Image + ":" + tag), spec.Variant, nil
}

// singleDefinition parses the one definition of the arguments (default: the working directory).
func singleDefinition(args []string) (*cartridge.Definition, string, error) {
	files, err := catalog.Resolve(args)
	if err != nil {
		return nil, "", err
	}
	if len(files) != 1 {
		return nil, "", fmt.Errorf("expected one definition, got %d", len(files))
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		return nil, "", err
	}
	d, err := parseFile(data)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", files[0], err)
	}
	return d, files[0], nil
}

// parseFile runs the JSON schema check and the strict parse with semantic checks.
func parseFile(data []byte) (*cartridge.Definition, error) {
	if err := schema.ValidateSchema(data); err != nil {
		return nil, err
	}
	return cartridge.Parse(data)
}

// displayPath returns the path of a file relative to the repository root when it is inside of it.
func displayPath(root string, file string) string {
	if root != "" {
		if abs, err := filepath.Abs(file); err == nil {
			if rel, err := filepath.Rel(root, abs); err == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	return file
}
