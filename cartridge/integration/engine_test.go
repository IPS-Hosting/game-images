package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ips-hosting/game-images/cartridge"
)

// fakeHost is a server in memory.
type fakeHost struct {
	mu       sync.Mutex
	settings map[string]string
	files    map[string]string
	modified time.Time
	address  string
	sent     []string
	removed  []string
	copied   []string
	answer   func(command string)
}

func (h *fakeHost) Values() Values {
	return Values{Settings: h.settings, Ports: map[string]cartridge.PortInfo{"game": {Container: 1000, Exposed: 2000}}, IPv4: "192.0.2.1"}
}
func (h *fakeHost) Address(context.Context, int) (string, error) { return h.address, nil }
func (h *fakeHost) SendCommand(_ context.Context, command string) error {
	h.mu.Lock()
	h.sent = append(h.sent, command)
	h.mu.Unlock()
	if h.answer != nil {
		h.answer(command)
	}
	return nil
}
func (h *fakeHost) ReadFile(name string, _ int64) ([]byte, time.Time, error) {
	return []byte(h.files[name]), h.modified, nil
}
func (h *fakeHost) Glob(pattern string) ([]Entry, error) {
	var entries []Entry
	for name, content := range h.files {
		if ok, _ := path.Match(pattern, name); ok {
			entries = append(entries, Entry{Path: name, Size: int64(len(content)), Modified: h.modified})
		}
	}
	return entries, nil
}
func (h *fakeHost) WriteFile(name string, content []byte) error {
	h.files[name] = string(content)
	return nil
}
func (h *fakeHost) Remove(name string) error { h.removed = append(h.removed, name); return nil }
func (h *fakeHost) Copy(from, to string) error {
	h.copied = append(h.copied, from+">"+to)
	return nil
}

func mustParse(t *testing.T, text string) *Integration {
	t.Helper()
	i, err := Parse([]byte("apiVersion: 1\n" + text))
	if err != nil {
		t.Fatal(err)
	}
	return i
}

const sourceGame = `
reads:
  helper: { file: { path: status.json, maxAge: 60 }, parse: { format: json } }
  status:
    console: { command: status, output: '^(hostname|map|players|#)', end: '^#end' }
    parse: { format: source-status }
    onDemand: true
players:
  from: [helper.players, status.players]
  fields: { id: id, name: name }
  columns:
    - { id: session, name: Session, path: session }
    - { id: ping, name: Ping, path: ping, type: number }
    - { id: x, name: X, path: x, type: number, sensitive: true }
    - { id: y, name: Y, path: y, type: number, sensitive: true }
  actions:
    - id: kick
      name: Kick
      inputs: [{ id: reason, name: { de: Grund, en: Reason }, optional: true }]
      run: [{ console: 'kickid {{ row.session }} "{{ input.reason }}"' }]
map: { table: players, x: x, y: y, bounds: [0, 0, 10, 10] }
metrics: [{ id: fps, name: FPS, from: helper.fps, worse: lower }]
events:
  - { id: join, kind: join, pattern: '^(?P<name>.+) joined$', text: { de: '{{ name }} ist da', en: '{{ name }} joined' } }
`

