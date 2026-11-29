package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/ips-hosting/game-images/cartridge/internal/images"
)

// runImagesPlan prints the build matrix of the standalone images whose fingerprint has no image yet.
func runImagesPlan(args []string) error {
	flags := flag.NewFlagSet("images plan", flag.ExitOnError)
	root := flags.String("root", ".", "repository root containing games/")
	all := flags.Bool("all", false, "include images whose fingerprint is already published")
	only := flags.String("only", "", "comma-separated game shorts to plan (default: all)")
	_ = flags.Parse(args)

	builds, err := images.Plan(*root, *only)
	if err != nil {
		return err
	}
	hub := images.NewHub(&http.Client{Timeout: 20 * time.Second})
	ctx := context.Background()
	var out []images.Build
	for _, build := range builds {
		fingerprintTag := build.Tags[len(build.Tags)-1]
		if !*all {
			exists, err := hub.TagExists(ctx, build.Image, fingerprintTag)
			if err != nil {
				return err
			}
			if exists {
				fmt.Fprintf(os.Stderr, "up to date: %s:%s\n", build.Image, fingerprintTag)
				continue
			}
		}
		calver, err := hub.NextCalVer(ctx, build.Image, images.CalVerPrefix(build), time.Now().UTC())
		if err != nil {
			return err
		}
		build.Tags = append([]string{calver}, build.Tags...)
		out = append(out, build)
	}
	if out == nil {
		out = []images.Build{}
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
