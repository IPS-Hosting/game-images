package mods

import (
	"context"
	"crypto/sha1" // #nosec G505 -- test checksums
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
)

func sum(content string) string {
	h := sha1.Sum([]byte(content)) // #nosec G401 -- test checksums
	return hex.EncodeToString(h[:])
}

func TestSelectFilePrefersTheNewestRelease(t *testing.T) {
	files := []CurseForgeFile{
		{ID: 5, ReleaseType: releaseTypeBeta, IsAvailable: true},
		{ID: 3, ReleaseType: releaseTypeRelease, IsAvailable: true},
		{ID: 4, ReleaseType: releaseTypeRelease, IsAvailable: true},
		{ID: 9, ReleaseType: releaseTypeRelease, IsAvailable: false},
	}
	if got := SelectFile(files); got.ID != 4 {
		t.Fatalf("selected %d, want 4", got.ID)
	}
	if got := SelectFile(files[:1]); got.ID != 5 {
		t.Fatalf("beta fallback: %d", got.ID)
	}
	if SelectFile(nil) != nil {
		t.Fatal("empty list")
	}
}

// curseForgeAPI serves mods 1 (depends on 2), 2 (depends on 1: a cycle), 3 (another game) and
// 4 (no third-party downloads).
func curseForgeAPI(t *testing.T) *httptest.Server {
	file := func(id, mod, game int, deps ...int) map[string]any {
		var dependencies []map[string]int
		for _, dep := range deps {
			dependencies = append(dependencies, map[string]int{"modId": dep, "relationType": relationRequired})
		}
		dependencies = append(dependencies, map[string]int{"modId": 99, "relationType": 2}) // optional: ignored
		return map[string]any{
			"id": id, "modId": mod, "gameId": game, "isAvailable": true, "releaseType": releaseTypeRelease,
			"displayName": fmt.Sprintf("file %d", id), "fileName": fmt.Sprintf("mod%d-%d.jar", mod, id),
			"downloadUrl": fmt.Sprintf("https://edge.forgecdn.net/files/%d", id), "fileLength": 10,
			"hashes":       []map[string]any{{"value": "md5", "algo": 2}, {"value": strings.Repeat("a", 40), "algo": hashAlgorithmSHA1}},
			"dependencies": dependencies,
		}
	}
	mods := map[string]any{
		"/v1/mods/1": map[string]any{"id": 1, "gameId": 70216, "name": "One", "latestFiles": []any{file(11, 1, 70216, 2)}},
		"/v1/mods/2": map[string]any{"id": 2, "gameId": 70216, "name": "Two", "latestFiles": []any{file(21, 2, 70216, 1)}},
		"/v1/mods/3": map[string]any{"id": 3, "gameId": 432, "name": "Other", "latestFiles": []any{file(31, 3, 432)}},
		"/v1/mods/4": map[string]any{"id": 4, "gameId": 70216, "name": "Closed", "latestFiles": []any{func() map[string]any {
			f := file(41, 4, 70216)
			f["downloadUrl"] = nil
			return f
		}()}},
		"/v1/mods/2/files/20": file(20, 2, 70216),
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "key" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, ok := mods[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
}

func TestResolveAddsDependenciesAndHonoursPins(t *testing.T) {
	server := curseForgeAPI(t)
	defer server.Close()
	cf := &CurseForge{APIKey: "key", BaseURL: server.URL, Client: loopbackClient()}
	ctx := context.Background()

	files, failed, err := cf.Resolve(ctx, cartridge.PlanMods{GameID: 70216, Mods: []cartridge.ModRef{{ModID: 1}}})
	if err != nil || len(failed) != 0 {
		t.Fatal(err, failed)
	}
	if len(files) != 2 || files[0].FileID != 11 || files[1].FileID != 21 || !files[1].Dependency || files[0].SHA1 != strings.Repeat("a", 40) {
		t.Fatalf("files %+v", files)
	}

	// A pinned mod wins over the same mod as a dependency.
	files, _, err = cf.Resolve(ctx, cartridge.PlanMods{GameID: 70216, Mods: []cartridge.ModRef{{ModID: 1}, {ModID: 2, FileID: 20}}})
	if err != nil || len(files) != 2 || files[1].FileID != 20 || files[1].Dependency {
		t.Fatalf("pinned: %+v %v", files, err)
	}

	// Unusable mods are skipped and reported; the others are resolved anyway.
	files, failed, err = cf.Resolve(ctx, cartridge.PlanMods{GameID: 70216, Mods: []cartridge.ModRef{{ModID: 3}, {ModID: 4}, {ModID: 5}, {ModID: 2, FileID: 77}, {ModID: 1}}})
	if err != nil || len(files) != 1 || files[0].ModID != 1 {
		t.Fatalf("partial: %+v %v", files, err)
	}
	want := map[int]string{3: "another game", 4: "third-party", 5: "not found", 2: "not found"}
	if len(failed) != len(want) {
		t.Fatalf("failed %v", failed)
	}
	for _, problem := range failed {
		if !strings.Contains(problem.Error(), want[problem.ModID]) {
			t.Errorf("mod %d: %v, want %q", problem.ModID, problem, want[problem.ModID])
		}
	}
	if _, _, err := (&CurseForge{APIKey: "wrong", BaseURL: server.URL, Client: loopbackClient()}).Resolve(ctx, cartridge.PlanMods{Mods: []cartridge.ModRef{{ModID: 1}}}); err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Errorf("wrong key: %v", err)
	}
	if _, _, err := (&CurseForge{}).Resolve(ctx, cartridge.PlanMods{}); err == nil {
		t.Error("missing key")
	}
}

func TestInstallLinksRemovesAndKeepsOwnFiles(t *testing.T) {
	content := map[string]string{"/a": "mod a", "/b": "mod b", "/c": "mod c"}
	cdn := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content[r.URL.Path]))
	}))
	defer cdn.Close()
	host, _ := url.Parse(cdn.URL)
	downloadHosts[host.Hostname()] = true
	defer delete(downloadHosts, host.Hostname())

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file := func(mod int, name, path string) File {
		return File{ModID: mod, FileID: mod * 10, FileName: name, DownloadURL: cdn.URL + path, SHA1: sum(content[path]), Size: 5}
	}
	ctx := context.Background()
	client := cdn.Client()

	// The user's own mod and a link of the former Hytale implementation.
	must(t, os.MkdirAll(filepath.Join(dir, "mods"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "mods", "own.jar"), []byte("own"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "mods", "b.jar"), []byte("own b"), 0o644))
	must(t, os.MkdirAll(filepath.Join(dir, ".ips-hosting/curseforge/mods/7"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, ".ips-hosting/curseforge/mods/7/old.jar"), []byte("old"), 0o644))
	must(t, os.Symlink("../.ips-hosting/curseforge/mods/7/old.jar", filepath.Join(dir, "mods", "old.jar")))

	result, err := Install(ctx, client, root, "curseforge", "mods", []File{file(1, "a.jar", "/a"), file(2, "b.jar", "/b")}, nil, 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Installed) != 1 || len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Error(), "not managed") {
		t.Fatalf("result %+v", result)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "mods", "a.jar")); err != nil || string(data) != "mod a" {
		t.Fatalf("a.jar: %q %v", data, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "mods", "b.jar")); string(data) != "own b" {
		t.Fatalf("own b.jar replaced: %q", data)
	}
	if _, err := os.Lstat(filepath.Join(dir, "mods", "old.jar")); !os.IsNotExist(err) {
		t.Fatalf("legacy link kept: %v", err)
	}

	// Next start: a is replaced by c, the legacy stash is gone, the own file stays.
	must(t, os.Remove(filepath.Join(dir, "mods", "b.jar")))
	result, err = Install(ctx, client, root, "curseforge", "mods", []File{file(3, "c.jar", "/c"), file(2, "b.jar", "/b")}, nil, 1<<20, nil)
	if err != nil || len(result.Errors) != 0 {
		t.Fatalf("second run: %+v %v", result, err)
	}
	names := listDir(t, filepath.Join(dir, "mods"))
	if strings.Join(names, ",") != "b.jar,c.jar,own.jar" {
		t.Fatalf("mods dir %v", names)
	}
	if _, err := os.Stat(filepath.Join(dir, StashDir, "curseforge", "1")); err == nil {
		t.Fatal("stash of a removed mod kept")
	}
	if _, err := os.Stat(filepath.Join(dir, ".ips-hosting/curseforge")); !os.IsNotExist(err) {
		t.Fatalf("legacy stash kept: %v", err)
	}

	// A mod that could not be resolved (retained) keeps its link and stash file.
	result, err = Install(ctx, client, root, "curseforge", "mods", []File{file(3, "c.jar", "/c")}, map[int]bool{2: true}, 1<<20, nil)
	if err != nil || len(result.Removed) != 0 {
		t.Fatalf("retain: %+v %v", result, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "mods", "b.jar")); err != nil || string(data) != "mod b" {
		t.Fatalf("retained b.jar: %q %v", data, err)
	}

	// A failed update keeps the installed file of the mod.
	update := file(3, "c2.jar", "/c")
	update.FileID, update.SHA1 = 31, strings.Repeat("0", 40)
	result, _ = Install(ctx, client, root, "curseforge", "mods", []File{update}, map[int]bool{2: true}, 1<<20, nil)
	if len(result.Errors) != 1 || strings.Join(listDir(t, filepath.Join(dir, "mods")), ",") != "b.jar,c.jar,own.jar" {
		t.Fatalf("failed update: %+v %v", result, listDir(t, filepath.Join(dir, "mods")))
	}

	// A corrupt download and a foreign host are refused, path tricks too.
	bad := file(5, "d.jar", "/a")
	bad.SHA1 = strings.Repeat("0", 40)
	foreign := file(6, "e.jar", "/a")
	foreign.DownloadURL = "https://example.com/e.jar"
	escape := file(8, "../x.jar", "/a")
	result, _ = Install(ctx, client, root, "curseforge", "mods", []File{bad, foreign, escape}, nil, 1<<20, nil)
	if len(result.Errors) != 3 {
		t.Fatalf("errors %v", result.Errors)
	}
	if _, err := Install(ctx, client, root, "curseforge", "../outside", nil, nil, 1<<20, nil); err == nil {
		t.Fatal("escaping mods dir accepted")
	}
}

