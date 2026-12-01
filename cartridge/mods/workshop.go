package mods

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// legacyWorkshop is where production kept the Steam Workshop items before Cartridge (the steamcmd directory of the
// legacy images), relative to the data directory. Links into it are managed links; its content is left alone.
const legacyWorkshop = "Steam/steamapps/workshop/content"

// MissingWorkshopItems returns the listed items of a plan that steamcmd has not downloaded (yet).
func MissingWorkshopItems(root *os.Root, plan cartridge.PlanMods) []int {
	var missing []int
	for _, ref := range plan.Mods {
		if info, err := root.Stat(cartridge.WorkshopItemDir(plan.AppID, ref.ModID)); err != nil || !info.IsDir() {
			missing = append(missing, ref.ModID)
		}
	}
	return missing
}

// RetryWorkshopItems returns the missing items of a plan that are worth another run of the download stage: those with
// a partial download (steamcmd timed out on a big item and continues where it stopped). An item without one was
// refused (removed from the workshop, no access, failed login), and another login would not change that.
func RetryWorkshopItems(root *os.Root, plan cartridge.PlanMods) []int {
	var retry []int
	for _, id := range MissingWorkshopItems(root, plan) {
		partial := path.Join(cartridge.WorkshopStashDir, "steamapps", "workshop", "downloads", strconv.Itoa(plan.AppID), strconv.Itoa(id))
		if info, err := root.Stat(partial); err == nil && info.IsDir() {
			retry = append(retry, id)
		}
	}
	return retry
}

// realDir reports whether every component of a path inside the data directory is a real directory. The stash lies in
// the game-writable data directory: a symlink in its place would turn the cleanup against other data of the server.
func realDir(root *os.Root, name string) bool {
	current := ""
	for _, part := range strings.Split(name, "/") {
		current = path.Join(current, part)
		if info, err := root.Lstat(current); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// LinkWorkshop links the downloaded Steam Workshop items of a plan as <dir>/<itemId> and removes the managed links and
// the downloads of items that are no longer listed. Entries of dir that are not managed links (the user's own mods)
// are never touched; a listed item whose name is taken by such an entry is skipped with an error. Items that are not
// downloaded are reported in Result.Errors, and their link (to an older download) stays.
func LinkWorkshop(root *os.Root, plan cartridge.PlanMods, logf func(format string, args ...any)) (Result, error) {
	var result Result
	if logf == nil {
		logf = func(string, ...any) {}
	}
	dir := path.Clean(plan.Dir)
	if !fs.ValidPath(dir) || dir == "." || dir == ".cartridge" || strings.HasPrefix(dir, ".cartridge/") {
		return result, fmt.Errorf("invalid mods directory %q", dir)
	}
	if plan.AppID <= 0 {
		return result, errors.New("the steam workshop app id is missing")
	}
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return result, err
	}
	up := strings.Repeat("../", strings.Count(dir, "/")+1)
	managed := func(target string) bool {
		return strings.HasPrefix(target, up+cartridge.WorkshopStashDir+"/") || strings.HasPrefix(target, up+legacyWorkshop+"/")
	}

	listed := map[string]bool{}
	for _, ref := range plan.Mods {
		name := strconv.Itoa(ref.ModID)
		listed[name] = true
		item := cartridge.WorkshopItemDir(plan.AppID, ref.ModID)
		if info, err := root.Stat(item); err != nil || !info.IsDir() {
			result.Errors = append(result.Errors, fmt.Errorf("workshop item %s was not downloaded", name))
			continue
		}
		link, target := path.Join(dir, name), up+item
		info, err := root.Lstat(link)
		switch {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %w", name, err))
			continue
		case err == nil && info.Mode()&fs.ModeSymlink == 0:
			result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %s exists and is not managed, keeping it", name, link))
			continue
		case err == nil:
			current, err := root.Readlink(link)
			// A link that cannot be read (e.g. replaced by a file since Lstat) is not ours to remove.
			if err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %w", name, err))
				continue
			}
			if current == target {
				result.Installed = append(result.Installed, File{ModID: ref.ModID})
				continue
			}
			if !managed(current) {
				result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %s exists and is not managed, keeping it", name, link))
				continue
			}
			if err := root.Remove(link); err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %w", name, err))
				continue
			}
		}
		if err := root.Symlink(target, link); err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("workshop item %s: %w", name, err))
			continue
		}
		logf("mods: installed workshop item %s", name)
		result.Installed = append(result.Installed, File{ModID: ref.ModID})
	}

	// Remove managed links of items that are no longer listed.
	entries, err := readDir(root, dir)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		if entry.Type()&fs.ModeSymlink == 0 || listed[entry.Name()] {
			continue
		}
		link := path.Join(dir, entry.Name())
		if target, err := root.Readlink(link); err == nil && managed(target) {
			if err := root.Remove(link); err != nil {
				result.Errors = append(result.Errors, err)
				continue
			}
			result.Removed = append(result.Removed, entry.Name())
			logf("mods: removed workshop item %s", entry.Name())
		}
	}
	// Remove the downloads of items that are no longer listed, complete (content) and partial (downloads: steamcmd
	// keeps them to continue a big item later), so they do not fill the disk. steamcmd downloads an item again when it
	// is listed again, although its workshop manifest still knows it.
	content := path.Dir(cartridge.WorkshopItemDir(plan.AppID, 1))
	partial := path.Join(cartridge.WorkshopStashDir, "steamapps", "workshop", "downloads", strconv.Itoa(plan.AppID))
	for _, dir := range []string{content, partial} {
		if !realDir(root, dir) {
			continue
		}
		items, err := readDir(root, dir)
		if err != nil {
			result.Errors = append(result.Errors, err)
		}
		for _, item := range items {
			if !listed[item.Name()] {
				if err := root.RemoveAll(path.Join(dir, item.Name())); err != nil {
					result.Errors = append(result.Errors, err)
				}
			}
		}
	}
	return result, nil
}
