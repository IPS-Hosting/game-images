package consolecommands

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const consoleCommandList = `include: [source-engine]
commands:
  - name: op
    args: <Spieler>
    description: Gibt einem Spieler Operator-Rechte.
    category: Moderation
  - name: whitelist add
    args: <Spieler>
    description: Setzt einen Spieler auf die Whitelist.
  - name: tell
    args: <Spieler> <Nachricht>
    description: Schickt einem Spieler eine private Nachricht.
    aliases: [msg, w]
    category: Chat
`

func TestParse(t *testing.T) {
	list, err := Parse([]byte(consoleCommandList))
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Include) != 1 || len(list.Commands) != 3 || list.Commands[2].Aliases[1] != "w" {
		t.Fatalf("unexpected list: %+v", list)
	}
	long := strings.Repeat("x", MaxDescription+1)
	for name, c := range map[string]struct{ doc, want string }{
		"empty":               {`{}`, "needs commands or include"},
		"not a mapping":       {`[]`, "must be a YAML mapping"},
		"unknown field":       {consoleCommandList + "extra: 1\n", "field extra not found"},
		"unknown entry field": {strings.Replace(consoleCommandList, "category: Chat", "category: Chat\n    run: true", 1), "field run not found"},
		"number name":         {"commands: [{ name: 1, description: x }]", "/commands/0/name: must be a string"},
		"no description":      {"commands: [{ name: op }]", "/commands/0/description: required"},
		"blank description":   {"commands: [{ name: op, description: ' ' }]", "/commands/0/description: must be 1 to 256"},
		"long description":    {"commands: [{ name: op, description: " + long + " }]", "/commands/0/description: must be 1 to 256"},
		"newline":             {"commands: [{ name: op, description: \"a\\nb\" }]", "/commands/0/description: must be 1 to 256"},
		"long args":           {"commands: [{ name: op, args: " + strings.Repeat("a", 129) + ", description: x }]", "/commands/0/args: must be 1 to 128"},
		"empty name":          {"commands: [{ name: '', description: x }]", "/commands/0/name: must be 1 to 64"},
		"double blank":        {"commands: [{ name: 'whitelist  add', description: x }]", "/commands/0/name: must be 1 to 64"},
		"slash":               {"commands: [{ name: /op, description: x }]", "/commands/0/name: must be 1 to 64"},
		"long name":           {"commands: [{ name: " + strings.Repeat("a", 65) + ", description: x }]", "/commands/0/name: must be 1 to 64"},
		"bad alias":           {"commands: [{ name: op, aliases: ['a b '], description: x }]", "/commands/0/aliases/0: must be 1 to 64"},
		"many aliases":        {"commands: [{ name: op, aliases: [a, b, c, d, e, f, g, h, i], description: x }]", "/commands/0/aliases: at most 8"},
		"category":            {"commands: [{ name: op, description: x, category: Players }]", "/commands/0/category: must be one of"},
		"duplicate":           {"commands: [{ name: op, description: x }, { name: OP, description: y }]", "/commands/1: OP is already the name or an alias of op"},
		"alias duplicate":     {"commands: [{ name: tell, aliases: [msg], description: x }, { name: msg, description: y }]", "/commands/1: msg is already the name or an alias of tell"},
		"bad include":         {"include: [Source]", "/include/0: must be the name of a shared catalog"},
		"duplicate include":   {"include: [a, a]", "/include/1: duplicate catalog a"},
		"many includes":       {"include: [a, b, c, d, e, f, g, h, i]", "/include: at most 8"},
		"two documents":       {consoleCommandList + "---\n{}\n", "single YAML document"},
	} {
		_, err := Parse([]byte(c.doc))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got %v", name, c.want, err)
		}
	}
	var many strings.Builder
	many.WriteString("commands:\n")
	for i := range MaxCommands + 1 {
		fmt.Fprintf(&many, "  - { name: c%d, description: x }\n", i)
	}
	if _, err := Parse([]byte(many.String())); err == nil || !strings.Contains(err.Error(), "at most 500 commands") {
		t.Errorf("501 commands: %v", err)
	}
}