func listDir(t *testing.T, dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSHA1MatchesRefusesSpecialAndResizedFiles(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.WriteFile(filepath.Join(dir, "ok"), []byte("mod"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := sha1Matches(context.Background(), root, "ok", sum("mod"), 3); !ok || err != nil {
		t.Fatalf("got %v, %v", ok, err)
	}
	// A file of another size is never hashed (a sparse 1 TB file would take hours).
	if ok, _ := sha1Matches(context.Background(), root, "ok", sum("mod"), 4); ok {
		t.Fatal("size mismatch accepted")
	}
	// The game can put a FIFO into the stash: opening it must not block.
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan bool)
	go func() {
		ok, _ := sha1Matches(context.Background(), root, "fifo", sum(""), 0)
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("FIFO accepted")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sha1Matches blocked on a FIFO")
	}
}

func TestCurseForgeDoesNotFollowRedirects(t *testing.T) {
	leaked := make(chan string, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked <- r.Header.Get("x-api-key")
	}))
	defer target.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal", http.StatusFound)
	}))
	defer api.Close()
	// The test servers listen on loopback, which the default transport refuses; the redirect rule is what is tested.
	cf := &CurseForge{APIKey: "secret", BaseURL: api.URL, Client: defaultCurseForgeClient()}
	cf.Client.Transport = nil
	if _, err := cf.file(context.Background(), 1, 2); err == nil {
		t.Fatal("expected an error for the redirect")
	}
	select {
	case key := <-leaked:
		t.Fatalf("the API key reached the redirect target: %q", key)
	default:
	}
}

