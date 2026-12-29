package runner

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/configfile"
	"github.com/ips-hosting/game-images/cartridge/fetch"
)

// maxManagedFileSize limits the files that are read into memory (config files, replace hooks). Larger files are
// rejected instead of exhausting the memory of the container.
const maxManagedFileSize = 16 << 20

// maxCopyTreeEntries limits the entries copied by one copyIfMissing operation.
const maxCopyTreeEntries = 100_000

// Apply applies the hook operations and then the config file operations of the plan inside the data directory
// (SPEC §10.1: preStart hooks run first, so that they can create directories and default files that config manages).
// All paths are confined to the data directory by os.Root: absolute symlinks and symlinks that leave the data
// directory are rejected.
func Apply(root *os.Root, plan *Plan, log *slog.Logger) error {
	for i, hook := range plan.Hooks {
		if err := applyHook(root, hook, log); err != nil {
			return fmt.Errorf("hook %d: %w", i, err)
		}
	}
	for _, file := range plan.Config {
		if err := applyConfigFile(root, file); err != nil {
			if file.Optional {
				log.Warn("a config file could not be edited, starting without its settings; rename or delete it to have it written again",
					slog.String("path", file.Path), slog.Any("error", err))
				continue
			}
			return fmt.Errorf("config file %s: %w", file.Path, err)
		}
	}
	return nil
}

func applyConfigFile(root *os.Root, file cartridge.PlanConfigFile) error {
	existing, mode, err := readFileLimited(root, file.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if file.OnlyIfExists {
			return nil
		}
		existing = nil
		mode = 0o644
		if file.CreateFrom != "" {
			existing, _, err = readFileLimited(root, file.CreateFrom)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("createFrom %s: %w", file.CreateFrom, err)
			}
		}
	case err != nil:
		return err
	}

	content, err := configfile.Apply(file, existing)
	if err != nil {
		return err
	}
	if existing != nil && string(content) == string(existing) {
		return nil
	}
	return writeFileAtomic(root, file.Path, content, mode)
}

