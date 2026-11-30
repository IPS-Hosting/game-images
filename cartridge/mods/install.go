package mods

import (
	"context"
	"crypto/sha1" // #nosec G505 -- CurseForge publishes SHA-1 checksums only
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/ips-hosting/game-images/cartridge/fetch"
)

// StashDir holds the downloaded mod files, relative to the data directory:
// <StashDir>/<provider>/<modId>/<fileId>/<fileName>.
const StashDir = ".cartridge/mods"

// legacyStash is the stash of the former Hytale implementation of ipsd. Symlinks into it count
// as managed, so they are replaced or removed, and the stash is deleted once nothing uses it.
const legacyStash = ".ips-hosting/curseforge/mods"

// downloadHosts are the hosts mod files may be downloaded from.
var downloadHosts = map[string]bool{"edge.forgecdn.net": true, "mediafilez.forgecdn.net": true}

// Result summarizes an installation.
type Result struct {
	Installed []File // files in the mods directory after the run
	Removed   []string
	Errors    []error // per-file errors; the other mods are installed anyway
}

// Install makes the symlinks in dir (relative to root) match files: every file is downloaded
// into the stash (skipped when the stashed copy matches its SHA-1), linked as dir/<fileName>,
// and managed links of files that are no longer listed are removed together with their stash
// entries. Files in dir that are not managed links (the user's own mods) are never touched;
// a listed file whose name is taken by such a file is skipped with an error. limit caps the
// bytes of each download. Managed links of the mods in retain (mods that could not be resolved
// this time) are kept as they are. Per-file problems are collected in Result.Errors.
//
// A definition with several directories of one provider must use InstallDirs: they share the
// stash, and Install prunes the stash to the files of its own directory.
func Install(ctx context.Context, client *http.Client, root *os.Root, provider string, dir string, files []File, retain map[int]bool, limit int64, logf func(format string, args ...any)) (Result, error) {
	return InstallDirs(ctx, client, root, provider, []Dir{{Dir: dir, Files: files, Retain: retain}}, limit, logf)
}

// Dir is one mods directory of a provider and the files to link in it.
type Dir struct {
	Dir    string
	Files  []File
	Retain map[int]bool // mods whose managed links stay as they are (see Install)
	// Keep leaves the directory as it is (e.g. its mods could not be resolved): its managed links
	// and their stash files stay, Files is ignored.
	Keep bool
}

// InstallDirs installs the mods of all directories of one provider like Install does for one,
// and prunes the shared stash once at the end: it keeps every file that one of the directories
// uses. Result.Installed and Result.Removed list the files of all directories. A directory that
// is no longer listed is not touched; its links into the stash dangle once its files are pruned.
func InstallDirs(ctx context.Context, client *http.Client, root *os.Root, provider string, dirs []Dir, limit int64, logf func(format string, args ...any)) (Result, error) {
	var result Result
	if logf == nil {
		logf = func(string, ...any) {}
	}
	if provider == "" || strings.ContainsAny(provider, "/.") {
		return result, fmt.Errorf("invalid provider %q", provider)
	}
	dirs = append([]Dir(nil), dirs...) // the cleaned paths must not change the caller's slice
	seen := map[string]bool{}
	for i, d := range dirs {
		dir := path.Clean(d.Dir)
		if !fs.ValidPath(dir) || dir == "." || dir == ".cartridge" || strings.HasPrefix(dir, ".cartridge/") {
			return result, fmt.Errorf("invalid mods directory %q", d.Dir)
		}
		if seen[dir] {
			return result, fmt.Errorf("mods directory %q is listed twice", dir)
		}
		seen[dir] = true
		dirs[i].Dir = dir
	}
	stash := path.Join(StashDir, provider)
	keep := map[string]bool{} // stash file paths in use by any directory
	retainedLegacy := false
	for _, d := range dirs {
		dirResult, legacy, err := linkDir(ctx, client, root, stash, d, keep, limit, logf)
		result.Installed = append(result.Installed, dirResult.Installed...)
		result.Removed = append(result.Removed, dirResult.Removed...)
		result.Errors = append(result.Errors, dirResult.Errors...)
		if err != nil {
			// Nothing is pruned: the stash may hold files of directories that were not linked yet.
			return result, err
		}
		retainedLegacy = retainedLegacy || legacy
	}
	// Prune the stash: files of this provider that no listed mod uses, and the legacy stash
	// once no managed link points into it any more.
	if err := pruneStash(root, stash, keep); err != nil {
		result.Errors = append(result.Errors, err)
	}
	if len(result.Errors) == 0 && !retainedLegacy {
		if _, err := root.Lstat(legacyStash); err == nil {
			if err := root.RemoveAll(path.Dir(legacyStash)); err != nil {
				result.Errors = append(result.Errors, err)
			}
			_ = root.Remove(path.Dir(path.Dir(legacyStash))) // only when empty
		}
	}
	return result, nil
}