// loopbackClient reaches the httptest servers, which the default transport refuses as non-public.
func loopbackClient() *http.Client {
	client := defaultCurseForgeClient()
	client.Transport = nil
	return client
}

func TestLinkWorkshop(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	plan := cartridge.PlanMods{Provider: cartridge.ModProviderSteamWorkshop, Dir: "mods", AppID: 107410,
		Mods: []cartridge.ModRef{{ModID: 11}, {ModID: 22}, {ModID: 33}, {ModID: 44}}}
	item := func(id int) string { return filepath.Join(dir, cartridge.WorkshopItemDir(107410, id)) }
	for _, id := range []int{11, 22, 44, 99} {
		if err := os.MkdirAll(item(id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mods := filepath.Join(dir, "mods")
	legacy := filepath.Join(dir, "Steam/steamapps/workshop/content/107410")
	for _, id := range []string{"22", "77"} {
		if err := os.MkdirAll(filepath.Join(legacy, id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(mods, "@own"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 22 and 77 are links of the production layout, 44 is a folder of the user, "own" a link of the user.
	for link, target := range map[string]string{
		"22": "../Steam/steamapps/workshop/content/107410/22", "77": "../Steam/steamapps/workshop/content/107410/77", "own": "@own",
	} {
		if err := os.Symlink(target, filepath.Join(mods, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(mods, "44"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Partial downloads: of the listed item 33 (kept to continue) and of the unlisted item 98 (removed).
	downloads := filepath.Join(dir, ".cartridge/mods/steamworkshop/steamapps/workshop/downloads/107410")
	for _, id := range []string{"33", "98"} {
		if err := os.MkdirAll(filepath.Join(downloads, id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if missing := MissingWorkshopItems(root, plan); !reflect.DeepEqual(missing, []int{33}) {
		t.Fatalf("missing %v", missing)
	}
	result, err := LinkWorkshop(root, plan, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 33 is not downloaded, 44 is taken by a folder of the user.
	if len(result.Installed) != 2 || len(result.Errors) != 2 || !reflect.DeepEqual(result.Removed, []string{"77"}) {
		t.Fatalf("result %+v", result)
	}
	for _, id := range []string{"11", "22"} {
		if target, err := os.Readlink(filepath.Join(mods, id)); err != nil || target != "../.cartridge/mods/steamworkshop/steamapps/workshop/content/107410/"+id {
			t.Fatalf("link %s: %q %v", id, target, err)
		}
		if info, err := os.Stat(filepath.Join(mods, id)); err != nil || !info.IsDir() {
			t.Fatalf("link %s does not resolve: %v", id, err)
		}
	}
	if info, err := os.Lstat(filepath.Join(mods, "44")); err != nil || !info.IsDir() {
		t.Fatalf("the folder of the user was touched: %v", err)
	}
	if target, _ := os.Readlink(filepath.Join(mods, "own")); target != "@own" {
		t.Fatalf("the link of the user was touched: %q", target)
	}
	// The download of the unlisted item 99 is removed, the production downloads are left alone.
	if _, err := os.Stat(item(99)); err == nil {
		t.Fatal("download of an unlisted item kept")
	}
	if _, err := os.Stat(filepath.Join(legacy, "77")); err != nil {
		t.Fatalf("production download removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(downloads, "98")); err == nil {
		t.Fatal("partial download of an unlisted item kept")
	}
	if _, err := os.Stat(filepath.Join(downloads, "33")); err != nil {
		t.Fatalf("partial download of a listed item removed: %v", err)
	}

	// Applying again changes nothing; an empty list removes the managed links and downloads only.
	if again, err := LinkWorkshop(root, plan, nil); err != nil || len(again.Installed) != 2 || len(again.Removed) != 0 {
		t.Fatalf("again %+v %v", again, err)
	}
	plan.Mods = nil
	if _, err := LinkWorkshop(root, plan, nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(mods)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !reflect.DeepEqual(names, []string{"44", "@own", "own"}) {
		t.Fatalf("left in mods: %v", names)
	}
	if _, err := LinkWorkshop(root, cartridge.PlanMods{Dir: ".cartridge/x", AppID: 1}, nil); err == nil {
		t.Fatal("mods directory inside .cartridge accepted")
	}
}

func TestWorkshopRetryAndPlantedLinks(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	plan := cartridge.PlanMods{Provider: cartridge.ModProviderSteamWorkshop, Dir: "mods", AppID: 7, Mods: []cartridge.ModRef{{ModID: 1}, {ModID: 2}, {ModID: 3}}}
	stash := filepath.Join(dir, cartridge.WorkshopStashDir, "steamapps", "workshop")
	// 1 is downloaded, 2 timed out (partial download), 3 was refused.
	for _, sub := range []string{"content/7/1", "downloads/7/2"} {
		if err := os.MkdirAll(filepath.Join(stash, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if retry := RetryWorkshopItems(root, plan); !reflect.DeepEqual(retry, []int{2}) {
		t.Fatalf("retry %v", retry)
	}

	// A game server replaces the content directory with a link to the data directory: the cleanup must not run there.
	if err := os.MkdirAll(filepath.Join(dir, "saves"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(stash, "content", "7")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../../../../..", filepath.Join(stash, "content", "7")); err != nil {
		t.Fatal(err)
	}
	if _, err := LinkWorkshop(root, cartridge.PlanMods{Provider: cartridge.ModProviderSteamWorkshop, Dir: "mods", AppID: 7}, nil); err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"saves", "mods", ".cartridge"} {
		if _, err := os.Stat(filepath.Join(dir, kept)); err != nil {
			t.Fatalf("%s was removed through the planted link: %v", kept, err)
		}
	}
}

func TestInstallDirsShareTheStash(t *testing.T) {
	content := map[string]string{"/a": "mod a", "/b": "mod b"}
	cdn := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content[r.URL.Path]))
	}))
	defer cdn.Close()
	host, _ := url.Parse(cdn.URL)
	downloadHosts[host.Hostname()] = true
	defer delete(downloadHosts, host.Hostname())

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file := func(mod int, name, path string) File {
		return File{ModID: mod, FileID: mod * 10, FileName: name, DownloadURL: cdn.URL + path, SHA1: sum(content[path]), Size: 5}
	}
	ctx := context.Background()
	downloads := 0
	logf := func(format string, args ...any) {
		if strings.HasPrefix(format, "mods: downloading") {
			downloads++
		}
	}
	dirs := []Dir{
		{Dir: "mods", Files: []File{file(1, "a.jar", "/a")}},
		{Dir: "plugins/", Files: []File{file(2, "b.jar", "/b")}},
	}
	for run := 1; run <= 2; run++ {
		result, err := InstallDirs(ctx, cdn.Client(), root, "curseforge", dirs, 1<<20, logf)
		if err != nil || len(result.Errors) != 0 || len(result.Installed) != 2 {
			t.Fatalf("run %d: %+v %v", run, result, err)
		}
		for link, want := range map[string]string{"mods/a.jar": "mod a", "plugins/b.jar": "mod b"} {
			if data, err := os.ReadFile(filepath.Join(dir, link)); err != nil || string(data) != want {
				t.Fatalf("run %d: %s: %q %v", run, link, data, err)
			}
		}
	}
	if dirs[1].Dir != "plugins/" {
		t.Fatal("the caller's slice was changed")
	}
	// The second run finds both files in the stash.
	if downloads != 2 {
		t.Fatalf("%d downloads, want 2", downloads)
	}

	// A mod moves from one directory to the other: the stash file stays, only the links change.
	dirs = []Dir{{Dir: "mods"}, {Dir: "plugins", Files: []File{file(1, "a.jar", "/a"), file(2, "b.jar", "/b")}}}
	if result, err := InstallDirs(ctx, cdn.Client(), root, "curseforge", dirs, 1<<20, logf); err != nil || len(result.Errors) != 0 {
		t.Fatalf("move: %+v %v", result, err)
	}
	if names := listDir(t, filepath.Join(dir, "mods")); len(names) != 0 {
		t.Fatalf("mods dir %v", names)
	}
	if strings.Join(listDir(t, filepath.Join(dir, "plugins")), ",") != "a.jar,b.jar" || downloads != 2 {
		t.Fatalf("plugins dir %v, %d downloads", listDir(t, filepath.Join(dir, "plugins")), downloads)
	}

	// A directory that keeps its mods (they could not be resolved) keeps their stash files.
	dirs = []Dir{{Dir: "mods"}, {Dir: "plugins", Keep: true, Files: []File{file(9, "x.jar", "/a")}}}
	if result, err := InstallDirs(ctx, cdn.Client(), root, "curseforge", dirs, 1<<20, logf); err != nil || len(result.Errors) != 0 || len(result.Removed) != 0 {
		t.Fatalf("keep: %+v %v", result, err)
	}
	for _, link := range []string{"plugins/a.jar", "plugins/b.jar"} {
		if _, err := os.ReadFile(filepath.Join(dir, link)); err != nil {
			t.Fatalf("kept %s: %v", link, err)
		}
	}

	if _, err := InstallDirs(ctx, cdn.Client(), root, "curseforge", []Dir{{Dir: "mods"}, {Dir: "./mods"}}, 1<<20, nil); err == nil {
		t.Fatal("a directory listed twice was accepted")
	}
}
