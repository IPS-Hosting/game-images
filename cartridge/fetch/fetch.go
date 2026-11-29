// Package fetch runs the download stages of game definitions (cartridge v1, SPEC §3.2): the file is streamed into the
// data directory, its checksum is verified and it is extracted into the destination. All file operations go through
// os.Root, so that symlinks in the data directory or in the archive can never lead outside of it.
//
// ipsd runs it on the host, the cartridge runner runs it inside standalone containers.
package fetch

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- CurseForge checksums
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ulikunitz/xz"
)

const (
	// Timeout bounds one download stage, including extraction.
	Timeout = 30 * time.Minute
	// maxArchiveEntries limits the entries of an extracted archive.
	maxArchiveEntries = 1_000_000
	// downloadDir is the directory below the data directory that holds partial downloads. Downloads count towards the
	// disk quota of the game server.
	downloadDir = ".ips-hosting/downloads"
)

var (
	// ErrTooLarge is returned when the download or the extracted files exceed the limit.
	ErrTooLarge = errors.New("the download exceeds the free disk space of the game server")
	// ErrUnsafeEntry is returned for archive entries that escape the destination.
	ErrUnsafeEntry = errors.New("archive entry escapes the destination")
)

// CheckRedirect follows up to 10 redirects (release assets are served from CDNs), but only to https URLs. Clients
// passed to Download should use it.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" {
		return errors.New("redirect to a non-https URL")
	}
	return nil
}

// DefaultClient downloads through PublicTransport with CheckRedirect.
var DefaultClient = &http.Client{Timeout: Timeout, CheckRedirect: CheckRedirect, Transport: PublicTransport()}

// Download runs a download stage inside root. The download and the extracted files together may use at most limit
// bytes.
func Download(ctx context.Context, client *http.Client, root *os.Root, stage cartridge.DownloadStage, limit int64) error {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	if limit <= 0 {
		return ErrTooLarge
	}
	if !strings.HasPrefix(stage.Checksum, "sha256:") {
		return fmt.Errorf("download stages need a sha256 checksum, got %q", stage.Checksum)
	}

	partial, err := fetchToRoot(ctx, client, root, stage, limit)
	if err != nil {
		return err
	}
	defer root.Remove(partial)

	dest := path.Clean(stage.Dest)
	if stage.Format == "none" || stage.Format == "" {
		return moveDownload(root, partial, dest, stage.URL)
	}
	// The archive stays on disk until the extraction is done: the extracted files may only use what is left.
	info, err := root.Stat(partial)
	if err != nil {
		return err
	}
	remaining := limit - info.Size()
	if remaining <= 0 {
		return ErrTooLarge
	}
	if err := root.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return extract(ctx, root, partial, stage.Format, dest, stage.StripComponents, remaining)
}

// fetchToRoot downloads the URL into a new file below downloadDir and verifies the checksum.
func fetchToRoot(ctx context.Context, client *http.Client, root *os.Root, stage cartridge.DownloadStage, limit int64) (string, error) {
	if !strings.HasPrefix(stage.URL, "https://") {
		return "", errors.New("only https downloads are allowed")
	}
	if err := root.MkdirAll(downloadDir, 0o755); err != nil {
		return "", err
	}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	partial := path.Join(downloadDir, hex.EncodeToString(suffix)+".part")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stage.URL, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with status %d", res.StatusCode)
	}
	if res.ContentLength > limit {
		return "", ErrTooLarge
	}

	f, err := root.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	algorithm, expected, _ := strings.Cut(stage.Checksum, ":")
	var hash hash.Hash
	switch algorithm {
	case "sha256":
		hash = sha256.New()
	case "sha1":
		// Only for mod files: CurseForge publishes SHA-1, not SHA-256.
		hash = sha1.New()
	default:
		hash = sha256.New()
	}
	written, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(res.Body, limit+1))
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil && written > limit {
		err = ErrTooLarge
	}
	if err == nil && stage.Checksum == "" {
		// Engines refuse unverified downloads, also for plans that were not built by cartridge.Parse.
		err = errors.New("the download has no checksum")
	}
	if err == nil {
		if algorithm != "sha256" && algorithm != "sha1" {
			err = fmt.Errorf("unsupported checksum %q", stage.Checksum)
		} else if actual := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(actual, expected) {
			err = fmt.Errorf("checksum mismatch: expected %s:%s, got %s:%s", algorithm, expected, algorithm, actual)
		}
	}
	if err != nil {
		_ = root.Remove(partial)
		return "", err
	}
	return partial, nil
}

