package cartridge

import (
	"strings"
	"testing"
)

const modCatalogGame = `
apiVersion: 1
short: testgame
name: Test
ports:
  - { identifier: game, protocol: UDP, default: 2456 }
settings:
  - key: type
    name: Type
    type: STRINGENUM
    default: Vanilla
    values: [{ value: Vanilla, label: Vanilla }, { value: Pack, label: Pack }, { value: Other, label: Other }]
  - { key: pack, name: Pack, type: STRING }
  - { key: packId, name: Pack ID, type: NUMBER }
  - { key: packVersion, name: Pack version, type: NUMBER }
  - { key: gameVersion, name: Game version, type: STRING }
  - { key: gameVersion2, name: Game version 2, type: STRING }
  - { key: packFiles, name: Pack files, type: STRINGLIST }
  - { key: otherFiles, name: Other files, type: STRINGLIST }
  - { key: key, name: Key, type: HIDDENSTRING }
mods:
  - { provider: curseforge, settings: [packFiles], dir: packs, curseforge: { gameId: 432 } }
`

const validModCatalogs = `
apiVersion: 1
catalogs:
  - id: cf-packs
    name: CurseForge
    kind: modpack
    source: curseforge
    curseforge: { gameId: 432, classId: 4471 }
    install:
      settings: { type: Pack }
      project: { setting: pack, value: slug }
      version: { setting: packVersion }
      gameVersion: { setting: gameVersion }
      apiKey: { setting: key }
      serverPack: { setting: packFiles }
    uninstall:
      settings: { type: Vanilla }
      gameVersion: { setting: gameVersion2 }
  - id: ftb-packs
    name: { de: Feed the Beast, en: Feed the Beast }
    kind: modpack
    source: ftb
    ftb: {}
    install:
      settings: { type: Other }
      project: { setting: packId, value: id }
`

func checkModCatalogsDoc(t *testing.T, doc string) []Error {
	t.Helper()
	catalogs, err := ParseModCatalogs([]byte(doc))
	if err != nil {
		return err.(*ValidationError).Errors
	}
	return CheckModCatalogs(catalogs, withRunDefinition(t))
}

func withRunDefinition(t *testing.T) *Definition {
	t.Helper()
	return mustParse(t, withRun(modCatalogGame, "  exec: [./server]\n"))
}

func TestModCatalogsValid(t *testing.T) {
	if errs := checkModCatalogsDoc(t, validModCatalogs); len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}

const sboxCatalogGame = `
apiVersion: 1
short: testgame
name: Test
ports:
  - { identifier: game, protocol: UDP, default: 27015 }
settings:
  - { key: game, name: Game, type: STRING, default: facepunch.sandbox, validation: { required: true } }
  - { key: map, name: Map, type: STRING }
`

const validSboxCatalogs = `
apiVersion: 1
catalogs:
  - id: games
    name: Games
    kind: game
    source: sbox
    sbox: { type: game }
    install:
      project: { setting: game, value: slug }
    uninstall:
      settings: { game: facepunch.sandbox }
  - id: maps
    name: Maps
    kind: map
    source: sbox
    sbox: { type: map }
    install:
      project: { setting: map, value: slug }
`

func checkSboxCatalogsDoc(t *testing.T, doc string) string {
	t.Helper()
	catalogs, err := ParseModCatalogs([]byte(doc))
	var errs []Error
	if err != nil {
		errs = err.(*ValidationError).Errors
	} else {
		errs = CheckModCatalogs(catalogs, mustParse(t, withRun(sboxCatalogGame, "  exec: [./sbox-server]\n")))
	}
	text := ""
	for _, err := range errs {
		text += err.Path + ": " + err.Message + "\n"
	}
	return text
}

// s&box catalogs have no install settings: a game and a map are installed at the same time, each in its own setting.
func TestModCatalogsSbox(t *testing.T) {
	if text := checkSboxCatalogsDoc(t, validSboxCatalogs); text != "" {
		t.Fatalf("unexpected errors:\n%s", text)
	}
	cases := []struct {
		name, from, to, want string
	}{
		{"kind is not the package type", "kind: map\n", "kind: game\n", "must be the package type of the catalog (map)"},
		{"unknown package type", "sbox: { type: map }", "sbox: { type: model }", "must be one of game, map"},
		{"sbox mods", "kind: map\n", "kind: mod\n", "must be the package type"},
		{"games of curseforge", "    source: sbox\n    sbox: { type: map }\n", "    source: curseforge\n    curseforge: { gameId: 1, classId: 2 }\n", "games and maps are packages of sbox.game"},
		{"ids", "{ setting: map, value: slug }", "{ setting: map, value: id }", "installed by their ident"},
		{"versions", "      project: { setting: map, value: slug }\n", "      project: { setting: map, value: slug }\n      version: { setting: game }\n", "newest revision"},
		{"shared project setting", "{ setting: map, value: slug }", "{ setting: game, value: slug }", "needs a project setting of its own"},
		{"options without sbox", "    sbox: { type: game }\n", "", "is required for source sbox"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := strings.Replace(validSboxCatalogs, c.from, c.to, 1)
			if doc == validSboxCatalogs {
				t.Fatalf("replacement %q not found", c.from)
			}
			if text := checkSboxCatalogsDoc(t, doc); !strings.Contains(text, c.want) {
				t.Fatalf("want an error with %q, got:\n%s", c.want, text)
			}
		})
	}
}

