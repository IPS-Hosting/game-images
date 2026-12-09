package schema

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

// TestCatalog validates every definition in the repository like the CI does: JSON schema,
// strict parse with semantic checks, and short == directory name.
func TestCatalog(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "games", "*", "game.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no catalog in this checkout")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSchema(data); err != nil {
			t.Errorf("%s: schema: %v", file, err)
		}
		definition, err := cartridge.Parse(data)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		if dir := filepath.Base(filepath.Dir(file)); definition.Short != dir {
			t.Errorf("%s: short %q != directory %q", file, definition.Short, dir)
		}
	}
}

const valid = `
apiVersion: 1
short: test
name: Test
run:
  image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000
  tmpfs: [/tmp]
  exec:
    - ./server
    - arg: -x
      when: { all: [{ setting: a, truthy: true }, { not: { setting: a, in: ['2'] } }] }
ports:
  - { identifier: game, protocol: UDP, default: 27015 }
query: { protocol: http, port: game, path: /status }
settings:
  - { key: a, name: A, type: NUMBER, default: '1', validation: { min: 0, integer: true }, category: gameplay }
config:
  - { path: a.xml, format: xml, values: { 'Root.A@x': '1' } }
`

// TestSchemaAndParseAgree checks documents that both validators must accept or reject.
func TestSchemaAndParseAgree(t *testing.T) {
	cases := map[string]bool{
		valid:                      true,
		valid + "futureField: 1\n": false,
		valid + "protectedFiles: [{ path: /server, readOnly: true }]\n":                                                                                                         false,
		strings.Replace(valid, "path: /status", "path: /status, url: 'http://x'", 1):                                                                                            false,
		strings.Replace(valid, "{ setting: a, truthy: true }", "{ setting: a, truthy: true, equals: '1' }", 1):                                                                  false,
		strings.Replace(valid, "{ setting: a, truthy: true }", "'{{ .Setting \"a\" }}'", 1):                                                                                     false,
		strings.Replace(valid, "category: gameplay", "category: Allgemein", 1):                                                                                                  false,
		strings.Replace(valid, "image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000", "image: '{{ .Setting \"a\" }}'", 1): false,
		strings.Replace(valid, "format: xml", "format: template", 1):                                                                                                            false,
		strings.Replace(valid, "default: 27015 }", "default: 27015 }\n  - { identifier: map, protocol: TCP, default: 8100, appProtocol: http }", 1):                             true,
		strings.Replace(valid, "default: 27015 }", "default: 27015 }\n  - { identifier: map, protocol: UDP, default: 8100, appProtocol: http }", 1):                             true,
		strings.Replace(valid, "default: 27015 }", "default: 27015 }\n  - { identifier: map, protocol: TCP, default: 8100, appProtocol: mumble }", 1):                           true,
		strings.Replace(valid, "default: 27015 }", "default: 27015 }\n  - { identifier: map, protocol: TCP, default: 8100, appProtocol: HTTP }", 1):                             false,
		strings.Replace(valid, "default: 27015 }", "default: 27015 }\n  - { identifier: extra_map, protocol: TCP, default: 8100 }", 1):                                          false,
		strings.Replace(valid, "default: 27015 }", "default: 27015, connect: true }", 1):                                                                                        true,
		strings.Replace(valid, "default: 27015 }", "default: 27015, connect: 'yes' }", 1):                                                                                       false,
	}
	for doc, ok := range cases {
		schemaErr := ValidateSchema([]byte(doc))
		_, parseErr := cartridge.Parse([]byte(doc))
		if (schemaErr == nil) != ok || (parseErr == nil) != ok {
			t.Errorf("want ok=%v, schema: %v, parse: %v\n%s", ok, schemaErr, parseErr, doc)
		}
	}
}

// TestVocabulariesMatchGo keeps the schema enums in sync with the Go tables.
func TestVocabulariesMatchGo(t *testing.T) {
	var document struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(JSON(), &document); err != nil {
		t.Fatal(err)
	}
	var categories []string
	for _, category := range cartridge.Categories {
		categories = append(categories, category.ID)
	}
	if got := document.Defs["category"].Enum; !slices.Equal(got, categories) {
		t.Errorf("schema categories %v != Go %v", got, categories)
	}
	if got := document.Defs["tag"].Enum; !slices.Equal(got, cartridge.Tags) {
		t.Errorf("schema tags %v != Go %v", got, cartridge.Tags)
	}
}

