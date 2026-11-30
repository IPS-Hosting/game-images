package lifecycle

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/fetch"
	"github.com/ips-hosting/game-images/cartridge/mods"
)

// ResolvedFile is a mod file of one mods directory, as a ModResolver resolved it.
type ResolvedFile struct {
	Dir  string
	File mods.File
}

// UnresolvedMod is a mod (listed or a dependency) that a ModResolver could not resolve this time: removed at
// CurseForge, another game, no third-party download allowed, temporarily not reachable. Its installed files stay.
type UnresolvedMod struct {
	Dir   string
	ModID int    // 0 when the resolver has no valid id; Name is shown then
	Name  string // how the mod is shown to the user (its id when empty)
	// Message is why the mod could not be resolved.
	Message string
}

// Resolution is what a ModResolver resolved for the curseforge entries of a start plan.
type Resolution struct {
	Files      []ResolvedFile
	Unresolved []UnresolvedMod
}

// ModResolver resolves the listed mods of the curseforge entries of a start plan to files: the newest or the pinned
// file and the required dependencies (SPEC §7.4). ipsd asks the API, which uses the CurseForge key of the platform;
// `cartridge run` asks CurseForge with the key of the user (mods.CurseForge).
//
// An error means that nothing could be resolved (no key, CurseForge or the API not reachable): the installed mods
// stay as they are. Its text is shown to the user, so it must not contain secrets or internal details.
type ModResolver interface {
	ResolveMods(ctx context.Context, plans []cartridge.PlanMods) (*Resolution, error)
}

// Limits of lines for the user.
const (
	lineNameLimit    = 120
	lineProblemLimit = 400
)

