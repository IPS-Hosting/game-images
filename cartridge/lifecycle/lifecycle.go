// Package lifecycle runs the steps of a game server that every driver runs the same way: the install stages and
// post-install hooks, the download of Steam Workshop items and the installation of CurseForge mods (SPEC §1.2, §3.2,
// §7.4).
//
// A driver is the program that runs a game server: ipsd on the platform, `cartridge run` in a game image. The steps
// that depend on where the server runs are the methods of the interfaces of this package, which every driver
// implements: running one install stage (a container of its own in ipsd, a process in the game container standalone),
// applying post-install hooks, resolving CurseForge mods (the API with the key of the platform, or CurseForge with the
// key of the user) and writing lines for the user (console, container log).
package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ips-hosting/game-images/cartridge"
)

// Log receives the lines of a step for the user of a game server: the console of the panel, the container log. A
// line is one line of text; Warn marks a problem that does not stop the step.
type Log interface {
	Info(line string)
	Warn(line string)
}

// StageRunner runs one install stage of a plan (SPEC §3.2): a steamcmd stage (the driver writes its runscript with
// cartridge.SteamcmdStage.Runscript and the Steam login it holds), a script stage or a download stage
// (fetch.Download). It returns when the stage ended; a stage that did not succeed is an error.
type StageRunner interface {
	RunStage(ctx context.Context, stage cartridge.PlanStage) error
}

// Driver is a StageRunner that also applies post-install hooks inside the game container (with the runner, SPEC §5.5).
type Driver interface {
	StageRunner
	ApplyHooks(ctx context.Context, ops []cartridge.PlanHookOp) error
}

// InstallOptions control Install.
type InstallOptions struct {
	// KeepInstalled makes a failed stage a warning instead of an error: the server is installed and only updated, and
	// it starts with the installed version (standalone: an update at every start must not keep the server offline
	// while Steam is down). The post-install hooks are not applied then.
	KeepInstalled bool
}

// Install runs the stages of an install plan in order and then its post-install hooks (SPEC §3.2). A stage that
// fails ends the install with an error that names it, unless opts.KeepInstalled; the error of ctx always ends it.
// It reports whether every stage and the hooks ran.
func Install(ctx context.Context, plan *cartridge.InstallPlan, driver Driver, log Log, opts InstallOptions) (bool, error) {
	for i, stage := range plan.Stages {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		log.Info(fmt.Sprintf("Running install stage %d/%d (%s)", i+1, len(plan.Stages), stage.Kind))
		if err := driver.RunStage(ctx, stage); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return false, ctxErr
			}
			err = fmt.Errorf("install stage %d (%s): %w", i+1, stage.Kind, err)
			if opts.KeepInstalled {
				log.Warn("the update failed, the installed version starts: " + Line(err.Error(), 400))
				return false, nil
			}
			return false, err
		}
	}
	if len(plan.PostInstall) > 0 {
		if err := driver.ApplyHooks(ctx, plan.PostInstall); err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return false, ctxErr
			}
			return false, fmt.Errorf("post-install hooks: %w", err)
		}
	}
	return true, nil
}

// LogSkipped reports the mod entries that the start plan skipped (cartridge.PlanMods.Skipped).
func LogSkipped(plans []cartridge.PlanMods, log Log) {
	for _, plan := range plans {
		for _, skipped := range plan.Skipped {
			log.Warn("the mod entry is skipped: " + Line(skipped, 400))
		}
	}
}

// Line makes a text a part of one line for the user: no control characters, valid UTF-8, trimmed, at most limit
// bytes. Texts of the API, of CurseForge and of file names go through it.
func Line(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	text = strings.TrimSpace(text)
	for len(text) > limit {
		_, size := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-size]
	}
	return text
}