func TestConsoleAnswerIsHiddenAndOnlyUsedWithoutTheHelper(t *testing.T) {
	host := &fakeHost{files: map[string]string{}, modified: time.Now()}
	e := New(mustParse(t, sourceGame), host)
	var visible []string
	host.answer = func(string) {
		for _, line := range []string{"> status", "hostname: x", `# 2 "Bob" STEAM_0:1:2 01:05 30 0 active 1.2.3.4:5`, "Alice joined", "#end", "after"} {
			if !e.ConsoleLine(line, time.Now()) {
				visible = append(visible, line)
			}
		}
	}
	state := e.State(t.Context(), true)
	rows := state.Tables["players"].Rows
	if len(rows) != 1 || rows[0].Name != "Bob" || rows[0].ID != "STEAM_0:1:2" || rows[0].Cells["ping"] != 30.0 {
		t.Fatalf("rows %+v", state.Tables)
	}
	if encoded, _ := json.Marshal(state); strings.Contains(string(encoded), "1.2.3.4") {
		t.Fatal("the address of a player is in the state")
	}
	if strings.Join(visible, ",") != "Alice joined,after" {
		t.Fatalf("visible %q", visible)
	}
	if len(e.State(t.Context(), true).Events) != 1 {
		t.Fatal("the event is missing")
	}

	// With the status file of the helper, the console stays quiet.
	host.files["status.json"] = `{"fps": 66, "players": [{"id": "1", "name": "Eve", "session": 7, "x": 1, "y": 2}]}`
	host.sent = nil
	e.Reset()
	state = e.State(t.Context(), true)
	if len(host.sent) != 0 || state.Tables["players"].Rows[0].Name != "Eve" || state.Metrics["fps"] != 66 {
		t.Fatalf("sent %q, state %+v", host.sent, state)
	}
	if viewer := state.ForViewer(e.Integration()); viewer.Tables["players"].Rows[0].Cells["x"] != nil || state.Tables["players"].Rows[0].Cells["x"] == nil {
		t.Fatal("positions are only for moderators")
	}
	// A status file that is not written any more does not count.
	host.modified = time.Now().Add(-2 * time.Minute)
	e.Reset()
	if state = e.State(t.Context(), true); state.Metrics["fps"] != 0 {
		t.Fatal("an old status file was used")
	}
	if metrics := e.Metrics(t.Context()); len(metrics) != 0 {
		t.Fatalf("metrics %v", metrics)
	}
}

func TestActionInsertsOnlyExistingRowsAndSafeValues(t *testing.T) {
	host := &fakeHost{files: map[string]string{"status.json": `{"players": [{"id": "1", "name": "Eve", "session": 7}]}`}, modified: time.Now()}
	e := New(mustParse(t, sourceGame), host)
	run := func(row, reason string) error {
		prepared, err := e.Prepare(t.Context(), Call{Action: "players.kick", Row: row, Inputs: map[string]string{"reason": reason}}, true)
		if err != nil {
			return err
		}
		_, err = e.Run(t.Context(), prepared, true)
		return err
	}
	if err := run("1", `bye"; quit; "`); err != nil {
		t.Fatal(err)
	}
	if host.sent[0] != `kickid 7 "bye', quit, '"` {
		t.Fatalf("sent %q", host.sent[0])
	}
	if err := run("1", "a\nquit"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("line break: %v", err)
	}
	if err := run("1", `a\nquit`); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("backslash: %v", err)
	}
	if err := run("2", ""); !errors.Is(err, ErrUnknownRow) {
		t.Fatalf("unknown row: %v", err)
	}
	if _, err := e.Prepare(t.Context(), Call{Action: "players.kick", Row: "1"}, false); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("stopped server: %v", err)
	}
	if len(host.sent) != 1 {
		t.Fatalf("sent %q", host.sent)
	}
}

func TestListFileKeepsTheRestOfTheFile(t *testing.T) {
	i := mustParse(t, `
lists:
  - id: admins
    name: Admins
    file: { path: adminlist.txt, comment: '//', entry: { name: ID, pattern: '[0-9]+' }, reload: reload }
`)
	again, err := ParseCompat(Marshal(i))
	if err != nil {
		t.Fatal(err)
	}
	if string(Marshal(again)) != string(Marshal(i)) {
		t.Fatal("expanding twice changes the integration")
	}
	host := &fakeHost{files: map[string]string{"adminlist.txt": "// List\r\n1 // Bob\r\n2\r\n"}, modified: time.Now()}
	e := New(again, host)
	call := func(action, row, entry string, running bool) error {
		call := Call{Action: action, Row: row}
		if entry != "" {
			call.Inputs = map[string]string{"entry": entry}
		}
		prepared, err := e.Prepare(t.Context(), call, running)
		if err != nil {
			return err
		}
		_, err = e.Run(t.Context(), prepared, running)
		return err
	}
	if err := call("lists.admins.add", "", "3", false); err != nil {
		t.Fatal(err)
	}
	if err := call("lists.admins.remove", "2", "", true); err != nil {
		t.Fatal(err)
	}
	if err := call("lists.admins.add", "", "x", true); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	if got := host.files["adminlist.txt"]; got != "// List\r\n1 // Bob\r\n3\r\n" {
		t.Fatalf("file %q", got)
	}
	if strings.Join(host.sent, ",") != "reload" {
		t.Fatalf("sent %q", host.sent)
	}
}

