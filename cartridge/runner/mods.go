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
	"github.com/ips-hosting/game-images/cartridge/mods"
)

// installMods resolves the mods of the plan with the CurseForge API (the user's own key) and
// installs them. A listed mod that cannot be installed is logged and skipped, so the server
// still starts with the others; without a key or without CurseForge the installed mods stay.
// All CurseForge directories are installed together, as they share one stash.
func installMods(ctx context.Context, d *cartridge.Definition, plans []cartridge.PlanMods, root *os.Root, dataPath string, log *slog.Logger) error {
	var dirs []mods.Dir
	listed := 0
	for _, plan := range plans {
		for _, skipped := range plan.Skipped {
			log.Warn("cartridge: mod skipped: " + skipped)
		}
		if plan.Provider == cartridge.ModProviderSteamWorkshop {
			if err := installWorkshop(ctx, d, plan, root, log); err != nil {
				return err
			}
			continue
		}
		if plan.Provider != cartridge.ModProviderCurseForge {
			return fmt.Errorf("mods provider %q is not supported", plan.Provider)
		}
		dir, err := resolveCurseForge(ctx, plan, log)
		if err != nil {
			return err
		}
		listed += len(dir.Files)
		dirs = append(dirs, dir)
	}
	if len(dirs) == 0 {
		return nil
	}
	result, err := mods.InstallDirs(ctx, fetch.DefaultClient, root, cartridge.ModProviderCurseForge, dirs, freeBytes(dataPath), func(format string, args ...any) {
		log.Info("cartridge: " + fmt.Sprintf(format, args...))
	})
	if err != nil {
		return err
	}
	for _, problem := range result.Errors {
		log.Warn("cartridge: " + problem.Error())
	}
	if len(result.Errors) > 0 && len(result.Installed) == 0 && listed > 0 {
		log.Warn("cartridge: no mod could be installed")
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return nil
}

// resolveCurseForge resolves the files of one CurseForge directory. Without a key or without
// CurseForge the directory keeps its installed mods (Dir.Keep).
func resolveCurseForge(ctx context.Context, plan cartridge.PlanMods, log *slog.Logger) (mods.Dir, error) {
	dir := mods.Dir{Dir: plan.Dir, Retain: map[int]bool{}}
	if len(plan.Mods) == 0 {
		return dir, nil
	}
	key := strings.TrimSpace(os.Getenv(envCurseForge))
	if key == "" {
		// The server still starts (definitions may list mods by default); installed mods stay.
		log.Warn(fmt.Sprintf("cartridge: %d mod(s) are listed, but %s is not set, so they are not installed or updated: create an API key at https://console.curseforge.com", len(plan.Mods), envCurseForge))
		dir.Keep = true
		return dir, nil
	}
	log.Info(fmt.Sprintf("cartridge: resolving %d mod(s) with CurseForge", len(plan.Mods)))
	resolved, failed, err := (&mods.CurseForge{APIKey: key}).Resolve(ctx, plan)
	if err != nil {
		if ctx.Err() != nil {
			return dir, ctx.Err()
		}
		// The installed mods stay as they are when CurseForge is not reachable.
		log.Warn("cartridge: mods were not updated: " + err.Error())
		dir.Keep = true
		return dir, nil
	}
	dir.Files = resolved
	for _, problem := range failed {
		// A mod that cannot be resolved keeps its installed files.
		log.Warn("cartridge: mod skipped: " + problem.Error())
		dir.Retain[problem.ModID] = true
	}
	return dir, nil
}

// installWorkshop downloads the Steam Workshop items of a plan with steamcmd of the image and links them. Items that
// cannot be downloaded are logged and skipped, so the server still starts with the others.
func installWorkshop(ctx context.Context, d *cartridge.Definition, plan cartridge.PlanMods, root *os.Root, log *slog.Logger) error {
	if plan.Stage != nil && plan.Stage.Steamcmd != nil {
		stage := *plan.Stage
		steamcmd := *stage.Steamcmd
		stage.Steamcmd = &steamcmd
		for attempt := 1; attempt <= cartridge.WorkshopAttempts && len(steamcmd.WorkshopItems) > 0; attempt++ {
			// A stop between two attempts ends the install: the game has not started yet, so nobody else would
			// see the signal.
			if err := ctx.Err(); err != nil {
				return err
			}
			log.Info(fmt.Sprintf("cartridge: downloading %d Steam Workshop item(s) (attempt %d/%d)", len(steamcmd.WorkshopItems), attempt, cartridge.WorkshopAttempts))
			if err := runStage(ctx, d, stage, root); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Warn("cartridge: Steam Workshop download: " + err.Error())
			}
			steamcmd.WorkshopItems = mods.RetryWorkshopItems(root, plan)
		}
	}
	if err := linkWorkshop(root, plan, log); err != nil {
		log.Warn("cartridge: Steam Workshop mods: " + err.Error())
	}
	return ctx.Err()
}

// linkWorkshop links the downloaded Steam Workshop items of a plan and logs what could not be linked.
func linkWorkshop(root *os.Root, plan cartridge.PlanMods, log *slog.Logger) error {
	result, err := mods.LinkWorkshop(root, plan, func(format string, args ...any) {
		log.Info("cartridge: " + fmt.Sprintf(format, args...))
	})
	if err != nil {
		return err
	}
	for _, problem := range result.Errors {
		log.Warn("cartridge: " + problem.Error())
	}
	return nil
}