func applyHook(root *os.Root, hook cartridge.PlanHookOp, log *slog.Logger) error {
	switch {
	case hook.EnsureDir != nil:
		return root.MkdirAll(hook.EnsureDir.Path, 0o755)

	case hook.WriteFile != nil:
		if hook.WriteFile.IfMissing {
			// Like copyIfMissing: anything at the path (also a symlink) counts as existing.
			if _, err := root.Lstat(hook.WriteFile.Path); err == nil {
				return nil
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		mode, err := parseMode(hook.WriteFile.Mode)
		if err != nil {
			return err
		}
		return writeFileAtomic(root, hook.WriteFile.Path, []byte(hook.WriteFile.Content), mode)

	case hook.CopyIfMissing != nil:
		if _, err := root.Lstat(hook.CopyIfMissing.To); err == nil {
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if _, err := root.Lstat(hook.CopyIfMissing.From); errors.Is(err, fs.ErrNotExist) {
			log.Warn("copyIfMissing: source does not exist", slog.String("from", hook.CopyIfMissing.From))
			return nil
		}
		// Copied next to the target and renamed into place: a copy that fails halfway (disk quota, stop) must not
		// count as existing on the next start.
		tmp, err := tempName(hook.CopyIfMissing.To)
		if err != nil {
			return err
		}
		if err := copyTree(root, hook.CopyIfMissing.From, tmp); err != nil {
			_ = root.RemoveAll(tmp)
			return err
		}
		if err := root.Rename(tmp, hook.CopyIfMissing.To); err != nil {
			_ = root.RemoveAll(tmp)
			return err
		}
		return nil

	case hook.Symlink != nil:
		return ensureSymlink(root, hook.Symlink.Target, hook.Symlink.Link, log)

	case hook.Replace != nil:
		return replaceInFile(root, *hook.Replace, log)
	}
	return errors.New("no operation")
}

// parseMode parses an octal file mode. Only permission bits are allowed (no setuid, setgid or sticky bit).
func parseMode(value string) (os.FileMode, error) {
	if value == "" {
		return 0o644, nil
	}
	mode, err := strconv.ParseUint(value, 8, 32)
	if err != nil || mode > 0o777 {
		return 0, fmt.Errorf("invalid file mode %q", value)
	}
	return os.FileMode(mode), nil
}

// readFileLimited reads a regular file and returns its content and permission bits.
func readFileLimited(root *os.Root, name string) ([]byte, os.FileMode, error) {
	f, info, err := fetch.OpenRegular(root, name)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, maxManagedFileSize+1))
	if err != nil {
		return nil, 0, err
	}
	if len(content) > maxManagedFileSize {
		return nil, 0, fmt.Errorf("%s is larger than %d bytes", name, maxManagedFileSize)
	}
	return content, info.Mode().Perm(), nil
}

// writeFileAtomic writes the file through a temporary file in the same directory and a rename, so that the game
// never reads a half-written file and a crash never leaves a truncated one. When the target is a symlink, the link is
// replaced by the file.
func writeFileAtomic(root *os.Root, name string, content []byte, mode os.FileMode) error {
	dir := path.Dir(name)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := tempName(name)
	if err != nil {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		_ = root.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	if err := root.Chmod(tmp, mode); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	if err := root.Rename(tmp, name); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	return nil
}

// tempName returns a hidden temporary name next to name.
func tempName(name string) (string, error) {
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	return path.Join(path.Dir(name), "."+path.Base(name)+".cartridge-"+hex.EncodeToString(suffix)), nil
}

// ensureSymlink makes link point to target (both relative to the data directory). An existing symlink is replaced.
// Anything else at the link path belongs to the customer and is left alone.
func ensureSymlink(root *os.Root, target string, link string, log *slog.Logger) error {
	// The link value is relative to the directory of the link, so that it resolves inside the data directory
	// independent of where the data directory is mounted.
	value, err := relativeLink(target, link)
	if err != nil {
		return err
	}
	info, err := root.Lstat(link)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := root.MkdirAll(path.Dir(link), 0o755); err != nil {
			return err
		}
		return root.Symlink(value, link)
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink == 0:
		log.Warn("symlink: path exists and is not a symlink, leaving it unchanged", slog.String("link", link))
		return nil
	}
	current, err := root.Readlink(link)
	if err != nil {
		return err
	}
	if current == value {
		return nil
	}
	if err := root.Remove(link); err != nil {
		return err
	}
	return root.Symlink(value, link)
}

// relativeLink returns the symlink value that points from link to target, both relative to the data directory.
func relativeLink(target string, link string) (string, error) {
	if link == "." {
		return "", errors.New("the data directory itself cannot be a symlink")
	}
	from := path.Dir(link)
	if from == "." {
		return target, nil
	}
	// Walk up from the directory of the link to the data directory, then down to the target.
	up := ""
	for dir := from; dir != "."; dir = path.Dir(dir) {
		up += "../"
	}
	return path.Clean(up + target), nil
}

func replaceInFile(root *os.Root, replace cartridge.Replace, log *slog.Logger) error {
	pattern, err := regexp.Compile(replace.Pattern)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}
	content, mode, err := readFileLimited(root, replace.Path)
	if errors.Is(err, fs.ErrNotExist) {
		log.Warn("replace: file does not exist", slog.String("path", replace.Path))
		return nil
	}
	if err != nil {
		return err
	}
	replaced := pattern.ReplaceAllLiteral(content, []byte(replace.Replacement))
	if string(replaced) == string(content) {
		return nil
	}
	return writeFileAtomic(root, replace.Path, replaced, mode)
}

// copyTree copies a regular file or a directory tree. Symlinks and special files are skipped.
func copyTree(root *os.Root, from string, to string) error {
	if from == "." || to == "." || to == from || strings.HasPrefix(to, from+"/") {
		return fmt.Errorf("cannot copy %s into %s", from, to)
	}
	entries := 0
	return fs.WalkDir(root.FS(), from, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries++
		if entries > maxCopyTreeEntries {
			return fmt.Errorf("more than %d entries to copy", maxCopyTreeEntries)
		}
		dest := to
		if name != from {
			dest = path.Join(to, name[len(from)+1:])
		}
		switch {
		case entry.IsDir():
			return root.MkdirAll(dest, 0o755)
		case entry.Type().IsRegular():
			return copyFile(root, name, dest)
		}
		return nil
	})
}

func copyFile(root *os.Root, from string, to string) error {
	src, err := root.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if err := root.MkdirAll(path.Dir(to), 0o755); err != nil {
		return err
	}
	dst, err := root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