const mutationBase = `
apiVersion: 1
short: test
name: Test
steamAppId: 5
requirements: { minRam: 1024, minCpuThreads: 2 }
run:
  image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000
  machineId: true
  tmpfs: [/tmp]
  env: { LD_LIBRARY_PATH: ./lib, MODE: '{{ .Setting "a" }}' }
  exec:
    - ./server
    - arg: -x
      when: { setting: a, in: ['1'] }
install:
  - { kind: steamcmd, appId: 5 }
  - { kind: script, shell: 'true', env: { A: b } }
ports:
  - { identifier: game, protocol: UDP, default: 27015, group: 1 }
query: { protocol: http, port: game, path: /status }
settings:
  - { key: a, name: A, type: NUMBER, default: '1', category: gameplay }
`

// TestSchemaAndParseAgreeOnMutations applies one mutation per schema constraint to a valid
// document; the schema and Parse must both reject it (or both accept it).
func TestSchemaAndParseAgreeOnMutations(t *testing.T) {
	many := "[" + strings.Repeat("'1', ", 64) + "'1']"
	// envVars returns n more flow-map entries (V0: x, V1: x, …) after the existing ones.
	envVars := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, ", V%d: x", i)
		}
		return b.String()
	}
	cases := []struct {
		old, new string
		ok       bool
	}{
		{"", "", true},
		{"default: '1', category", "default: 1, category", false},
		{"path: /status }", "path: /status, query: {} }", false},
		{"path: /status }", "path: '/st{a}' }", false},
		{"minRam: 1024", "minRam: 1", false},
		{"minCpuThreads: 2", "minCpuThreads: -1", false},
		{"minCpuThreads: 2", "minCpuThreads: 0", false},
		{"steamAppId: 5", "steamAppId: -5", false},
		{"group: 1", "group: 9999", false},
		{"default: 27015, group", "default: 70000, group", false},
		{"default: 27015, group", "default: 22, group", false},
		{"default: 27015, group", "default: 27015, appProtocol: '', group", false},
		{"  machineId: true\n", "  machineId: true\n  dataPath: /etc\n", false},
		{"  machineId: true\n", "  machineId: true\n  dataPath: /srv/game\n", true},
		{"tmpfs: [/tmp]", "tmpfs: [/usr]", false},
		{"machineId: true", "machineId: yes", false},
		{"machineId: true", "machineId: 'true'", false},
		{"when: { setting: a, in: ['1'] }", "when: null", false},
		{"in: ['1']", "in: " + many, false},
		{"in: ['1']", "in: []", false},
		{"{ kind: steamcmd, appId: 5 }", "{ kind: steamcmd, appId: 5, env: { A: b } }", false},
		{"{ kind: steamcmd, appId: 5 }", "{ kind: steamcmd, appId: '5' }", false},
		{"LD_LIBRARY_PATH: ./lib", "LD_LIBRARY_PATH: '{{ .Setting \"a\" }}'", false},
		{"arg: -x", "arg: ''", false},
		{"- ./server", "- ''", true},
		{"name: Test", "name: ' '", false},
		{"name: Test", "name: { de: Test, en: ' ' }", false},
		{"name: Test", "name: ''", false},
		{"name: A,", "name: 1,", false},
		{"tmpfs: [/tmp]", "tmpfs: [/tmp, /tmp]", false},
		{"tmpfs: [/tmp]", "tmpfs: tmp", false},
		{"image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000", "image: 7", false},
		{"image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000", "image: ipshosting/runtime-test:v1", false},
		{"apiVersion: 1", "apiVersion: '1'", false},
		{"protocol: UDP", "protocol: udp", false},
		{"type: NUMBER", "type: FLOAT", false},
		{"key: a,", "key: 1a,", false},
		{"shell: 'true'", "shell: ''", false},
		{"{ kind: steamcmd, appId: 5 }", "{ kind: download, url: 'https://x/y' }", false},
		{"{ kind: steamcmd, appId: 5 }", "{ kind: download, url: 'https://x/y', checksum: '' }", false},
		{"MODE:", "LD_PRELOAD: x, MODE:", true},
		// run.env and the env of script stages hold at most 128 variables (2 are in run.env already).
		{"MODE: '{{ .Setting \"a\" }}'", "MODE: '{{ .Setting \"a\" }}'" + envVars(63), true},
		{"MODE: '{{ .Setting \"a\" }}'", "MODE: '{{ .Setting \"a\" }}'" + envVars(126), true},
		{"MODE: '{{ .Setting \"a\" }}'", "MODE: '{{ .Setting \"a\" }}'" + envVars(127), false},
		{"env: { A: b }", "env: { A: b" + envVars(64) + " }", true},
		{"env: { A: b }", "env: { A: b" + envVars(127) + " }", true},
		{"env: { A: b }", "env: { A: b" + envVars(128) + " }", false},
	}
	for _, c := range cases {
		doc := strings.Replace(mutationBase, c.old, c.new, 1)
		if c.old != "" && doc == mutationBase {
			t.Fatalf("mutation %q does not apply", c.old)
		}
		schemaErr := ValidateSchema([]byte(doc))
		_, parseErr := cartridge.Parse([]byte(doc))
		if (schemaErr == nil) != c.ok || (parseErr == nil) != c.ok {
			t.Errorf("%q -> %q: want ok=%v, schema: %v, parse: %v", c.old, c.new, c.ok, schemaErr, parseErr)
		}
	}
}