func TestLongIntegersStayExact(t *testing.T) {
	document, err := (&Parser{Format: FormatJSON}).parse([]byte(`{"ids": [102414134766312789, 18446744073709551615], "n": 1.5, "small": 7}`))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"ids.0": "102414134766312789", "ids.1": "18446744073709551615", "n": "1.5", "small": "7"} {
		if got := asText(lookup(document, path)); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	changed, err := changeJSONList(`[{"id": 76561198000000001}, {"id": 76561198000000002}]`, "", func(list []any) ([]any, error) {
		return slices.DeleteFunc(list, func(entry any) bool { return asText(lookup(entry, "id")) == "76561198000000001" }), nil
	})
	if err != nil || strings.Join(strings.Fields(string(changed)), "") != `[{"id":76561198000000002}]` {
		t.Fatalf("changed list %s, %v", changed, err)
	}
}

func TestListFileWithSectionAndPrefix(t *testing.T) {
	i := mustParse(t, `
lists:
  - id: bans
    name: Bans
    file: { path: Admin.ini, section: Banned, prefix: 'Ban=', entry: { name: ID, pattern: '[0-9]+' } }
`)
	const start = "[Moderators]\nModerator=1\n\n[Banned]\nBan=2\nOther=3\n\n[Last]\nBan=4\n"
	host := &fakeHost{files: map[string]string{"Admin.ini": start}, modified: time.Now()}
	e := New(i, host)
	call := func(c Call) {
		t.Helper()
		prepared, err := e.Prepare(t.Context(), c, false)
		if err == nil {
			_, err = e.Run(t.Context(), prepared, false)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	call(Call{Action: "lists.bans.add", Inputs: map[string]string{"entry": "4"}})
	if got, want := host.files["Admin.ini"], strings.Replace(start, "Other=3\n", "Other=3\nBan=4\n", 1); got != want {
		t.Fatalf("after add %q", got)
	}
	call(Call{Action: "lists.bans.remove", Row: "4"})
	if got := host.files["Admin.ini"]; got != start {
		t.Fatalf("after remove %q", got)
	}
	host.files["Admin.ini"] = "[Moderators]\n"
	call(Call{Action: "lists.bans.add", Inputs: map[string]string{"entry": "5"}})
	if got := host.files["Admin.ini"]; got != "[Moderators]\n[Banned]\nBan=5\n" {
		t.Fatalf("new section %q", got)
	}
}

func TestHTTPSourceWithLogin(t *testing.T) {
	logins, body := 0, ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/api/login":
			logins++
			_, _ = io.WriteString(w, `{"data": {"token": "t`+string(rune('0'+logins))+`"}}`)
		case r.Header.Get("Authorization") != "Bearer t2":
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodPost:
			body = string(data)
		default:
			_, _ = io.WriteString(w, `{"day": 12, "players": [{"userId": "steam_1", "name": "A", "location_x": 100}]}`)
		}
	}))
	defer server.Close()
	host := &fakeHost{address: strings.TrimPrefix(server.URL, "http://"), settings: map[string]string{"pw": "secret"}}
	e := New(mustParse(t, `
sources:
  api:
    kind: http
    containerPort: 8212
    basePath: /api
    headers: { Authorization: 'Bearer {{ token }}' }
    login: { path: /login, body: { password: '{{ setting.pw }}' }, token: data.token }
reads:
  info: { http: { source: api, path: /info } }
facts: [{ id: day, name: Day, type: number, from: info.day }]
players:
  from: info.players
  fields: { id: userId, name: name }
  columns: [{ id: km, name: Distance, path: location_x, type: number, scale: 0.01 }]
  actions:
    - id: ban
      name: Ban
      inputs: [{ id: days, name: Days, type: number, min: 1, max: 30 }]
      run: [{ http: { source: api, method: POST, path: '/ban/{{ row.id }}', body: { id: '{{ row.id }}', days: '{{ input.days }}' } } }]
`), host)
	state := e.State(t.Context(), true)
	if state.Facts["day"] != 12.0 || state.Tables["players"].Rows[0].Cells["km"] != 1.0 || logins != 2 {
		t.Fatalf("state %+v, logins %d, %v", state, logins, e.Problems())
	}
	if _, err := e.Prepare(t.Context(), Call{Action: "players.ban", Row: "steam_1", Inputs: map[string]string{"days": "31"}}, true); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
	prepared, err := e.Prepare(t.Context(), Call{Action: "players.ban", Row: "steam_1", Inputs: map[string]string{"days": "3"}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), prepared, true); err != nil {
		t.Fatal(err)
	}
	if body != `{"days":3,"id":"steam_1"}` {
		t.Fatalf("body %s", body)
	}
}

