package lifecycle

import (
	"context"
	"crypto/sha1" // #nosec G505 -- CurseForge publishes SHA-1 checksums
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/fetch"
	"github.com/ips-hosting/game-images/cartridge/mods"
)

// testLog records the lines of a step.
type testLog struct{ lines []string }

func (l *testLog) Info(line string) { l.lines = append(l.lines, line) }
func (l *testLog) Warn(line string) { l.lines = append(l.lines, "Warning: "+line) }

func (l *testLog) has(part string) bool {
	return slices.ContainsFunc(l.lines, func(line string) bool { return strings.Contains(line, part) })
}

// fakeDriver records the stages and hooks and fails the stages listed in fail.
type fakeDriver struct {
	stages []string
	hooks  int
	fail   map[string]error
	// onStage runs before a stage returns.
	onStage func(ctx context.Context, stage cartridge.PlanStage)
}

func (f *fakeDriver) RunStage(ctx context.Context, stage cartridge.PlanStage) error {
	f.stages = append(f.stages, stage.Kind)
	if f.onStage != nil {
		f.onStage(ctx, stage)
	}
	return f.fail[stage.Kind]
}

func (f *fakeDriver) ApplyHooks(context.Context, []cartridge.PlanHookOp) error {
	f.hooks++
	return nil
}

func installPlan() *cartridge.InstallPlan {
	return &cartridge.InstallPlan{
		Stages:      []cartridge.PlanStage{{Kind: cartridge.StageSteamcmd}, {Kind: cartridge.StageScript}},
		PostInstall: []cartridge.PlanHookOp{{EnsureDir: &cartridge.EnsureDir{Path: "a"}}},
	}
}

func TestInstall(t *testing.T) {
	ctx := context.Background()
	driver, log := &fakeDriver{}, &testLog{}
	if complete, err := Install(ctx, installPlan(), driver, log, InstallOptions{}); err != nil || !complete {
		t.Fatalf("install: %v %v", complete, err)
	}
	if !slices.Equal(driver.stages, []string{"steamcmd", "script"}) || driver.hooks != 1 || !log.has("Running install stage 2/2 (script)") {
		t.Fatalf("stages %v hooks %d log %v", driver.stages, driver.hooks, log.lines)
	}

	// A failed stage ends the install with an error that names it; the hooks do not run.
	driver = &fakeDriver{fail: map[string]error{"steamcmd": errors.New("exit 8")}}
	if _, err := Install(ctx, installPlan(), driver, &testLog{}, InstallOptions{}); err == nil || err.Error() != "install stage 1 (steamcmd): exit 8" {
		t.Fatalf("error %v", err)
	}
	if len(driver.stages) != 1 || driver.hooks != 0 {
		t.Fatalf("stages %v hooks %d", driver.stages, driver.hooks)
	}

	// An update of an installed server: a warning, the installed version starts.
	driver, log = &fakeDriver{fail: map[string]error{"steamcmd": errors.New("Steam is down")}}, &testLog{}
	if complete, err := Install(ctx, installPlan(), driver, log, InstallOptions{KeepInstalled: true}); err != nil || complete {
		t.Fatalf("keep installed: %v %v", complete, err)
	}
	if !log.has("Warning: the update failed, the installed version starts: install stage 1 (steamcmd): Steam is down") {
		t.Fatalf("log %v", log.lines)
	}

	// A stop is never a warning.
	stopped, stop := context.WithCancel(ctx)
	driver = &fakeDriver{fail: map[string]error{"steamcmd": errors.New("killed")}, onStage: func(context.Context, cartridge.PlanStage) { stop() }}
	if _, err := Install(stopped, installPlan(), driver, &testLog{}, InstallOptions{KeepInstalled: true}); !errors.Is(err, context.Canceled) {
		t.Fatalf("stop: %v", err)
	}
}

func workshopPlan() cartridge.PlanMods {
	return cartridge.PlanMods{
		Provider: cartridge.ModProviderSteamWorkshop, Dir: "mods", AppID: 107410,
		Mods:  []cartridge.ModRef{{ModID: 1}, {ModID: 2}, {ModID: 3}},
		Stage: &cartridge.PlanStage{Kind: cartridge.StageSteamcmd, Steamcmd: &cartridge.SteamcmdStage{AppID: 107410, WorkshopItems: []int{1, 2, 3}}},
	}
}

