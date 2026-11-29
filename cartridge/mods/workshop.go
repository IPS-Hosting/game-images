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
	if !fs.ValidPath(dir) || dir == "." || strings.HasPrefix(dir, ".cartridge") {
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
			if err == nil && current == target {
				result.Installed = append(result.Installed, File{ModID: ref.ModID})
				continue
			}
			if err == nil && !managed(current) {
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
	// Remove the downloads of items that are no longer listed. steamcmd downloads an item again when it is listed
	// again, although its workshop manifest still knows it.
	content := path.Dir(cartridge.WorkshopItemDir(plan.AppID, 1))
	items, err := readDir(root, content)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		result.Errors = append(result.Errors, err)
	}
	for _, item := range items {
		if !listed[item.Name()] {
			if err := root.RemoveAll(path.Join(content, item.Name())); err != nil {
				result.Errors = append(result.Errors, err)
			}
		}
	}
	return result, nil
}
