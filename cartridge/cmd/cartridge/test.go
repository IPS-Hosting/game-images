package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/internal/boottest"
	"github.com/ips-hosting/game-images/cartridge/internal/build"
)

// errTestFailed makes the command exit with 1 after the report.
var errTestFailed = errors.New("the boot test failed")

// runTest builds the game image of a catalog definition (or takes -image) and boot-tests it with the local
// container engine: start with installation, ready, query, graceful stop, restart, ready, stop.
func runTest(args []string) error {
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	variant := flags.String("variant", "", "variant tag (e.g. java21); default: the default variant")
	image := flags.String("image", "", "test this image instead of building ipshosting/<short>:dev")
	settings := settingFlags{}
	flags.Var(settings, "set", "setting value key=value (repeatable)")
	timeout := flags.Duration("timeout", 30*time.Minute, "time for the first start including the installation")
	queryTimeout := flags.Duration("query-timeout", 3*time.Minute, "time for the query after the server is ready")
	keep := flags.Bool("keep", false, "keep the container and the data volume")
	jsonReport := flags.Bool("json", false, "print the report as JSON on stdout")
	memory := flags.Int("memory", 0, "hard memory limit of the container in MiB, swap included (default: requirements.minRam)")
	cpus := flags.Float64("cpus", 0, "CPU limit of the container (default: requirements.minCpuThreads)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	d, file, err := singleDefinition(flags.Args())
	if err != nil {
		return err
	}
	// The container always runs with limits: without them the server would size itself by the whole host. Omitted
	// flags default to the requirements of the definition; explicit values are taken as they are and checked.
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["memory"] {
		*memory = d.Requirements.MinRAM
	}
	if !set["cpus"] {
		*cpus = d.Requirements.MinCPUThreads
	}
	if (!set["memory"] && *memory <= 0) || (!set["cpus"] && *cpus <= 0) {
		return fmt.Errorf("%s has no minRam/minCpuThreads in requirements: pass -memory (MiB) and -cpus", d.Short)
	}
	// Before the engine and the build: a test that does not fit the budget does no work.
	if err := boottest.CheckLimits(d, *memory, *cpus); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	engine, err := build.DetectEngine()
	if err != nil {
		return err
	}

	variantValue := ""
	if *image == "" {
		if *image, variantValue, err = buildDev(ctx, engine, d, file, *variant); err != nil {
			return err
		}
	} else if variantValue, err = variantOf(d, *variant); err != nil {
		return err
	}

	report, err := boottest.Run(ctx, d, boottest.Options{
		Engine: engine.Command, Image: *image, Variant: variantValue, Settings: settings,
		ReadyTimeout: *timeout, QueryTimeout: *queryTimeout, Keep: *keep, Log: os.Stderr,
		MemoryMB: *memory, CPUs: *cpus,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "\n%s %s\n", d.Short, *image)
	for _, phase := range report.Phases {
		fmt.Fprintf(os.Stderr, "  %-20s %-4s %8s  %s\n", phase.Name, phase.Status, (time.Duration(phase.DurationMs) * time.Millisecond).Round(time.Second), phase.Error)
	}
	if *jsonReport {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return err
		}
	}
	if !report.OK {
		return errTestFailed
	}
	fmt.Fprintln(os.Stderr, "boot test passed")
	return nil
}

// variantOf returns the value of the image variant setting for a variant tag ("" for the default variant).
func variantOf(d *cartridge.Definition, tag string) (string, error) {
	for _, target := range cartridge.BuildTargets(d) {
		if (tag == "" && (target.Default || target.Variant == "")) || (tag != "" && target.Tag == tag) {
			return target.Variant, nil
		}
	}
	return "", fmt.Errorf("%s has no variant %q", d.Short, tag)
}