// moveDownload moves a downloaded file without extraction to dest. When dest is a directory, the file name is taken
// from the URL.
func moveDownload(root *os.Root, partial string, dest string, rawURL string) error {
	target := dest
	if info, err := root.Stat(dest); dest == "." || (err == nil && info.IsDir()) {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return err
		}
		name := path.Base(parsed.Path)
		if name == "/" || name == "." || name == "" {
			return errors.New("cannot derive a file name from the download URL, set dest to a file path")
		}
		target = path.Join(dest, name)
	}
	if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
		return err
	}
	if err := root.Chmod(partial, 0o644); err != nil {
		return err
	}
	if info, err := root.Lstat(target); err == nil && info.IsDir() {
		return fmt.Errorf("%s is a directory", target)
	}
	return root.Rename(partial, target)
}

// archiveEntry is one file of an archive.
type archiveEntry struct {
	name     string
	mode     fs.FileMode
	linkname string
	// hardlink is the archive path of the file that a hard link entry (tar) refers to.
	hardlink string
	open     func() (io.ReadCloser, error)
}

// extract extracts an archive inside the root. Entry names that escape the destination are rejected, symlinks must be
// relative and stay inside the destination, and only permission bits are restored.
func extract(ctx context.Context, root *os.Root, archive string, format string, dest string, strip int, limit int64) error {
	f, err := root.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()

	var total int64
	entries := 0
	handle := func(entry archiveEntry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries++
		if entries > maxArchiveEntries {
			return fmt.Errorf("the archive has more than %d entries", maxArchiveEntries)
		}
		if total += entryOverhead; total > limit {
			return ErrTooLarge
		}
		name, ok, err := entryPath(entry.name, strip)
		if err != nil || !ok {
			return err
		}
		target := path.Join(dest, name)

		switch {
		case entry.hardlink != "":
			// The target is an earlier entry of the same archive, so it is confined like every entry name.
			linked, ok, err := entryPath(entry.hardlink, strip)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%w: %s links to the stripped entry %s", ErrUnsafeEntry, entry.name, entry.hardlink)
			}
			if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
				return err
			}
			_ = root.Remove(target)
			return root.Link(path.Join(dest, linked), target)
		case entry.mode.IsDir():
			return root.MkdirAll(target, 0o755)
		case entry.mode&fs.ModeSymlink != 0:
			if path.IsAbs(entry.linkname) {
				return fmt.Errorf("%w: %s links to an absolute path", ErrUnsafeEntry, entry.name)
			}
			resolved := path.Join(path.Dir(name), entry.linkname)
			if resolved == ".." || strings.HasPrefix(resolved, "../") {
				return fmt.Errorf("%w: %s links outside of the destination", ErrUnsafeEntry, entry.name)
			}
			if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
				return err
			}
			_ = root.Remove(target)
			return root.Symlink(entry.linkname, target)
		case entry.mode.IsRegular():
			if err := root.MkdirAll(path.Dir(target), 0o755); err != nil {
				return err
			}
			if info, err := root.Lstat(target); err == nil {
				if info.IsDir() {
					return fmt.Errorf("%s is a directory", target)
				}
				// Replace files and symlinks: O_EXCL below never writes through a symlink.
				if err := root.Remove(target); err != nil {
					return err
				}
			}
			src, err := entry.open()
			if err != nil {
				return err
			}
			defer src.Close()
			out, err := root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, entry.mode.Perm()|0o200)
			if err != nil {
				return err
			}
			written, err := io.Copy(out, io.LimitReader(src, limit-total+1))
			closeErr := out.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			total += written
			if total > limit {
				return ErrTooLarge
			}
		}
		// Other entry types (devices, FIFOs) are skipped.
		return nil
	}

	switch format {
	case "zip":
		info, err := f.Stat()
		if err != nil {
			return err
		}
		count, err := zipEntryCount(f, info.Size())
		if err != nil {
			return err
		}
		if count > maxArchiveEntries {
			return fmt.Errorf("the archive has more than %d entries", maxArchiveEntries)
		}
		reader, err := zip.NewReader(f, info.Size())
		if err != nil {
			return err
		}
		for _, file := range reader.File {
			entry := archiveEntry{name: file.Name, mode: file.Mode(), open: file.Open}
			if entry.mode&fs.ModeSymlink != 0 {
				link, err := readZipLink(file)
				if err != nil {
					return err
				}
				entry.linkname = link
			}
			if err := handle(entry); err != nil {
				return err
			}
		}
		return nil
	case "tar", "tar.gz", "tar.xz":
		var r io.Reader = f
		switch format {
		case "tar.gz":
			gz, err := gzip.NewReader(f)
			if err != nil {
				return err
			}
			defer gz.Close()
			r = gz
		case "tar.xz":
			info, err := f.Stat()
			if err != nil {
				return err
			}
			if err := checkXZ(f, info.Size()); err != nil {
				return err
			}
			xzReader, err := xz.NewReader(f)
			if err != nil {
				return err
			}
			r = xzReader
		}
		tr := tar.NewReader(r)
		for {
			header, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			entry := archiveEntry{
				name:     header.Name,
				mode:     header.FileInfo().Mode(),
				linkname: header.Linkname,
				open:     func() (io.ReadCloser, error) { return io.NopCloser(tr), nil },
			}
			if header.Typeflag == tar.TypeLink {
				// FileInfo reports hard links as regular files: their content is the target.
				entry.hardlink, entry.linkname = header.Linkname, ""
			}
			if err := handle(entry); err != nil {
				return err
			}
		}
	}
	return fmt.Errorf("unsupported archive format %q", format)
}

