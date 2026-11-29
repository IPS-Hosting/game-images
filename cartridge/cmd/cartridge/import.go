package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/importer"
)

// maxEggSize limits an egg file.
const maxEggSize = 1 << 20

// runImport converts a definition of another catalog into a draft games/<short>/game.yaml.
func runImport(args []string) error {
	if len(args) == 0 || args[0] != "egg" {
		return errUsage
	}
	flags := flag.NewFlagSet("import egg", flag.ContinueOnError)
	short := flags.String("short", "", "game short (default: derived from the egg name)")
	ref := flags.String("ref", "", "upstream reference for sources[].ref (pelican-eggs/<repo>@<sha>:<path>)")
	license := flags.String("license", "MIT", "SPDX id of the upstream license")
	force := flags.Bool("force", false, "overwrite an existing game.yaml")
	stdout := flags.Bool("stdout", false, "print the draft instead of writing games/<short>/game.yaml")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errUsage
	}
	data, err := readEgg(flags.Arg(0))
	if err != nil {
		return err
	}
	egg, err := importer.ParseEgg(data)
	if err != nil {
		return err
	}
	result, err := importer.ConvertEgg(egg, importer.Options{Short: *short, Ref: *ref, License: *license})
	if err != nil {
		return err
	}
	if *stdout {
		_, err := os.Stdout.Write(result.YAML)
		return err
	}
	root, err := catalog.Root(".")
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "games", result.Short)
	file := filepath.Join(dir, catalog.DefinitionFile)
	if _, err := os.Stat(file); err == nil && !*force {
		return fmt.Errorf("%s exists (use -force to overwrite or -short for another name)", displayPath(root, file))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file, result.YAML, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s with %d TODO(import):\n", displayPath(root, file), len(result.TODOs))
	for _, todo := range result.TODOs {
		fmt.Fprintf(os.Stderr, "  - %s\n", todo)
	}
	fmt.Fprintf(os.Stderr, "\nnext: resolve the TODOs, then cartridge check games/%s, cartridge catalog generate, cartridge test games/%s\n", result.Short, result.Short)
	return nil
}

// readEgg reads an egg from a file or an https URL.
func readEgg(source string) ([]byte, error) {
	if !strings.HasPrefix(source, "https://") {
		if strings.Contains(source, "://") {
			return nil, errors.New("only https URLs are allowed")
		}
		f, err := os.Open(source)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readLimited(f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", source, res.Status)
	}
	return readLimited(res.Body)
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxEggSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxEggSize {
		return nil, errors.New("the egg is larger than 1 MiB")
	}
	return data, nil
}