func TestResolve(t *testing.T) {
	game, err := Parse([]byte(`include: [source-engine, extra]
commands:
  - { name: kick, args: <Spielername>, description: Eigene Beschreibung. }
  - { name: mp_warmup_end, description: Beendet die Aufwärmphase. }
`))
	if err != nil {
		t.Fatal(err)
	}
	catalog := func(doc string) *List {
		list, err := Parse([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	catalogs := map[string]*List{
		"source-engine": catalog(`commands:
  - { name: status, description: Zeigt den Status. }
  - { name: KICK, description: Wirft einen Spieler. }
`),
		"extra": catalog(`commands: [{ name: say, args: <Nachricht>, description: Schreibt in den Chat. }]`),
	}
	commands, err := Resolve(game, catalogs)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, command := range commands {
		names = append(names, command.Name)
	}
	// The commands of the game first; the own kick replaces the included KICK.
	if got := strings.Join(names, ","); got != "kick,mp_warmup_end,status,say" || commands[0].Description != "Eigene Beschreibung." {
		t.Fatalf("resolved %s: %+v", got, commands)
	}

	for name, c := range map[string]struct {
		game     string
		catalogs map[string]*List
		want     string
	}{
		"unknown include": {"include: [nope]", catalogs, "/include/0: unknown catalog nope"},
		"nested include":  {"include: [a]", map[string]*List{"a": {Include: []string{"b"}}}, "catalog a must not include other catalogs"},
		"two catalogs": {"include: [a, b]", map[string]*List{
			"a": catalog("commands: [{ name: status, description: x }]"),
			"b": catalog("commands: [{ name: Status, description: y }]"),
		}, "/include/1: Status of Status in catalog b is already a name or an alias of status in catalog a; a command of the game named Status replaces both"},
		"alias of another catalog": {"include: [a, b]", map[string]*List{
			"a": catalog("commands: [{ name: tell, aliases: [msg], description: x }]"),
			"b": catalog("commands: [{ name: whisper, aliases: [MSG], description: y }]"),
		}, "/include/1: MSG of whisper in catalog b is already a name or an alias of tell in catalog a"},
		"within a catalog": {"include: [a]", map[string]*List{
			"a": {Commands: []Command{{Name: "status", Description: "x"}, {Name: "info", Aliases: []string{"STATUS"}, Description: "y"}}},
		}, "/include/0: STATUS of info in catalog a is already a name or an alias of status in catalog a"},
		"other command of the game": {"include: [a, b]\ncommands: [{ name: kick, description: x }]", map[string]*List{
			"a": catalog("commands: [{ name: kick, description: x }, { name: status, description: x }]"),
			"b": catalog("commands: [{ name: status, description: y }]"),
		}, "/include/1: status of status in catalog b is already a name or an alias of status in catalog a"},
	} {
		_, err := Resolve(catalog(c.game), c.catalogs)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got %v", name, c.want, err)
		}
	}

	// A game command replaces every included command that shares a name or an alias with it.
	for name, c := range map[string]struct {
		game     string
		catalogs map[string]*List
		want     string
	}{
		"name is an included alias": {"include: [a]\ncommands: [{ name: MSG, description: eigen }]", map[string]*List{
			"a": catalog("commands: [{ name: tell, aliases: [msg, w], description: x }, { name: say, description: y }]"),
		}, "MSG,say"},
		"alias is an included name": {"include: [a]\ncommands: [{ name: tell, aliases: [msg], description: eigen }]", map[string]*List{
			"a": catalog("commands: [{ name: msg, description: x }, { name: say, description: y }]"),
		}, "tell,say"},
		"alias is an included alias": {"include: [a]\ncommands: [{ name: whisper, aliases: [w], description: eigen }]", map[string]*List{
			"a": catalog("commands: [{ name: tell, aliases: [msg, W], description: x }]"),
		}, "whisper"},
		"resolves a conflict of two catalogs": {"include: [a, b]\ncommands: [{ name: status, description: eigen }]", map[string]*List{
			"a": catalog("commands: [{ name: status, description: x }, { name: say, description: x }]"),
			"b": catalog("commands: [{ name: info, aliases: [Status], description: y }]"),
		}, "status,say"},
		"replaces two commands": {"include: [a]\ncommands: [{ name: tell, aliases: [w], description: eigen }]", map[string]*List{
			"a": catalog("commands: [{ name: tell, description: x }, { name: whisper, aliases: [w], description: y }]"),
		}, "tell"},
	} {
		commands, err := Resolve(catalog(c.game), c.catalogs)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var names []string
		for _, command := range commands {
			names = append(names, command.Name)
		}
		if got := strings.Join(names, ","); got != c.want || commands[0].Description != "eigen" {
			t.Errorf("%s: want %s, got %s: %+v", name, c.want, got, commands)
		}
	}

	// At most MaxCommands after the includes.
	var own, shared strings.Builder
	own.WriteString("include: [big]\ncommands:\n")
	shared.WriteString("commands:\n")
	for i := range MaxCommands / 2 {
		fmt.Fprintf(&own, "  - { name: a%d, description: x }\n", i)
		fmt.Fprintf(&shared, "  - { name: b%d, description: x }\n", i)
	}
	fmt.Fprintf(&shared, "  - { name: b%d, description: x }\n", MaxCommands)
	if _, err := Resolve(catalog(own.String()), map[string]*List{"big": catalog(shared.String())}); err == nil || !strings.Contains(err.Error(), "501 commands with the includes, at most 500") {
		t.Errorf("501 commands: %v", err)
	}
}

func TestMarshal(t *testing.T) {
	data := Marshal([]Command{{Name: "op", Args: "<Spieler>", Description: "Gibt Rechte.", Aliases: []string{"x"}, Category: "Moderation"}})
	want := `{
  "apiVersion": 1,
  "consoleCommands": [
    {
      "name": "op",
      "args": "<Spieler>",
      "description": "Gibt Rechte.",
      "aliases": [
        "x"
      ],
      "category": "Moderation"
    }
  ]
}
`
	if string(data) != want {
		t.Fatalf("got\n%s", data)
	}
	var empty Document
	if err := json.Unmarshal(Marshal(nil), &empty); err != nil || empty.ConsoleCommands == nil {
		t.Fatalf("nil list must be an empty array: %v", err)
	}
}

func TestValidateJSON(t *testing.T) {
	valid := string(Marshal([]Command{
		{Name: "whitelist add", Args: "<Spieler>", Description: "Setzt einen Spieler auf die Whitelist.", Aliases: []string{"wl add"}, Category: "Moderation"},
		{Name: "status", Description: "Zeigt den Status."},
	}))
	if err := ValidateJSON([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	if err := ValidateJSON(Marshal(nil)); err != nil {
		t.Fatal(err)
	}
	// The JSON schema rejects what Parse and Resolve never produce.
	for name, doc := range map[string]string{
		"not JSON":      "commands: []",
		"apiVersion":    strings.Replace(valid, `"apiVersion": 1`, `"apiVersion": 2`, 1),
		"include":       strings.Replace(valid, `"apiVersion": 1`, `"apiVersion": 1, "include": ["x"]`, 1),
		"unknown field": strings.Replace(valid, `"name": "status"`, `"name": "status", "run": true`, 1),
		"description":   strings.Replace(valid, `"description": "Zeigt den Status."`, `"description": ""`, 1),
		"name":          strings.Replace(valid, `"name": "status"`, `"name": "sta  tus"`, 1),
		"blank":         strings.Replace(valid, `"args": "<Spieler>"`, `"args": " <Spieler>"`, 1),
		"control":       strings.Replace(valid, `"args": "<Spieler>"`, `"args": "<Spieler>\n"`, 1),
		"category":      strings.Replace(valid, `"Moderation"`, `"Players"`, 1),
		"long":          strings.Replace(valid, `"Zeigt den Status."`, `"`+strings.Repeat("x", MaxDescription+1)+`"`, 1),
	} {
		if err := ValidateJSON([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
