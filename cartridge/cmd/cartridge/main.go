// Command cartridge runs and checks Cartridge game definitions.
//
// In game containers (the runner, package runner):
//
//	cartridge run                       run the game of a standalone image: settings from the environment,
//	                                    install, mods, start (entrypoint of ipshosting/<short>)
//	cartridge init <plan>               apply the config files and pre-start hooks of an engine's plan, then
//	                                    run the game process as PID 1 (entrypoint on the platform)
//	cartridge hooks <plan>              apply the file operations of a plan only (post-install hooks)
//	cartridge snapshot-env <file>       record the environment of the image (build step of the standalone image)
//
// For development and CI:
//
//	cartridge validate [-root dir]        validate games/<short>/game.yaml
//	cartridge render [flags] <game.yaml>  print the start (or install) plan as JSON
//	cartridge images [-check] [-root dir] list the digest-pinned images; -check verifies them
//	cartridge images plan [-root dir]     print the build matrix of the standalone images that changed (JSON)
//	cartridge readme [-check] [-root dir] write games/<short>/README.md; -check fails when one is not current
//	cartridge schema                      print the JSON schema
//
// The runner commands are in this file: it is part of the fingerprint of the standalone images, the development
// commands (dev.go, images.go, readme.go and the internal packages they use) are not.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/ips-hosting/game-images/cartridge/runner"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "run", "init", "hooks", "snapshot-env":
		os.Exit(runRunner(os.Args[1], args))
	case "validate":
		err = runValidate(args)
	case "render":
		err = runRender(args)
	case "images":
		if len(args) > 0 && args[0] == "plan" {
			err = runImagesPlan(args[1:])
		} else {
			err = runImages(args)
		}
	case "readme":
		err = runReadme(args)
	case "schema":
		_, err = os.Stdout.Write(schema.JSON())
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runRunner runs a runner command and returns the exit code of the process.
func runRunner(command string, args []string) int {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil)).With(slog.String("component", "cartridge"))
	fail := func(err error) int {
		log.Error(err.Error())
		return 1
	}
	switch {
	case command == "run" && len(args) == 0:
		code, err := runner.Run(log)
		if err != nil {
			return fail(err)
		}
		return code
	case command == "init" && len(args) == 1:
		code, err := runner.Init(args[0], log)
		if err != nil {
			return fail(err)
		}
		return code
	case command == "hooks" && len(args) == 1:
		if err := runner.Hooks(args[0], log); err != nil {
			return fail(err)
		}
		return 0
	case command == "snapshot-env" && len(args) == 1:
		if err := runner.SnapshotEnv(args[0]); err != nil {
			return fail(fmt.Errorf("failed to record the image environment: %w", err))
		}
		return 0
	}
	usage()
	return 2
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: cartridge <command>
  run | init <plan> | hooks <plan> | snapshot-env <file>
  validate [-root dir] | render [-set key=value] [-install] [-validate] <game.yaml>
  images [-check] [-root dir] | images plan [-root dir] [-all] [-only a,b] | readme [-check] [-root dir] | schema`)
	os.Exit(2)
}
