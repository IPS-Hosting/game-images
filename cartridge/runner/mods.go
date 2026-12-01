//go:build linux

package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/fetch"
	"github.com/ips-hosting/game-images/cartridge/lifecycle"
	"github.com/ips-hosting/game-images/cartridge/mods"
)

// standaloneDriver is the driver of `cartridge run` (lifecycle.Driver): install stages run as processes in the game
// container, post-install hooks are applied directly.
type standaloneDriver struct {
	definition *cartridge.Definition
	root       *os.Root
	log        *slog.Logger
}

func (s standaloneDriver) RunStage(ctx context.Context, stage cartridge.PlanStage) error {
	return runStage(ctx, s.definition, stage, s.root)
}

func (s standaloneDriver) ApplyHooks(_ context.Context, ops []cartridge.PlanHookOp) error {
	return Apply(s.root, &Plan{DataPath: s.definition.Run.DataPath, Hooks: ops}, s.log)
}

// slogLog writes the lines of lifecycle steps to the container log.
type slogLog struct{ log *slog.Logger }

func (l slogLog) Info(line string) { l.log.Info("cartridge: " + line) }
func (l slogLog) Warn(line string) { l.log.Warn("cartridge: " + line) }

// curseForgeResolver resolves CurseForge mods with the key of the user (CURSEFORGE_API_KEY, lifecycle.ModResolver).
type curseForgeResolver struct{}

func (curseForgeResolver) ResolveMods(ctx context.Context, plans []cartridge.PlanMods) (*lifecycle.Resolution, error) {
	key := strings.TrimSpace(os.Getenv(envCurseForge))
	if key == "" {
		// The server still starts (definitions may list mods by default); installed mods stay.
		return nil, fmt.Errorf("%s is not set: create an API key at https://console.curseforge.com", envCurseForge)
	}
	client := &mods.CurseForge{APIKey: key}
	var resolution lifecycle.Resolution
	for _, plan := range plans {
		if len(plan.Mods) == 0 {
			continue
		}
		files, failed, err := client.Resolve(ctx, plan)
		if err != nil {
			return nil, errors.New("CurseForge could not be asked: " + err.Error())
		}
		for _, file := range files {
			resolution.Files = append(resolution.Files, lifecycle.ResolvedFile{Dir: plan.Dir, File: file})
		}
		for _, problem := range failed {
			resolution.Unresolved = append(resolution.Unresolved, lifecycle.UnresolvedMod{Dir: plan.Dir, ModID: problem.ModID, Message: problem.Error()})
		}
	}
	return &resolution, nil
}

// installMods installs the mods of the start plan before the game starts (SPEC §11): the Steam Workshop items are
// downloaded with steamcmd of the image (prepare links them), the CurseForge mods are resolved with the key of the user. Problems
// are warnings, so the server starts with the other mods; the only error is the error of ctx (a stop meanwhile).
func installMods(ctx context.Context, d *cartridge.Definition, plans []cartridge.PlanMods, root *os.Root, dataPath string, log *slog.Logger) error {
	logger := slogLog{log}
	lifecycle.LogSkipped(plans, logger)
	driver := standaloneDriver{definition: d, root: root, log: log}
	for _, plan := range lifecycle.WorkshopEntries(plans) {
		// The runner links the items before the hooks, like with `cartridge init` (prepare).
		if err := lifecycle.DownloadWorkshop(ctx, root, plan, driver, logger, lifecycle.WorkshopOptions{}); err != nil {
			return err
		}
	}
	return lifecycle.InstallCurseForge(ctx, fetch.DefaultClient, root, plans, curseForgeResolver{}, freeBytes(dataPath), logger)
}

// linkWorkshop links the downloaded Steam Workshop items of a plan and reports what could not be linked.
func linkWorkshop(root *os.Root, plan cartridge.PlanMods, log lifecycle.Log) {
	result, err := mods.LinkWorkshop(root, plan, func(format string, args ...any) {
		log.Info(fmt.Sprintf(format, args...))
	})
	if err != nil {
		log.Warn("Steam Workshop mods: " + err.Error())
		return
	}
	for _, problem := range result.Errors {
		log.Warn(problem.Error())
	}
}
