package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ips-hosting/game-images/cartridge/integration"
	"github.com/ips-hosting/game-images/cartridge/internal/catalog"
	"github.com/ips-hosting/game-images/cartridge/internal/integrationtest"
)

// runIntegration reads the state of an integration from a running container of the game image, or runs one of its
// actions, with the engine that ipsd uses.
func runIntegration(args []string) error {
	flags := flag.NewFlagSet("integration", flag.ContinueOnError)
	container := flags.String("container", "", "running container of the game image (e.g. from cartridge test -keep)")
	engine := flags.String("engine", "docker", "container engine command")
	socket := flags.String("socket", "/var/run/docker.sock", "API socket of the engine, for console commands")
	action := flags.String("action", "", "run this action, e.g. players.kick")
	row := flags.String("row", "", "row of the action")
	inputs := settingFlags{}
	flags.Var(inputs, "input", "input of the action key=value (repeatable)")
	settle := flags.Duration("settle", 2*time.Second, "time to read the console of the past")
	send := flags.String("send", "", "only send this console command and print the console for -settle")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *container == "" {
		return errors.New("pass -container")
	}
	d, file, err := singleDefinition(flags.Args())
	if err != nil {
		return err
	}
	i, err := catalog.LoadIntegration(filepath.Dir(file), d)
	if err != nil {
		return err
	}
	if i == nil {
		i = &integration.Integration{APIVersion: integration.APIVersion}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	host, err := integrationtest.New(ctx, *engine, *socket, *container, d)
	if err != nil {
		return err
	}
	e := integration.New(i, host)
	if err := host.Follow(ctx, e); err != nil {
		return err
	}
	if *send != "" {
		if err := host.SendCommand(ctx, *send); err != nil {
			return err
		}
		time.Sleep(*settle)
		return nil
	}
	time.Sleep(*settle)
	if *action != "" {
		prepared, err := e.Prepare(ctx, integration.Call{Action: *action, Row: *row, Inputs: inputs}, true)
		if err != nil {
			return err
		}
		if len(prepared.Settings) > 0 {
			fmt.Fprintf(os.Stderr, "settings to write: %v\n", prepared.Settings)
		}
		answer, err := e.Run(ctx, prepared, true)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "ok %s\n", strings.TrimSpace(answer))
		time.Sleep(time.Second)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(e.State(ctx, true)); err != nil {
		return err
	}
	for id, err := range e.Problems() {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", id, err)
	}
	return nil
}