// entryPath returns the cleaned path of an archive entry after stripping leading components. ok is false for entries
// that are stripped completely.
func entryPath(name string, strip int) (string, bool, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || strings.Contains("/"+name+"/", "/../") {
		return "", false, fmt.Errorf("%w: %s", ErrUnsafeEntry, name)
	}
	parts := strings.Split(strings.Trim(path.Clean(name), "/"), "/")
	if len(parts) <= strip {
		return "", false, nil
	}
	cleaned := path.Join(parts[strip:]...)
	if cleaned == "." || cleaned == "" {
		return "", false, nil
	}
	return cleaned, true, nil
}

// readZipLink reads the target of a symlink entry of a zip archive (stored as the file content).
func readZipLink(file *zip.File) (string, error) {
	r, err := file.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	link, err := io.ReadAll(io.LimitReader(r, 4096))
	return string(link), err
}

// File downloads one file to dest (relative to root): https only, verified against checksum
// ("sha256:<hex>" or "sha1:<hex>"), at most limit bytes. The file replaces dest atomically.
func File(ctx context.Context, client *http.Client, root *os.Root, url string, checksum string, dest string, limit int64) error {
	partial, err := fetchToRoot(ctx, client, root, cartridge.DownloadStage{URL: url, Checksum: checksum}, limit)
	if err != nil {
		return err
	}
	if err := root.MkdirAll(path.Dir(dest), 0o755); err != nil {
		_ = root.Remove(partial)
		return err
	}
	if err := root.Rename(partial, dest); err != nil {
		_ = root.Remove(partial)
		return err
	}
	return root.Chmod(dest, 0o644)
}