// linkDir links the files of one directory and removes its managed links that are no longer
// listed. It adds the stash files the directory uses to keep, and reports whether a retained
// link points into the legacy stash.
func linkDir(ctx context.Context, client *http.Client, root *os.Root, stash string, d Dir, keep map[string]bool, limit int64, logf func(string, ...any)) (Result, bool, error) {
	var result Result
	dir, files, retain := d.Dir, d.Files, d.Retain
	if d.Keep {
		files = nil
	}
	retainedLegacy := false
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return result, false, err
	}
	// Relative link targets from dir back to the data directory.
	up := strings.Repeat("../", strings.Count(dir, "/")+1)

	desired := map[string]string{} // link name → target
	// Mods whose managed links stay: the retained ones and those whose new file failed.
	kept := map[int]bool{}
	for modID, ok := range retain {
		kept[modID] = ok
	}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return result, retainedLegacy, err
		}
		name, err := fileName(file.FileName)
		if err == nil && desired[name] != "" {
			err = fmt.Errorf("two mods use the file name %s", name)
		}
		if err != nil {
			kept[file.ModID] = true
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", label(file), err))
			continue
		}
		stashed := path.Join(stash, strconv.Itoa(file.ModID), strconv.Itoa(file.FileID), name)
		if err := ensureStashed(ctx, client, root, file, stashed, limit, logf); err != nil {
			kept[file.ModID] = true
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", label(file), err))
			continue
		}
		keep[stashed] = true
		target := up + stashed
		link := path.Join(dir, name)
		switch current, managed, err := readLink(root, link, up); {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			result.Errors = append(result.Errors, fmt.Errorf("%s: %w", label(file), err))
			continue
		case err == nil && current == target:
		case err == nil && !managed:
			result.Errors = append(result.Errors, fmt.Errorf("%s: %s exists and is not managed, keeping it", label(file), link))
			continue
		default:
			if err == nil {
				if err := root.Remove(link); err != nil {
					result.Errors = append(result.Errors, fmt.Errorf("%s: %w", label(file), err))
					continue
				}
			}
			if err := root.Symlink(target, link); err != nil {
				result.Errors = append(result.Errors, fmt.Errorf("%s: %w", label(file), err))
				continue
			}
			logf("mods: installed %s", label(file))
		}
		desired[name] = target
		result.Installed = append(result.Installed, file)
	}

	// Remove managed links that are no longer listed.
	entries, err := readDir(root, dir)
	if err != nil {
		return result, retainedLegacy, err
	}
	for _, entry := range entries {
		if entry.Type()&fs.ModeSymlink == 0 || desired[entry.Name()] != "" {
			continue
		}
		link := path.Join(dir, entry.Name())
		if target, managed, err := readLink(root, link, up); err == nil && managed {
			if stashed, legacy, modID := stashEntry(target, up, stash); d.Keep || (kept[modID] && modID > 0) {
				keep[stashed] = true
				retainedLegacy = retainedLegacy || legacy
				continue
			}
			if err := root.Remove(link); err != nil {
				result.Errors = append(result.Errors, err)
				continue
			}
			result.Removed = append(result.Removed, entry.Name())
			logf("mods: removed %s", entry.Name())
		}
	}
	return result, retainedLegacy, nil
}

