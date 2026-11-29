package fetch

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ulikunitz/xz"
)

func TestEntryPath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		strip int
		want  string
		ok    bool
		err   bool
	}{
		{name: "server/bin/run", strip: 1, want: "bin/run", ok: true},
		{name: "server/", strip: 1},
		{name: "a/b", strip: 0, want: "a/b", ok: true},
		{name: "../evil", err: true},
		{name: "a/../../evil", err: true},
		{name: "/etc/passwd", err: true},
		{name: `..\evil`, err: true},
	} {
		got, ok, err := entryPath(tc.name, tc.strip)
		if (err != nil) != tc.err || ok != tc.ok || got != tc.want {
			t.Fatalf("%q: got %q %v %v", tc.name, got, ok, err)
		}
	}
}

type archiveFile struct {
	name string
	body string
	link string
	// hardlink makes the entry a tar hard link to this archive path.
	hardlink string
	mode     int64
}

func tarArchive(t *testing.T, files []archiveFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, f := range files {
		header := &tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if header.Mode == 0 {
			header.Mode = 0o644
		}
		if f.link != "" {
			header.Typeflag = tar.TypeSymlink
			header.Linkname = f.link
			header.Size = 0
		}
		if f.hardlink != "" {
			header.Typeflag = tar.TypeLink
			header.Linkname = f.hardlink
			header.Size = 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if f.link == "" && f.hardlink == "" {
			if _, err := tw.Write([]byte(f.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func extractArchive(t *testing.T, format string, archive []byte, strip int, limit int64) (string, error) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("archive", archive, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll("dest", 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, extract(context.Background(), root, "archive", format, "dest", strip, limit)
}

func TestExtractArchives(t *testing.T) {
	files := []archiveFile{
		{name: "pkg/bin/server", body: "#!/bin/sh\n", mode: 0o4755},
		{name: "pkg/lib/libgame.so.1", body: "lib"},
		{name: "pkg/lib/libgame.so", link: "libgame.so.1"},
	}
	plain := tarArchive(t, files)
	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	gw.Write(plain)
	gw.Close()
	var xzBuf bytes.Buffer
	xw, err := xz.NewWriter(&xzBuf)
	if err != nil {
		t.Fatal(err)
	}
	xw.Write(plain)
	xw.Close()
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for _, f := range files {
		header := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		header.SetMode(0o755)
		content := f.body
		if f.link != "" {
			header.SetMode(os.ModeSymlink | 0o777)
			content = f.link
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	zw.Close()

	for format, archive := range map[string][]byte{"tar": plain, "tar.gz": gz.Bytes(), "tar.xz": xzBuf.Bytes(), "zip": zipBuf.Bytes()} {
		dir, err := extractArchive(t, format, archive, 1, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		info, err := os.Stat(filepath.Join(dir, "dest/bin/server"))
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if info.Mode()&os.ModeSetuid != 0 {
			t.Fatalf("%s: setuid bit restored", format)
		}
		if content, err := os.ReadFile(filepath.Join(dir, "dest/lib/libgame.so")); err != nil || string(content) != "lib" {
			t.Fatalf("%s: symlink not extracted: %q %v", format, content, err)
		}
	}
}

func TestExtractTarHardLinks(t *testing.T) {
	// GNU tar stores a second name of the same file as a hard link without content.
	archive := tarArchive(t, []archiveFile{
		{name: "pkg/bin/server", body: "binary", mode: 0o755},
		{name: "pkg/bin/server-copy", hardlink: "pkg/bin/server"},
	})
	dir, err := extractArchive(t, "tar", archive, 1, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(dir, "dest/bin/server-copy")); err != nil || string(content) != "binary" {
		t.Fatalf("hard link extracted as %q, %v", content, err)
	}

	for name, files := range map[string][]archiveFile{
		"escaping hard link": {{name: "pkg/a", hardlink: "../outside"}},
		"stripped target":    {{name: "top", body: "x"}, {name: "pkg/a", hardlink: "top"}},
	} {
		if _, err := extractArchive(t, "tar", tarArchive(t, files), 1, 1<<20); !errors.Is(err, ErrUnsafeEntry) {
			t.Fatalf("%s: expected ErrUnsafeEntry, got %v", name, err)
		}
	}
}

func TestExtractRejectsUnsafeArchives(t *testing.T) {
	for name, files := range map[string][]archiveFile{
		"traversal":          {{name: "../evil", body: "x"}},
		"absolute link":      {{name: "link", link: "/etc/passwd"}},
		"escaping link":      {{name: "a/link", link: "../../outside"}},
		"write through link": {{name: "out", link: "../.."}, {name: "out/x", body: "x"}},
	} {
		dir, err := extractArchive(t, "tar", tarArchive(t, files), 0, 1<<20)
		if err == nil {
			t.Fatalf("%s: unsafe archive accepted", name)
		}
		if _, statErr := os.Stat(filepath.Join(filepath.Dir(dir), "evil")); statErr == nil {
			t.Fatalf("%s: wrote outside of the root", name)
		}
	}

	// The size limit covers the extracted content, not only the download.
	if _, err := extractArchive(t, "tar", tarArchive(t, []archiveFile{{name: "big", body: strings.Repeat("x", 100)}}), 0, 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}

func TestFetchVerifiesChecksumAndSize(t *testing.T) {
	const body = "release content"
	sum := sha256.Sum256([]byte(body))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://example.com/x", http.StatusFound)
			return
		}
		io.WriteString(w, body)
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = CheckRedirect

	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	partial, err := fetchToRoot(context.Background(), client, root, cartridge.DownloadStage{URL: server.URL + "/file", Checksum: "sha256:" + hex.EncodeToString(sum[:])}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if err := moveDownload(root, partial, ".", server.URL+"/file.bin"); err != nil {
		t.Fatal(err)
	}
	if content, err := root.ReadFile("file.bin"); err != nil || string(content) != body {
		t.Fatalf("unexpected download %q %v", content, err)
	}

	for name, stage := range map[string]cartridge.DownloadStage{
		"checksum": {URL: server.URL + "/file", Checksum: "sha256:" + strings.Repeat("0", 64)},
		"http":     {URL: strings.Replace(server.URL, "https", "http", 1) + "/file", Checksum: "sha256:" + hex.EncodeToString(sum[:])},
		"redirect": {URL: server.URL + "/redirect", Checksum: "sha256:" + hex.EncodeToString(sum[:])},
	} {
		if _, err := fetchToRoot(context.Background(), client, root, stage, 1<<20); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	// Unverified downloads are refused, also when the plan was not built by cartridge.Parse.
	if _, err := fetchToRoot(context.Background(), client, root, cartridge.DownloadStage{URL: server.URL + "/file"}, 1<<20); err == nil || !strings.Contains(err.Error(), "no checksum") {
		t.Fatalf("download without checksum: %v", err)
	}
	if _, err := fetchToRoot(context.Background(), client, root, cartridge.DownloadStage{URL: server.URL + "/file"}, 4); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	// Failed downloads leave no partial files behind.
	entries, _ := root.FS().(interface {
		ReadDir(string) ([]os.DirEntry, error)
	}).ReadDir(downloadDir)
	if len(entries) != 0 {
		t.Fatalf("partial downloads left behind: %v", entries)
	}
}

func TestExtractRejectsHugeXZDictionaries(t *testing.T) {
	plain := tarArchive(t, []archiveFile{{name: "a", body: "x"}})
	compress := func(dict int) []byte {
		var buf bytes.Buffer
		w, err := xz.WriterConfig{DictCap: dict}.NewWriter(&buf)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(plain)
		w.Close()
		return buf.Bytes()
	}
	small := compress(1 << 20)
	if _, err := extractArchive(t, "tar.xz", small, 0, 1<<20); err != nil {
		t.Fatalf("small dictionary: %v", err)
	}
	// Concatenated streams with padding are valid xz; every stream is checked.
	multi := append(append(append([]byte{}, small...), 0, 0, 0, 0), compress(128<<20)...)
	if err := checkXZ(bytes.NewReader(multi), int64(len(multi))); err == nil || !strings.Contains(err.Error(), "dictionary") {
		t.Fatalf("expected a dictionary error for the second stream, got %v", err)
	}
	if _, err := extractArchive(t, "tar.xz", compress(128<<20), 0, 1<<20); err == nil || !strings.Contains(err.Error(), "dictionary") {
		t.Fatalf("expected a dictionary error, got %v", err)
	}
	if err := checkXZ(bytes.NewReader(plain), int64(len(plain))); err == nil {
		t.Fatal("a tar must not pass as xz")
	}
}

func TestExtractChargesEntries(t *testing.T) {
	// Empty files cost inodes: 100 of them do not fit into 100 KiB.
	var files []archiveFile
	for i := range 100 {
		files = append(files, archiveFile{name: fmt.Sprintf("f%d", i)})
	}
	if _, err := extractArchive(t, "tar", tarArchive(t, files), 0, 100<<10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	if _, err := extractArchive(t, "tar", tarArchive(t, files), 0, 1<<20); err != nil {
		t.Fatal(err)
	}
}

func TestZipEntryCount(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := range 3 {
		w, _ := zw.Create(fmt.Sprintf("f%d", i))
		w.Write([]byte("x"))
	}
	zw.SetComment("comment with PK")
	zw.Close()
	if count, err := zipEntryCount(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil || count != 3 {
		t.Fatalf("got %d, %v", count, err)
	}
	// A forged count is rejected before archive/zip reads the directory.
	forged := bytes.Clone(buf.Bytes())
	at := bytes.LastIndex(forged, []byte("PK\x05\x06"))
	forged[at+10], forged[at+11] = 0xFE, 0xFF
	if count, _ := zipEntryCount(bytes.NewReader(forged), int64(len(forged))); count != 0xFFFE {
		t.Fatalf("got %d", count)
	}
	if _, err := zipEntryCount(bytes.NewReader([]byte("not a zip")), 9); err == nil {
		t.Fatal("expected an error")
	}
}

func TestPublicOnly(t *testing.T) {
	for address, public := range map[string]bool{
		"1.1.1.1:443": true, "[2606:4700::1111]:443": true,
		"127.0.0.1:80": false, "10.0.0.1:80": false, "172.16.0.1:80": false, "192.168.1.1:80": false,
		"169.254.169.254:80": false, "100.64.0.1:80": false, "0.0.0.0:80": false, "[::1]:80": false,
		"[fe80::1]:80": false, "[fd00::1]:80": false, "[::ffff:127.0.0.1]:80": false, "224.0.0.1:80": false,
	} {
		if err := PublicOnly("tcp", address, nil); (err == nil) != public {
			t.Errorf("%s: got %v, want public=%v", address, err, public)
		}
	}
	// The default client refuses a server on loopback.
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	if _, err := DefaultClient.Get(server.URL); err == nil || !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("expected a refusal, got %v", err)
	}
}

func TestArchiveChecksResistForgedTrailers(t *testing.T) {
	// A footer that claims a huge index is refused without allocating it.
	forged := make([]byte, 64)
	copy(forged[52:], []byte{0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0x0F, 0, 1, 'Y', 'Z'})
	if err := checkXZ(bytes.NewReader(forged), int64(len(forged))); err == nil {
		t.Fatal("forged xz footer accepted")
	}

	// A fake end record inside the comment does not hide the real count.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := range 3 {
		w, _ := zw.Create(fmt.Sprintf("f%d", i))
		w.Write([]byte("x"))
	}
	fake := append([]byte("PK\x05\x06"), make([]byte, 18)...)
	fake[10] = 1                    // one entry
	fake[20], fake[21] = 0xFF, 0x7F // comment length beyond the end
	zw.SetComment(string(fake))
	zw.Close()
	if count, err := zipEntryCount(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil || count != 3 {
		t.Fatalf("got %d, %v", count, err)
	}
}