func TestConfigSchemaJSONSchema(t *testing.T) {
	valid := "apiVersion: 1\npath: server.properties\nformat: properties\nname: server.properties\ncategories:\n  - name: { de: Allgemein, en: General }\n    fields:\n" +
		"      - { key: motd, name: MOTD, type: STRING, default: 'A Minecraft Server' }\n      - { key: difficulty, name: { de: Schwierigkeit, en: Difficulty }, type: STRINGENUM, values: [{ value: easy }] }\n"
	if err := ValidateConfigSchema([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	// The JSON schema and cartridge.ParseConfigSchema must agree on these documents.
	for name, change := range map[string][2]string{
		"version":       {"apiVersion: 1", "apiVersion: 2"},
		"absolute path": {"path: server.properties", "path: /server.properties"},
		"parent path":   {"path: server.properties", "path: a/../b"},
		"private path":  {"path: server.properties", "path: .cartridge/x"},
		"glob":          {"path: server.properties", "path: 'cfg/*.cfg'"},
		"format":        {"format: properties", "format: toml"},
		"unknown field": {"name: server.properties", "name: server.properties\nengine: 2"},
		"text":          {"{ de: Allgemein, en: General }", "{ de: Allgemein }"},
		"key":           {"key: motd", "key: 'mo td'"},
		"type":          {"type: STRING,", "type: STRINGLIST,"},
		"enum values":   {", values: [{ value: easy }]", ""},
		"plain values":  {"type: STRING, default: 'A Minecraft Server'", "type: STRING, values: [{ value: a }]"},
		"no fields":     {"      - { key: motd, name: MOTD, type: STRING, default: 'A Minecraft Server' }\n      - { key: difficulty, name: { de: Schwierigkeit, en: Difficulty }, type: STRINGENUM, values: [{ value: easy }] }\n", " []\n"},
	} {
		doc := strings.Replace(valid, change[0], change[1], 1)
		if doc == valid {
			t.Fatalf("%s: nothing replaced", name)
		}
		if err := ValidateConfigSchema([]byte(doc)); err == nil {
			t.Errorf("%s: accepted by the JSON schema", name)
		}
		if _, err := cartridge.ParseConfigSchema([]byte(doc)); err == nil {
			t.Errorf("%s: accepted by ParseConfigSchema", name)
		}
	}
}

func TestValidateModCatalogs(t *testing.T) {
	data, err := os.ReadFile("../../games/minecraft/mod-catalogs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateModCatalogs(data); err != nil {
		t.Fatalf("games/minecraft/mod-catalogs.yaml: %v", err)
	}
	data, err = os.ReadFile("../../games/sbox/mod-catalogs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateModCatalogs(data); err != nil {
		t.Fatalf("games/sbox/mod-catalogs.yaml: %v", err)
	}
	for name, doc := range map[string]string{
		"sbox map as mod":           "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: mod, source: sbox, sbox: { type: map }, install: { project: { setting: p, value: slug } } }\n",
		"sbox without options":      "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: map, source: sbox, install: { project: { setting: p, value: slug } } }\n",
		"curseforge game":           "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: game, source: curseforge, curseforge: { gameId: 1, classId: 2 }, install: { project: { setting: p, value: id } } }\n",
		"options of another source": "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: modpack, source: ftb, curseforge: { gameId: 1 }, install: { settings: { t: x }, project: { setting: p, value: id } } }\n",
		"ftb mods":                  "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: mod, source: ftb, ftb: {}, install: { settings: { t: x }, project: { setting: p, value: id } } }\n",
		"no install settings":       "apiVersion: 1\ncatalogs:\n  - { id: a, name: A, kind: modpack, source: ftb, ftb: {}, install: { settings: {}, project: { setting: p, value: id } } }\n",
	} {
		if err := ValidateModCatalogs([]byte(doc)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