// InstallCurseForge makes the mods directories of the curseforge entries of a start plan match what the resolver
// resolved (mods.InstallDirs: verified downloads into the stash all entries share, relative symlinks in the mods
// directories, links and stash files of unlisted mods removed, own files of the user untouched). root is the data
// directory, limit the free disk space all downloads together may use.
//
//   - The resolver fails: the installed mods stay exactly as they are.
//   - A mod the resolver reports as unresolved keeps its installed files, and so does a listed mod it has no file for.
//   - A file for a directory the definition does not declare is skipped.
//   - A file that cannot be installed (host not allowed, checksum mismatch, too large, invalid name) is skipped, and
//     the installed files of its mod stay.
//
// All of this is reported to log. The only error is the error of ctx: the caller must not start the game then.
func InstallCurseForge(ctx context.Context, client *http.Client, root *os.Root, plans []cartridge.PlanMods, resolver ModResolver, limit int64, log Log) error {
	plans = CurseForgeEntries(plans)
	if len(plans) == 0 {
		return ctx.Err()
	}
	listed := 0
	for _, plan := range plans {
		listed += len(plan.Mods)
	}

	// Without listed mods nothing has to be resolved: the links of the mods that were removed from the list are
	// removed also while the resolver cannot be reached.
	var resolution Resolution
	if listed > 0 {
		answer, err := resolver.ResolveMods(ctx, plans)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil || answer == nil {
			reason := "no answer"
			if err != nil {
				reason = err.Error()
			}
			log.Warn(fmt.Sprintf("the mods could not be resolved (%s), the installed mods stay as they are", Line(reason, lineProblemLimit)))
			return nil
		}
		resolution = *answer
	}

	dirs := make(map[string]bool, len(plans))
	for _, plan := range plans {
		dirs[path.Clean(plan.Dir)] = true
	}
	unknownDirs := 0
	for _, file := range resolution.Files {
		if !dirs[path.Clean(file.Dir)] {
			unknownDirs++
		}
	}
	if unknownDirs > 0 {
		// The mods directories come from the game definition, never from the resolver.
		log.Warn(fmt.Sprintf("%d mod file(s) for a directory the game definition does not declare are skipped", unknownDirs))
	}

	// budget is what the downloads of all entries together may use (the free disk space of the game server).
	budget := limit
	installDirs := make([]mods.Dir, 0, len(plans))
	total := 0
	for _, plan := range plans {
		dir := path.Clean(plan.Dir)
		var files []mods.File
		have := map[int]bool{}
		for _, resolved := range resolution.Files {
			if path.Clean(resolved.Dir) != dir {
				continue
			}
			if !validFileName(resolved.File.FileName) {
				log.Warn(fmt.Sprintf("the mod file %q is skipped: invalid file name", Line(resolved.File.FileName, lineNameLimit)))
				continue
			}
			have[resolved.File.ModID] = true
			files = append(files, resolved.File)
		}
		total += len(files)
		// The installed files of mods that could not be resolved this time stay: the mods the resolver reports
		// (listed mods and dependencies), and listed mods it has no file for.
		retain := map[int]bool{}
		for _, mod := range resolution.Unresolved {
			if path.Clean(mod.Dir) != dir {
				continue
			}
			name := mod.Name
			if name == "" {
				name = strconv.Itoa(mod.ModID)
			}
			log.Warn(fmt.Sprintf("the mod %s is skipped (an installed version stays): %s", Line(name, 32), Line(mod.Message, 300)))
			if mod.ModID > 0 {
				retain[mod.ModID] = true
			}
		}
		for _, ref := range plan.Mods {
			if !have[ref.ModID] && !retain[ref.ModID] {
				retain[ref.ModID] = true
				log.Warn(fmt.Sprintf("the mod %s could not be resolved and is skipped (an installed version stays)", ref))
			}
		}

		// The free disk space is shared by all downloads: a file that is not stashed yet reserves its size, a file
		// that does not fit any more is skipped and the installed files of its mod stay. mods.InstallDirs caps each
		// download at the free disk space before the installation, so a file larger than resolved cannot use more.
		var fitting []mods.File
		tooLarge := 0
		for _, file := range files {
			if !isStashed(root, file) {
				if file.Size > budget {
					retain[file.ModID] = true
					tooLarge++
					continue
				}
				budget -= file.Size
			}
			fitting = append(fitting, file)
		}
		if tooLarge > 0 {
			log.Warn(fmt.Sprintf("%d mod file(s) in %s are skipped: %s", tooLarge, dir, fetch.ErrTooLarge))
		}
		installDirs = append(installDirs, mods.Dir{Dir: dir, Files: fitting, Retain: retain})
	}

	// All entries in one installation: they share the stash, which is pruned once to the files of all of them. The
	// lines of mods.InstallDirs contain file names of the resolver: one line each, without control characters.
	result, err := mods.InstallDirs(ctx, client, root, cartridge.ModProviderCurseForge, installDirs, limit, func(format string, args ...any) {
		log.Info(Line(fmt.Sprintf(format, args...), lineProblemLimit))
	})
	for _, problem := range result.Errors {
		log.Warn(Line(problem.Error(), lineProblemLimit))
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		log.Warn("the mods were not installed: " + Line(err.Error(), lineProblemLimit))
		return nil
	}
	if total > 0 || len(result.Removed) > 0 {
		log.Info(fmt.Sprintf("mods: %d of %d file(s) installed", len(result.Installed), total))
	}
	return nil
}

// CurseForgeEntries returns the curseforge entries of a start plan.
func CurseForgeEntries(plans []cartridge.PlanMods) []cartridge.PlanMods {
	var out []cartridge.PlanMods
	for _, plan := range plans {
		if plan.Provider == cartridge.ModProviderCurseForge {
			out = append(out, plan)
		}
	}
	return out
}

// WorkshopEntries returns the steamworkshop entries of a start plan.
func WorkshopEntries(plans []cartridge.PlanMods) []cartridge.PlanMods {
	var out []cartridge.PlanMods
	for _, plan := range plans {
		if plan.Provider == cartridge.ModProviderSteamWorkshop {
			out = append(out, plan)
		}
	}
	return out
}

// validFileName reports whether a file name of a resolver can become a link in a mods directory and a part of a line
// for the user: valid UTF-8 without control characters (mods.Install checks the rest).
func validFileName(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// isStashed reports whether a file of the resolved size is already in the stash (mods.InstallDirs verifies its
// checksum and downloads it again on a mismatch). The stash layout is <StashDir>/<provider>/<modId>/<fileId>/<file>.
func isStashed(root *os.Root, file mods.File) bool {
	if file.FileName == "" || strings.ContainsAny(file.FileName, "/\\") || file.FileName == "." || file.FileName == ".." {
		return false
	}
	name := path.Join(mods.StashDir, cartridge.ModProviderCurseForge, strconv.Itoa(file.ModID), strconv.Itoa(file.FileID), file.FileName)
	info, err := root.Lstat(name)
	return err == nil && info.Mode().IsRegular() && info.Size() == file.Size
}