func TestUnavailableSourceTellsWhatToDo(t *testing.T) {
	e := New(mustParse(t, `
sources:
  rcon:
    kind: rcon
    dialect: battleye
    port: game
    passwordSetting: pw
    when: { setting: pw, notEquals: '' }
    unavailable: { de: Setz ein Passwort., en: Set a password. }
reads:
  players: { rcon: { source: rcon, command: players }, parse: { format: battleye-players } }
players: { from: players.players, fields: { id: id, name: name } }
actions: [{ id: say, name: Say, inputs: [{ id: text, name: Text }], run: [{ rcon: { source: rcon, command: 'say -1 {{ input.text }}' } }] }]
`), &fakeHost{settings: map[string]string{"pw": ""}})
	state := e.State(t.Context(), true)
	if state.Tables["players"].Reason != ReasonUnavailable || state.Unavailable["players"].En != "Set a password." || state.Unavailable["actions.say"].De != "Setz ein Passwort." {
		t.Fatalf("state %+v", state)
	}
	if _, err := e.Prepare(t.Context(), Call{Action: "actions.say", Inputs: map[string]string{"text": "x"}}, true); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestBackupsOfTheGameAreNotAmongTheWorlds(t *testing.T) {
	i := mustParse(t, `
reads:
  worlds: { dir: { path: 'worlds/*', name: '^([^.]+)\.db$', exclude: '_backup_' } }
  backups: { dir: { path: 'worlds/*', name: '^(?P<name>(?P<world>[^.]+)_backup_[^.]+)\.db$' } }
worlds: { from: worlds.entries, fields: { id: name }, active: { setting: world, select: true } }
backups:
  from: backups.entries
  fields: { id: name }
  columns: [{ id: world, name: World, path: world }]
  actions:
    - { id: restore, name: Restore, permission: world, offline: true, run: [{ copy: { from: 'worlds/{{ row.id }}.db', to: 'worlds/{{ row.world }}.db' } }] }
`)
	host := &fakeHost{files: map[string]string{"worlds/a.db": "now", "worlds/a_backup_auto-1.db": "old"}, settings: map[string]string{"world": "a"}}
	e := New(i, host)
	state := e.State(t.Context(), false)
	if rows := state.Tables["worlds"].Rows; len(rows) != 1 || rows[0].ID != "a" || !rows[0].Active {
		t.Errorf("worlds %+v", rows)
	}
	if rows := state.Tables["backups"].Rows; len(rows) != 1 || rows[0].ID != "a_backup_auto-1" || rows[0].Cells["world"] != "a" {
		t.Errorf("backups %+v", rows)
	}
	prepared, err := e.Prepare(t.Context(), Call{Action: "backups.restore", Row: "a_backup_auto-1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), prepared, false); err != nil || !slices.Equal(host.copied, []string{"worlds/a_backup_auto-1.db>worlds/a.db"}) {
		t.Errorf("%v, %v", err, host.copied)
	}
}

func TestBackupsAreNotAdded(t *testing.T) {
	_, err := Parse([]byte(`
apiVersion: 1
reads: { saves: { dir: { path: 'saves/*' } } }
backups: { from: saves.entries, fields: { id: name }, add: { name: Add, permission: world, run: [{ console: save }] } }
`))
	if err == nil || !strings.Contains(err.Error(), "the game makes its backups itself") {
		t.Errorf("err = %v", err)
	}
}

func TestCommandsOfTheServer(t *testing.T) {
	i := mustParse(t, `
reads: { commands: { file: { path: commands.json }, parse: { format: json }, every: 60 } }
commands: { from: commands.list }
`)
	list := []string{
		`"zeta"`, `{ "name": "ulx kick", "args": "<player>", "help": "Kicks\na player" }`, `{ "name": "ulx kick", "help": "again" }`,
		`"say hi; quit"`, `"a \"b\""`, `"` + strings.Repeat("x", 65) + `"`, `""`, `7`, `{ "help": "no name" }`,
		`{ "name": "long", "help": "` + strings.Repeat("ä", 300) + `" }`,
	}
	host := &fakeHost{files: map[string]string{"commands.json": `{ "list": [` + strings.Join(list, ",") + `] }`}}
	e := New(i, host)
	commands := e.Commands(t.Context(), true)
	var names []string
	for _, command := range commands {
		names = append(names, command.Name)
	}
	if !slices.Equal(names, []string{"7", "long", "ulx kick", "zeta"}) {
		t.Fatalf("names %q", names)
	}
	if got := commands[2]; got.Args != "<player>" || strings.ContainsAny(got.Help, "\r\n") || got.Help == "again" {
		t.Errorf("command %+v", got)
	}
	if n := utf8.RuneCountInString(commands[1].Help); n > maxCommandText {
		t.Errorf("help has %d characters", n)
	}
	if commands := e.Commands(t.Context(), false); commands != nil {
		t.Errorf("a stopped server has commands: %v", commands)
	}
}

func TestCommandsAreLimited(t *testing.T) {
	i := mustParse(t, "reads: { c: { file: { path: c.json }, parse: { format: json } } }\ncommands: { from: c.list }\n")
	var list []string
	for n := range maxCommands + 50 {
		list = append(list, fmt.Sprintf(`"c%d"`, n))
	}
	host := &fakeHost{files: map[string]string{"c.json": `{ "list": [` + strings.Join(list, ",") + `] }`}}
	if n := len(New(i, host).Commands(t.Context(), true)); n != maxCommands {
		t.Errorf("%d commands", n)
	}
}

func TestWorldPathsStayInTheirDirectory(t *testing.T) {
	i := mustParse(t, `
reads:
  saves: { dir: { path: 'saves/*.zip', name: '^(.+)\.zip$' } }
worlds:
  from: saves.entries
  fields: { id: name }
  active: { setting: save, select: true }
  actions:
    - { id: delete, name: Delete, permission: world, offline: true, run: [{ delete: 'saves/{{ row.id }}.zip' }] }
    - { id: copy, name: Copy, permission: world, backup: none, inputs: [{ id: name, name: Name }], run: [{ copy: { from: 'saves/{{ row.id }}.zip', to: 'saves/{{ input.name }}.zip', new: true } }] }
`)
	host := &fakeHost{files: map[string]string{"saves/a.zip": "x", "saves/b.zip": "x"}, settings: map[string]string{"save": "b"}}
	e := New(i, host)
	state := e.State(t.Context(), false)
	if rows := state.Tables["worlds"].Rows; len(rows) != 2 || rows[0].Active == rows[1].Active {
		t.Fatalf("rows %+v", rows)
	}
	prepared, err := e.Prepare(t.Context(), Call{Action: "worlds.select", Row: "a"}, false)
	if err != nil || prepared.Settings["save"] != "a" || !prepared.Action.Restart {
		t.Fatalf("%+v %v", prepared, err)
	}
	for _, name := range []string{"../../etc", "a/b", "*", ".."} {
		prepared, err := e.Prepare(t.Context(), Call{Action: "worlds.copy", Row: "a", Inputs: map[string]string{"name": name}}, false)
		if err == nil {
			_, err = e.Run(t.Context(), prepared, false)
		}
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A name that exists is refused before anything runs, and again when it appears meanwhile.
	copyTo := func(name string) (*Prepared, error) {
		return e.Prepare(t.Context(), Call{Action: "worlds.copy", Row: "a", Inputs: map[string]string{"name": name}}, false)
	}
	for _, name := range []string{"a", "b"} {
		if _, err := copyTo(name); !errors.Is(err, ErrExists) {
			t.Errorf("copy to %s: %v", name, err)
		}
	}
	if prepared, err = copyTo("c"); err != nil {
		t.Fatal(err)
	}
	host.files["saves/c.zip"] = "x"
	if _, err := e.Run(t.Context(), prepared, false); !errors.Is(err, ErrExists) {
		t.Errorf("copy to a new file: %v", err)
	}
	if len(host.copied) != 0 {
		t.Fatalf("copied %v", host.copied)
	}
	delete(host.files, "saves/c.zip")
	if _, err := e.Run(t.Context(), prepared, false); err != nil || strings.Join(host.copied, ",") != "saves/a.zip>saves/c.zip" {
		t.Fatalf("copied %v, %v", host.copied, err)
	}
	if prepared, err = e.Prepare(t.Context(), Call{Action: "worlds.delete", Row: "a"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), prepared, false); err != nil || strings.Join(host.removed, ",") != "saves/a.zip" {
		t.Fatalf("removed %v, %v", host.removed, err)
	}
}

func TestLogRead(t *testing.T) {
	e := New(mustParse(t, `
reads: { code: { log: { pattern: 'join code (?P<code>[0-9]{6})', clear: '^stopped' } } }
join: [{ id: code, name: Code, type: code, from: code.code }]
`), &fakeHost{})
	e.ConsoleLine("Session registered with join code 123456", time.Now())
	if got := e.State(t.Context(), true).Join["code"]; got != "123456" {
		t.Fatalf("code %q", got)
	}
	e.ConsoleLine("stopped", time.Now())
	if got := e.State(t.Context(), true).Join["code"]; got != "" {
		t.Fatalf("code %q", got)
	}
}

func TestBattlEyePacketsAndPlayers(t *testing.T) {
	document, err := parseBattlEyePlayers("Players on server:\n[#] [IP Address]:[Port] [Ping] [GUID] [Name]\n--\n0   192.0.2.7:2304  47  0123456789abcdef0123456789ABCDEF(OK) John Doe (Lobby)\n(1 players in total)")
	if err != nil {
		t.Fatal(err)
	}
	player := lookup(document, "players.0").(map[string]any)
	if player["name"] != "John Doe" || player["session"] != "0" || player["lobby"] != true || player["ping"] != 47.0 {
		t.Fatalf("%v", player)
	}
}

func TestMinecraftList(t *testing.T) {
	for text, want := range map[string]string{
		"There are 2 of a max of 20 players online: Alice (069a79f4-44e9-4726-a5be-fca90e38aaf5), Bob (069a79f4-44e9-4726-a5be-fca90e38aaf6)": "Alice,Bob",
		"[12:00:00] [Server thread/INFO]: There are 1/20 players online:\n[12:00:00] [Server thread/INFO]: Alice":                             "Alice",
		"There are 2 out of maximum 20 players online.\ndefault: Alice, Bob":                                                                  "Alice,Bob",
		"There are 3/10 players online:\nCool Guy, Steve, xX Jürgen Xx":                                                                       "Cool Guy,Steve,xX Jürgen Xx",
		"There are 0 of a max of 20 players online: ":                                                                                         "",
	} {
		document, err := parseMinecraftList(text)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, player := range lookup(document, "players").([]any) {
			names = append(names, player.(map[string]any)["name"].(string))
		}
		if strings.Join(names, ",") != want {
			t.Errorf("%q: %v", text, names)
		}
	}
}

func TestPatternSeesTheValueWithoutBlanks(t *testing.T) {
	input := Input{ID: "text", Type: "text", Pattern: `^[^/].*$`}
	for _, value := range []string{"/op Eve", " /op Eve", "\u00a0/op Eve", "\u3000/op Eve"} {
		if _, err := checkInput(input, value); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q: %v", value, err)
		}
	}
	if got, err := checkInput(input, " hello / world "); err != nil || got != " hello / world " {
		t.Fatalf("%q %v", got, err)
	}
}

func TestDocumentsAreLimited(t *testing.T) {
	for format, content := range map[string]string{
		FormatLines: strings.Repeat("a\n", maxValues+1),
		FormatJSON:  "[" + strings.Repeat("[],", maxValues) + "[]]",
	} {
		if _, err := (&Parser{Format: format}).parse([]byte(content)); err == nil {
			t.Errorf("%s: no error", format)
		}
	}
	if _, err := (&Parser{Format: FormatLines}).parse([]byte(strings.Repeat("a\n", 1000))); err != nil {
		t.Fatal(err)
	}
}

func TestConsoleCheckIgnoresItsOwnCommand(t *testing.T) {
	const game = `
actions:
  - id: add
    name: { de: x, en: x }
    run: [{ consoleCheck: { command: /whitelist add Bob, success: whitelist, failure: No player } }]
`
	host := &fakeHost{}
	e := New(mustParse(t, game), host)
	prepared, err := e.Prepare(t.Context(), Call{Action: "actions.add"}, true)
	if err != nil {
		t.Fatal(err)
	}
	host.answer = func(string) {
		e.ConsoleLine("Handling Console Command /whitelist add Bob", time.Now())
		e.ConsoleLine("No player with name or uid Bob exists", time.Now())
	}
	var refused *ActionError
	if _, err := e.Run(t.Context(), prepared, true); !errors.As(err, &refused) {
		t.Fatalf("%v", err)
	}
}

func TestJSONListKeepsTheRestOfTheFile(t *testing.T) {
	add := func(list []any) ([]any, error) { return append(list, "x"), nil }
	got, err := changeJSONList("{\n  \"name\": \"a\",\n  \"bans\": [\"b\"],\n  \"slots\": 16\n}", "bans", add)
	if err != nil || !strings.Contains(string(got), "\"slots\": 16") || !json.Valid(got) {
		t.Fatalf("%s %v", got, err)
	}
	if got, err := changeJSONList("", "", add); err != nil || !json.Valid(got) {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := changeJSONList("{broken", "bans", add); err == nil {
		t.Fatal("a broken file was replaced")
	}
}

func TestParseRejects(t *testing.T) {
	for name, text := range map[string]string{
		"unknown field":              "fact: []",
		"unknown read":               "facts: [{ id: a, name: A, from: x.y }]",
		"rcon without condition":     "sources: { r: { kind: rcon, port: game, passwordSetting: pw } }",
		"console read in metrics":    "reads: { s: { console: { command: status, output: x }, parse: { format: text } } }",
		"path outside":               "reads: { f: { file: { path: ../x }, parse: { format: text } } }",
		"delete without world":       "actions: [{ id: a, name: A, run: [{ delete: x }] }]",
		"settings with console":      "actions: [{ id: a, name: A, permission: console, settings: { map: x } }]",
		"delete with console":        "actions: [{ id: a, name: A, permission: console, run: [{ delete: x }] }]",
		"offline without permission": "actions: [{ id: a, name: A, offline: true, run: [{ listFile: { path: x, add: y } }] }]",
		"unknown permission":         "actions: [{ id: a, name: A, permission: owner, run: [{ console: save }] }]",
		"backup value":               "actions: [{ id: a, name: A, permission: world, backup: always, run: [{ delete: a }] }]",
		"backup of a command":        "actions: [{ id: a, name: A, backup: optional, run: [{ console: save }] }]",
		"delete without backup":      "actions: [{ id: a, name: A, permission: world, backup: none, run: [{ delete: a }] }]",
		"replace without backup":     "actions: [{ id: a, name: A, permission: world, backup: none, run: [{ copy: { from: a, to: b } }] }]",
		"offline console":            "actions: [{ id: a, name: A, permission: world, offline: true, run: [{ console: save }] }]",
		"unknown input":              "actions: [{ id: a, name: A, run: [{ console: 'say {{ input.x }}' }] }]",
		"template logic":             "actions: [{ id: a, name: A, run: [{ console: 'say {{ if x }}' }] }]",
		"text without English":       "facts: [{ id: a, name: { de: A }, from: x.y }]",
		"position not sensitive":     "reads: { r: { file: { path: x }, parse: { format: json } } }\nplayers: { from: r, fields: { id: id }, columns: [{ id: x, name: X, path: x }, { id: y, name: Y, path: y }] }\nmap: { table: players, x: x, y: y, bounds: [0, 0, 1, 1] }",
		"overview without a fact":    "overview: [facts.a]",
		"invalid regular expression": "events: [{ id: a, kind: info, pattern: '(', text: A }]",
	} {
		if _, err := Parse([]byte("apiVersion: 1\n" + text)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Somebody who may only moderate must not be able to become admin: an action that gives or takes a rank needs console.
func TestCheckRanks(t *testing.T) {
	const actions = `
players:
  from: p
  fields: { id: id }
  actions:
    - { id: kick, name: Kick, run: [{ console: 'kick {{ row.id }}' }] }
    - { id: promote, name: Up, PERMISSION run: [{ console: 'promote {{ row.id }}' }] }
lists:
  - { id: admins, name: Admins, file: { path: a.txt, PERMISSION entry: { name: ID } } }
  - { id: bans, name: Bans, file: { path: b.txt, entry: { name: ID } } }
actions:
  - { id: claim, name: Claim, PERMISSION inputs: [{ id: password, name: Admin password }], run: [{ console: 'claim {{ input.password }}' }] }
  - { id: edit, name: Edit admins, PERMISSION offline: true, run: [{ listFile: { path: c.txt, add: x } }] }
reads: { p: { file: { path: p.json }, parse: { format: json } } }
`
	for permission, want := range map[string]int{"": 5, "permission: moderate,": 5, "permission: console,": 0} {
		text := "apiVersion: 1\n" + strings.ReplaceAll(actions, "PERMISSION", permission)
		if permission != "permission: console," {
			text = strings.Replace(text, "offline: true, ", "", 1)
		}
		i, err := Parse([]byte(text))
		if err != nil {
			t.Fatalf("%q: %v", permission, err)
		}
		if errs := CheckRanks(i); len(errs) != want {
			t.Errorf("%q: got %d problems, want %d: %v", permission, len(errs), want, errs)
		}
	}
}

// rconServer answers one connection: the login, then every command with the texts of answer.
func rconServer(t *testing.T, password string, answer func(command string, write func(text string), conn net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		id, _, got, err := readSourceRcon(conn)
		if err != nil {
			return
		}
		_ = writeSourceRcon(conn, id, sourceRconAnswer, "")
		if got != password {
			id = -1
		}
		_ = writeSourceRcon(conn, id, sourceRconCommand, "")
		for {
			id, _, command, err := readSourceRcon(conn)
			if err != nil {
				return
			}
			answer(command, func(text string) { _ = writeSourceRcon(conn, id, sourceRconAnswer, text) }, conn)
		}
	}()
	return listener.Addr().String()
}

func TestSourceRcon(t *testing.T) {
	long := strings.Repeat("a", 4096)
	address := rconServer(t, "secret", func(command string, write func(string), _ net.Conn) {
		write(long)
		write(command)
	})
	if got, err := sourceRcon(t.Context(), address, "secret", "status"); err != nil || got != long+"status" {
		t.Fatalf("got %d bytes, %v", len(got), err)
	}
	address = rconServer(t, "secret", nil)
	if _, err := sourceRcon(t.Context(), address, "wrong", "status"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("wrong password: %v", err)
	}
	// A server that announces 2 GB must not make ipsd reserve them.
	address = rconServer(t, "secret", func(_ string, _ func(string), conn net.Conn) {
		_, _ = conn.Write([]byte{0xff, 0xff, 0xff, 0x7f, 2, 0, 0, 0})
	})
	if _, err := sourceRcon(t.Context(), address, "secret", "status"); err == nil || !strings.Contains(err.Error(), "invalid RCON packet") {
		t.Fatalf("huge packet: %v", err)
	}
}

func TestScaledNumberStaysFinite(t *testing.T) {
	factor := 1000.0
	if got := scaled(1e308, &factor); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestViewersGetNoSetupCode(t *testing.T) {
	state := &State{Setup: map[string]SetupState{"login": {Code: "ABCD"}}}
	if viewer := state.ForViewer(&Integration{}); viewer.Setup["login"].Code != "" || state.Setup["login"].Code != "ABCD" {
		t.Fatalf("viewer %+v, state %+v", viewer.Setup, state.Setup)
	}
}

func TestNeedsBackup(t *testing.T) {
	remove := []Step{{Delete: Strings{"world"}}}
	for name, tc := range map[string]struct {
		action     Action
		want, skip bool
	}{
		"command":            {Action{Run: []Step{{Console: "save"}}}, false, false},
		"settings":           {Action{Restart: true}, false, false},
		"delete":             {Action{Run: remove}, true, false},
		"offline":            {Action{Offline: true}, true, false},
		"optional":           {Action{Run: remove, Backup: BackupOptional}, true, false},
		"none, also offline": {Action{Offline: true, Run: remove, Backup: BackupNone}, false, false},
	} {
		if tc.action.NeedsBackup(false) != tc.want || tc.action.NeedsBackup(true) != tc.skip {
			t.Errorf("%s: %v, skipped %v", name, tc.action.NeedsBackup(false), tc.action.NeedsBackup(true))
		}
	}
}
