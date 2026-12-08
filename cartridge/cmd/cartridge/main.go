// Command cartridge checks, builds and runs Cartridge game definitions.
//
// Games (contributors and maintainers; a path is a game directory, its game.yaml, or games/... for every game):
//
//	cartridge check [path...]                       schema, semantics, default render and build context; in the
//	                                                catalog also the directory name and the README
//	cartridge render [-set k=v] [-install] [path]   print the start (or install) plan as JSON
//	cartridge build [-variant tag] [path]           build the game image locally (docker or podman) and print
//	                                                the command that runs it
//	cartridge test [-variant tag] [-set k=v] [path] build and boot-test the image: install, ready, query, stop,
//	                                                restart
//	cartridge import egg [-short s] [-ref r] <file|https-url>
//	                                                draft games/<short>/game.yaml from a Pterodactyl/Pelican egg
//
// Catalog (the repository and CI):
//
//	cartridge catalog check                         check every game, the READMEs and the game list
//	cartridge catalog generate                      write games/<short>/README.md and the game list of README.md
//	cartridge catalog images                        list the pinned images (definitions and Dockerfile bases)
//	cartridge catalog images check                  check that every pinned image exists in its registry
//	cartridge catalog plan [-all] [-only a,b]       print the build matrix of the images that changed (JSON)
//	cartridge catalog build <entry.json>            build one entry of the build matrix
//	cartridge schema                                print the JSON schema
//
// In game containers (package runner, never by hand):
//
//	cartridge run                                   entrypoint of the game image ipshosting/<short>
//	cartridge init <plan>                           entrypoint on the platform: config files and pre-start hooks of the
//	                                                plan of the driver, then the game as its child (it stays PID 1 or
//	                                                a subreaper)
//	cartridge hooks <plan>                          file operations of a plan only (post-install hooks)
//	cartridge snapshot-env <file>                   build step of the game image
//
// Drivers (ipsd) use the Go packages of this module, not this command.
//
// The container commands are in this file: it is part of the fingerprint of the game images, the other files of
// this command are not (they are development tools).
package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/ips-hosting/game-images/cartridge/runner"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// errUsage makes the command print its usage and exit with code 2.
var errUsage = errors.New("usage")

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	command, args := os.Args[1], os.Args[2:]
	var err error
	switch command {
	case "run", "init", "hooks", "snapshot-env":
		os.Exit(runContainer(command, args))
	case "check":
		err = runCheck(args)
	case "render":
		err = runRender(args)
	case "build":
		err = runBuild(args)
	case "test":
		err = runTest(args)
	case "import":
		err = runImport(args)
	case "catalog":
		err = runCatalog(args)
	case "schema":
		_, err = os.Stdout.Write(schema.JSON())
	case "help", "-h", "--help":
		usage()
	default:
		err = errUsage
	}
	switch {
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		usage()
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runContainer runs a container command and returns the exit code of the process.
func runContainer(command string, args []string) int {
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

games (path: a game directory, its game.yaml or games/...; default: the working directory)
  check [path...]                      check definitions
  render [-set k=v] [-install] [path]  print the start or install plan
  build [-variant tag] [path]          build the image locally and print how to run it
  test [-variant tag] [-set k=v] [-image ref] [-keep] [-json] [path]
                                       build and boot-test the image (install, ready, query, stop, restart)
  import egg [-short s] [-ref r] [-stdout] <file|https-url>
                                       draft games/<short>/game.yaml from a Pelican egg

catalog (repository, CI)
  catalog check | generate | images [check] | plan [-all] [-only a,b] | build <entry.json>
  schema

containers (entrypoints of the images)
  run | init <plan> | hooks <plan> | snapshot-env <file>`)
	os.Exit(2)
}