func TestDownloadWorkshop(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	partial := func(id string) string {
		return filepath.Join(dir, cartridge.WorkshopStashDir, "steamapps/workshop/downloads/107410", id)
	}
	// Run 1 downloads item 1 and leaves a partial download of item 2; item 3 is refused. Run 2 finishes item 2.
	var runs [][]int
	driver := &fakeDriver{onStage: func(_ context.Context, stage cartridge.PlanStage) {
		runs = append(runs, stage.Steamcmd.WorkshopItems)
		switch len(runs) {
		case 1:
			must(t, os.MkdirAll(filepath.Join(dir, cartridge.WorkshopItemDir(107410, 1)), 0o755))
			must(t, os.MkdirAll(partial("2"), 0o755))
		case 2:
			must(t, os.RemoveAll(partial("2")))
			must(t, os.MkdirAll(filepath.Join(dir, cartridge.WorkshopItemDir(107410, 2)), 0o755))
		}
	}}
	log := &testLog{}
	if err := DownloadWorkshop(context.Background(), root, workshopPlan(), driver, log, WorkshopOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || !slices.Equal(runs[1], []int{2}) {
		t.Fatalf("runs %v", runs)
	}
	if !log.has("Warning: 1 Steam Workshop item(s) could not be downloaded and are skipped: 3") {
		t.Fatalf("log %v", log.lines)
	}

	// A run that times out is a warning; a stop ends the download with the error of ctx.
	driver = &fakeDriver{onStage: func(ctx context.Context, _ cartridge.PlanStage) { <-ctx.Done() }}
	log = &testLog{}
	if err := DownloadWorkshop(context.Background(), root, workshopPlan(), driver, log, WorkshopOptions{AttemptTimeout: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if !log.has("was stopped after 1ms") || len(driver.stages) != 1 {
		t.Fatalf("timeout: %v %v", driver.stages, log.lines)
	}
	stopped, stop := context.WithCancel(context.Background())
	driver = &fakeDriver{onStage: func(context.Context, cartridge.PlanStage) { stop() }}
	if err := DownloadWorkshop(stopped, root, workshopPlan(), driver, &testLog{}, WorkshopOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("stop: %v", err)
	}
}

// fakeResolver answers with a fixed resolution or error.
type fakeResolver struct {
	resolution *Resolution
	err        error
	calls      int
}

func (f *fakeResolver) ResolveMods(context.Context, []cartridge.PlanMods) (*Resolution, error) {
	f.calls++
	return f.resolution, f.err
}

func TestInstallCurseForge(t *testing.T) {
	content := map[string]string{"/a.jar": "mod a", "/b.jar": "mod b"}
	cdn := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, ok := content[r.URL.Path]; ok {
			_, _ = w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	defer cdn.Close()
	address := cdn.Listener.Addr().String()
	client := &http.Client{
		CheckRedirect: fetch.CheckRedirect,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network string, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, address)
			},
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // #nosec G402 -- test server
		},
	}
	file := func(mod int, name string) mods.File {
		sum := sha1.Sum([]byte(content["/"+name])) // #nosec G401 -- CurseForge publishes SHA-1 checksums
		return mods.File{ModID: mod, FileID: mod * 10, FileName: name, DownloadURL: "https://edge.forgecdn.net/" + name, SHA1: hex.EncodeToString(sum[:]), Size: int64(len(content["/"+name]))}
	}
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx := context.Background()
	plans := []cartridge.PlanMods{
		{Provider: cartridge.ModProviderCurseForge, Dir: "mods", Mods: []cartridge.ModRef{{ModID: 1}, {ModID: 2}, {ModID: 3}}},
		{Provider: cartridge.ModProviderSteamWorkshop, Dir: "workshop"},
	}
	list := func() string {
		entries, _ := os.ReadDir(filepath.Join(dir, "mods"))
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, ",")
	}

	// Mod 3 has no file: a warning. A file for another directory is skipped.
	resolver := &fakeResolver{resolution: &Resolution{
		Files:      []ResolvedFile{{Dir: "mods", File: file(1, "a.jar")}, {Dir: "./mods/", File: file(2, "b.jar")}, {Dir: "other", File: file(1, "a.jar")}},
		Unresolved: []UnresolvedMod{{Dir: "mods", Name: "x\n7", Message: "not found"}},
	}}
	log := &testLog{}
	if err := InstallCurseForge(ctx, client, root, plans, resolver, 1<<20, log); err != nil {
		t.Fatal(err)
	}
	if list() != "a.jar,b.jar" {
		t.Fatalf("mods %q log %v", list(), log.lines)
	}
	for _, want := range []string{"mods: 2 of 2 file(s) installed", "Warning: the mod 3 could not be resolved", "Warning: 1 mod file(s) for a directory the game definition does not declare", "Warning: the mod x 7 is skipped (an installed version stays): not found"} {
		if !log.has(want) {
			t.Errorf("missing %q in %v", want, log.lines)
		}
	}

	// The resolver fails: everything stays, also unlisted mods.
	plans[0].Mods = plans[0].Mods[:1]
	log = &testLog{}
	if err := InstallCurseForge(ctx, client, root, plans, &fakeResolver{err: errors.New("CURSEFORGE_API_KEY is not set")}, 1<<20, log); err != nil {
		t.Fatal(err)
	}
	if list() != "a.jar,b.jar" || !log.has("could not be resolved (CURSEFORGE_API_KEY is not set), the installed mods stay as they are") {
		t.Fatalf("mods %q log %v", list(), log.lines)
	}

	// Without listed mods the resolver is not asked, and the links of the former mods are removed.
	plans[0].Mods = nil
	resolver = &fakeResolver{err: errors.New("unreachable")}
	if err := InstallCurseForge(ctx, client, root, plans, resolver, 1<<20, &testLog{}); err != nil {
		t.Fatal(err)
	}
	if resolver.calls != 0 || list() != "" {
		t.Fatalf("calls %d mods %q", resolver.calls, list())
	}
}

func TestLine(t *testing.T) {
	if got := Line(" a\x00b\nc\xff ", 100); got != "a b c" {
		t.Fatalf("%q", got)
	}
	if got := Line("äöü", 5); got != "äö" {
		t.Fatalf("%q", got)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
