package lifecycle

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/mods"
)

// WorkshopOptions control DownloadWorkshop.
type WorkshopOptions struct {
	// AttemptTimeout limits one run of the download stage (0: no limit). steamcmd continues a partial download in the
	// next run.
	AttemptTimeout time.Duration
}

// DownloadWorkshop downloads the Steam Workshop items of a mods entry of the start plan (SPEC §7.4): it runs the
// download stage of the plan and runs it again for the missing items that are worth it (mods.RetryWorkshopItems:
// items with a partial download, steamcmd times out on big items and continues where it stopped), at most
// cartridge.WorkshopAttempts times in total. A run that leaves no partial download is not repeated: a removed item or
// a failed login would fail again, with another login of the Steam account. root is the data directory.
//
// A failed or timed out run and items that stay missing are warnings: the game server starts without them (an older
// download stays linked). The only error is the error of ctx: the caller must not start the game then (a stop while
// the items download). Linking the items is a step of the runner (mods.LinkWorkshop).
func DownloadWorkshop(ctx context.Context, root *os.Root, plan cartridge.PlanMods, runner StageRunner, log Log, opts WorkshopOptions) error {
	if plan.Stage == nil || plan.Stage.Steamcmd == nil {
		return ctx.Err()
	}
	stage := *plan.Stage
	steamcmd := *stage.Steamcmd
	stage.Steamcmd = &steamcmd
	for attempt := 1; attempt <= cartridge.WorkshopAttempts && len(steamcmd.WorkshopItems) > 0; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		log.Info(fmt.Sprintf("Downloading %d Steam Workshop item(s) (attempt %d/%d)", len(steamcmd.WorkshopItems), attempt, cartridge.WorkshopAttempts))
		attemptCtx, cancel := ctx, context.CancelFunc(func() {})
		if opts.AttemptTimeout > 0 {
			attemptCtx, cancel = context.WithTimeout(ctx, opts.AttemptTimeout)
		}
		err := runner.RunStage(attemptCtx, stage)
		timedOut := attemptCtx.Err() != nil
		cancel()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		switch {
		case timedOut:
			log.Warn(fmt.Sprintf("the Steam Workshop download was stopped after %s", opts.AttemptTimeout))
		case err != nil:
			log.Warn("the Steam Workshop download failed: " + Line(err.Error(), 400))
		}
		steamcmd.WorkshopItems = mods.RetryWorkshopItems(root, plan)
	}
	LogMissingWorkshopItems(root, plan, log)
	return ctx.Err()
}

// LogMissingWorkshopItems reports the listed items of a Steam Workshop mods entry that are not downloaded.
func LogMissingWorkshopItems(root *os.Root, plan cartridge.PlanMods, log Log) {
	missing := mods.MissingWorkshopItems(root, plan)
	if len(missing) == 0 {
		return
	}
	ids := make([]string, len(missing))
	for i, id := range missing {
		ids[i] = strconv.Itoa(id)
	}
	log.Warn(fmt.Sprintf("%d Steam Workshop item(s) could not be downloaded and are skipped: %s", len(missing), strings.Join(ids, ", ")))
}