func TestModCatalogsErrors(t *testing.T) {
	cases := []struct {
		name, from, to, want string
	}{
		{"unknown setting", "{ setting: pack, value: slug }", "{ setting: missing, value: slug }", "missing is not a setting"},
		{"invalid literal value", "settings: { type: Pack }", "settings: { type: Nope }", "/install/settings/type"},
		{"same install settings", "settings: { type: Other }", "settings: { type: Pack }", "could not be told apart"},
		{"install settings part of another", "settings: { type: Other }", "settings: { type: Pack, key: x }", "part of those of catalog ftb-packs"},
		{"one setting in two roles", "version: { setting: packVersion }", "version: { setting: pack }", "already the setting of project"},
		{"api key not hidden", "apiKey: { setting: key }", "apiKey: { setting: pack }", "must be of type HIDDENSTRING"},
		{"game version not a string", "gameVersion: { setting: gameVersion }", "gameVersion: { setting: packVersion }", "must be of type STRING"},
		{"slug into a number", "{ setting: pack, value: slug }", "{ setting: packId, value: slug }", "must be of type STRING"},
		{"ftb has no slug", "{ setting: packId, value: id }", "{ setting: pack, value: slug }", "FTB modpacks have no slug"},
		{"options of another source", "    ftb: {}\n", "    modrinth: { projectType: modpack }\n", "is required for source ftb"},
		{"ftb mods", "    kind: modpack\n    source: ftb", "    kind: mod\n    source: ftb", "FTB has modpacks only"},
		{"key only for curseforge", "      project: { setting: packId, value: id }\n", "      project: { setting: packId, value: id }\n      apiKey: { setting: key }\n", "only CurseForge needs a key"},
		{"duplicate id", "id: ftb-packs", "id: cf-packs", "used twice"},
		{"curseforge without class", "{ gameId: 432, classId: 4471 }", "{ gameId: 432 }", "exactly one of classId"},
		{"curseforge with class and all classes", "{ gameId: 432, classId: 4471 }", "{ gameId: 432, classId: 4471, allClasses: true }", "exactly one of classId"},
		{"uninstall game version not a string", "gameVersion: { setting: gameVersion2 }", "gameVersion: { setting: packVersion }", "must be of type STRING"},
		{"uninstall game version without install game version", "      gameVersion: { setting: gameVersion }\n", "", "needs install.gameVersion"},
		{"uninstall game version also literal", "gameVersion: { setting: gameVersion2 }", "gameVersion: { setting: type }", "already a setting of uninstall.settings"},
		{"server pack outside a mods entry", "serverPack: { setting: packFiles }", "serverPack: { setting: otherFiles }", "must be a setting of a curseforge mods entry"},
		{"server pack not a list", "serverPack: { setting: packFiles }", "serverPack: { setting: pack }", "must be of type STRINGLIST"},
		{"server pack of ftb", "      project: { setting: packId, value: id }\n", "      project: { setting: packId, value: id }\n      serverPack: { setting: packFiles }\n", "only CurseForge modpacks have server packs"},
		{"unknown field", "kind: modpack\n    source: curseforge", "kind: modpack\n    extra: 1\n    source: curseforge", "extra"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := strings.Replace(validModCatalogs, c.from, c.to, 1)
			if doc == validModCatalogs {
				t.Fatalf("replacement %q not found", c.from)
			}
			errs := checkModCatalogsDoc(t, doc)
			text := ""
			for _, err := range errs {
				text += err.Path + ": " + err.Message + "\n"
			}
			if !strings.Contains(text, c.want) {
				t.Fatalf("want an error with %q, got:\n%s", c.want, text)
			}
		})
	}
}

const validModListCatalogs = `
apiVersion: 1
catalogs:
  - id: cf-mods
    name: CurseForge
    kind: mod
    source: curseforge
    curseforge: { gameId: 432, allClasses: true }
    install:
      list: { setting: packFiles }
`

func TestModListCatalogs(t *testing.T) {
	if errs := checkModCatalogsDoc(t, validModListCatalogs); len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for name, c := range map[string]struct{ from, to, want string }{
		"list outside a mods entry":  {"list: { setting: packFiles }", "list: { setting: otherFiles }", "must be a setting of a curseforge mods entry"},
		"mod catalog with a project": {"      list: { setting: packFiles }\n", "      list: { setting: packFiles }\n      project: { setting: pack, value: slug }\n", "mod catalogs only have install.list"},
		"mod catalog without list":   {"      list: { setting: packFiles }\n", "      settings: { type: Pack }\n", "install into a list setting"},
		"mod catalog of modrinth":    {"    source: curseforge\n    curseforge: { gameId: 432, allClasses: true }", "    source: modrinth\n    modrinth: { projectType: mod }", "CurseForge only"},
	} {
		t.Run(name, func(t *testing.T) {
			doc := strings.Replace(validModListCatalogs, c.from, c.to, 1)
			if doc == validModListCatalogs {
				t.Fatalf("replacement %q not found", c.from)
			}
			text := ""
			for _, err := range checkModCatalogsDoc(t, doc) {
				text += err.Path + ": " + err.Message + "\n"
			}
			if !strings.Contains(text, c.want) {
				t.Fatalf("want an error with %q, got:\n%s", c.want, text)
			}
		})
	}
}
