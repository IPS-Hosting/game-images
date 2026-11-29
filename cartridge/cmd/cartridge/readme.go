package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/readme"
)

// runReadme writes games/<short>/README.md of every definition (also the Docker Hub description of ipshosting/<short>).
// With -check it fails instead when a README is not current (CI).
func runReadme(args []string) error {
	flags := flag.NewFlagSet("readme", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	check := flags.Bool("check", false, "fail when a README is not current instead of writing it")
	_ = flags.Parse(args)

	files, err := catalog.Files(*root)
	if err != nil {
		return err
	}
	stale := 0
	update := func(target string, content []byte) error {
		existing, err := os.ReadFile(target)
		if err == nil && bytes.Equal(existing, content) {
			return nil
		}
		if *check {
			rel, _ := filepath.Rel(*root, target)
			fmt.Printf("::error file=%s::not current, run: go run ./cmd/cartridge readme -root ..\n", rel)
			stale++
			return nil
		}
		return os.WriteFile(target, content, 0o644)
	}
	var definitions []*cartridge.Definition
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		d, err := cartridge.Parse(data)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		definitions = append(definitions, d)
		if err := update(filepath.Join(filepath.Dir(file), "README.md"), readme.Game(d)); err != nil {
			return err
		}
	}
	rootReadme := filepath.Join(*root, "README.md")
	existing, err := os.ReadFile(rootReadme)
	if err != nil {
		return err
	}
	content, err := readme.List(existing, definitions)
	if err != nil {
		return err
	}
	if err := update(rootReadme, content); err != nil {
		return err
	}
	if stale > 0 {
		return fmt.Errorf("%d README(s) not current", stale)
	}
	return nil
}