func label(file File) string {
	name := file.DisplayName
	if name == "" {
		name = file.FileName
	}
	if file.ModName != "" {
		name = file.ModName + " (" + name + ")"
	}
	return name
}

// fileName accepts a plain file name without path separators.
func fileName(name string) (string, error) {
	if name == "" || len(name) > 255 || strings.ContainsAny(name, "/\\\x00") || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("invalid file name %q", name)
	}
	return name, nil
}

func ensureStashed(ctx context.Context, client *http.Client, root *os.Root, file File, stashed string, limit int64, logf func(string, ...any)) error {
	if len(file.SHA1) != 40 {
		return errors.New("the file has no SHA-1 checksum")
	}
	if ok, _ := sha1Matches(ctx, root, stashed, file.SHA1, file.Size); ok {
		return nil
	}
	parsed, err := url.Parse(file.DownloadURL)
	if err != nil || parsed.Scheme != "https" || !downloadHosts[parsed.Hostname()] {
		return fmt.Errorf("download URL %q is not allowed", file.DownloadURL)
	}
	if file.Size > limit {
		return fetch.ErrTooLarge
	}
	logf("mods: downloading %s", label(file))
	return fetch.File(ctx, client, root, file.DownloadURL, "sha1:"+file.SHA1, stashed, limit)
}

// sha1Matches checks a stashed file. The stash lies in the game-writable data directory: the file may be a FIFO or
// a huge sparse file, so it must be a regular file of the published size, and hashing stops with ctx.
func sha1Matches(ctx context.Context, root *os.Root, name string, expected string, size int64) (bool, error) {
	f, info, err := fetch.OpenRegular(root, name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if size > 0 && info.Size() != size {
		return false, nil
	}
	hash := sha1.New() // #nosec G401 -- integrity check against the published checksum
	if _, err := io.Copy(hash, ctxReader{ctx, io.LimitReader(f, info.Size())}); err != nil {
		return false, err
	}
	return strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), expected), nil
}

// readLink returns the target of a symlink and whether it points into a managed stash.
func readLink(root *os.Root, link string, up string) (string, bool, error) {
	info, err := root.Lstat(link)
	if err != nil {
		return "", false, err
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return "", false, nil
	}
	target, err := root.Readlink(link)
	if err != nil {
		return "", false, err
	}
	managed := strings.HasPrefix(target, up+StashDir+"/") || strings.HasPrefix(target, up+legacyStash+"/")
	return target, managed, nil
}

// stashEntry returns the stash path of a managed link target (relative to the data
// directory), whether it is in the legacy stash, and the mod id of the entry (0 if unknown).
func stashEntry(target, up, stash string) (string, bool, int) {
	stashed := strings.TrimPrefix(target, up)
	rest, ok := strings.CutPrefix(stashed, stash+"/")
	legacy := false
	if !ok {
		if rest, ok = strings.CutPrefix(stashed, legacyStash+"/"); !ok {
			return stashed, false, 0
		}
		legacy = true
	}
	id, _, _ := strings.Cut(rest, "/")
	modID, err := strconv.Atoi(id)
	if err != nil {
		return stashed, legacy, 0
	}
	return stashed, legacy, modID
}

func readDir(root *os.Root, dir string) ([]fs.DirEntry, error) {
	f, err := root.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

// pruneStash removes stash files that are not in keep, and empty directories.
func pruneStash(root *os.Root, stash string, keep map[string]bool) error {
	if _, err := root.Lstat(stash); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var dirs []string
	err := fs.WalkDir(root.FS(), stash, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, name)
			return nil
		}
		if keep[name] {
			return nil
		}
		return root.Remove(name)
	})
	if err != nil {
		return err
	}
	// Deepest first; directories that still hold files stay (Remove fails on them).
	for i := len(dirs) - 1; i > 0; i-- {
		_ = root.Remove(dirs[i])
	}
	return nil
}

// ctxReader stops a long copy when ctx ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
