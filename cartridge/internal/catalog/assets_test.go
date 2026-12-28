package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ips-hosting/game-images/cartridge"
)

// lossy returns the header of a lossy WebP file with the given size.
func lossy(width int, height int, size int) []byte {
	data := make([]byte, max(size, 30))
	copy(data, "RIFF\x00\x00\x00\x00WEBPVP8 \x00\x00\x00\x00\x00\x00\x00\x9d\x01\x2a")
	data[26], data[27] = byte(width), byte(width>>8)
	data[28], data[29] = byte(height), byte(height>>8)
	return data
}

func TestCheckCover(t *testing.T) {
	dir := t.TempDir()
	if err := CheckCover(dir); err != nil {
		t.Fatalf("a game without a cover is fine: %v", err)
	}
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, CoverFile), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(lossy(600, 900, 1000))
	if err := CheckCover(dir); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"not a WebP":   []byte(strings.Repeat("\xff\xd8\xff\xe0 JFIF", 10)),
		"every side":   lossy(200, 900, 1000),
		"every side ":  lossy(600, 4000, 1000),
		"at most":      lossy(600, 900, MaxCoverSize+1),
		"not a WebP  ": []byte("RIFF"),
	} {
		write(data)
		if err := CheckCover(dir); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Lossless and extended headers.
	lossless := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00\x2f"), 0, 0, 0, 0)
	bits := uint32(600-1) | uint32(900-1)<<14
	lossless[21], lossless[22], lossless[23], lossless[24] = byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24)
	write(append(lossless, make([]byte, 16)...))
	if err := CheckCover(dir); err != nil {
		t.Errorf("lossless: %v", err)
	}
	extended := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x00\x00\x00\x00\x00\x00\x00\x00"), byte(599&0xff), byte(599>>8), 0, byte(899&0xff), byte(899>>8), 0)
	write(append(extended, make([]byte, 16)...))
	if err := CheckCover(dir); err != nil {
		t.Errorf("extended: %v", err)
	}
}

func TestCheckCoverCredit(t *testing.T) {
	games := t.TempDir()
	dir := filepath.Join(games, "valheim")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckCoverCredit(dir); err != nil {
		t.Fatalf("a game without a cover needs no row: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, CoverFile), lossy(600, 900, 1000), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckCoverCredit(dir); err == nil || !strings.Contains(err.Error(), "needs a row") {
		t.Fatalf("no %s: %v", CoverCreditsFile, err)
	}
	credits := func(table string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(games, CoverCreditsFile), []byte(table), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	credits("| Short | Game |\n|---|---|\n| valheimplus | x |\n| rust | Rust |\n")
	if err := CheckCoverCredit(dir); err == nil || !strings.Contains(err.Error(), "| valheim |") {
		t.Fatalf("row of another game: %v", err)
	}
	credits("| Short | Game |\n|---|---|\n| valheim | Valheim | Iron Gate AB | Steam |\n")
	if err := CheckCoverCredit(dir); err != nil {
		t.Fatal(err)
	}
}

func TestInImage(t *testing.T) {
	for rel, want := range map[string]bool{
		"game.yaml": false, "game.yaml.tmpl": false, "files/x.lua": false, "files/a/x.json": false, "README.md": false, "cover.webp": false, "config-schemas/server.properties.schema.yaml": false,
		"console-commands.yaml": false, "console-commands.json": false,
		"Dockerfile": true, "entrypoint.sh": true, "docker/files/x": true,
	} {
		if InImage(rel) != want {
			t.Errorf("%s: want %v", rel, want)
		}
	}
}

const configSchema = `apiVersion: 1
path: server.properties
format: properties
name: server.properties
categories:
  - name: { de: Allgemein, en: General }
    fields:
      - { key: motd, name: MOTD, type: STRING, default: 'A Minecraft Server' }
      - { key: pvp, name: PvP, type: BOOLEAN, default: 'true' }
`

func TestConfigSchemas(t *testing.T) {
	dir := t.TempDir()
	definition := &cartridge.Definition{Settings: []cartridge.Setting{{Key: "motd"}}}
	if schemas, err := ConfigSchemas(dir, definition); err != nil || schemas != nil {
		t.Fatalf("no schemas: %v %v", schemas, err)
	}
	files := filepath.Join(dir, ConfigSchemaDir)
	if err := os.Mkdir(files, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(files, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("server.properties.schema.yaml", configSchema)
	schemas, err := ConfigSchemas(dir, definition)
	if err != nil || len(schemas) != 1 || schemas[0].Categories[0].Fields[1].Key != "pvp" {
		t.Fatalf("schemas %+v %v", schemas, err)
	}
	write("eu-server.properties.schema.yaml", configSchema)
	if _, err := ConfigSchemas(dir, definition); err == nil || !strings.Contains(err.Error(), "already has the schema") {
		t.Fatalf("two schemas of one path: %v", err)
	}
	write("eu-server.properties.schema.yaml", strings.Replace(configSchema, "path: server.properties", "path: ../server.properties", 1))
	if _, err := ConfigSchemas(dir, definition); err == nil {
		t.Fatal("escaping path accepted")
	}
	os.Remove(filepath.Join(files, "eu-server.properties.schema.yaml"))
	// The file is named after the config file it describes.
	for _, name := range []string{"other.schema.yaml", "xserver.properties.schema.yaml"} {
		os.Remove(filepath.Join(files, "server.properties.schema.yaml"))
		write(name, configSchema)
		if _, err := ConfigSchemas(dir, definition); err == nil || !strings.Contains(err.Error(), "must be named") {
			t.Fatalf("%s: %v", name, err)
		}
		os.Remove(filepath.Join(files, name))
	}
	write("server.properties.schema.yaml", configSchema)
	// A file that the definition manages has the format of its config entry.
	managed := &cartridge.Definition{Settings: definition.Settings, Config: []cartridge.ConfigFile{{Path: "server.properties", Format: "kv"}}}
	if _, err := ConfigSchemas(dir, managed); err == nil || !strings.Contains(err.Error(), "format kv") {
		t.Fatalf("format differs from the config entry: %v", err)
	}
	managed.Config[0].Format = "lines"
	write("server.properties.schema.yaml", strings.NewReplacer("format: properties", "format: cfg", "default: 'true'", "default: '1'").Replace(configSchema))
	if _, err := ConfigSchemas(dir, managed); err != nil {
		t.Fatalf("cfg schema of a lines file: %v", err)
	}
	managed.Config[0].Format = "kv"
	if _, err := ConfigSchemas(dir, managed); err == nil {
		t.Fatal("cfg schema of a kv file with = accepted")
	}
	managed.Config[0].Delimiter = " "
	if _, err := ConfigSchemas(dir, managed); err != nil {
		t.Fatalf("cfg schema of a kv file with a blank: %v", err)
	}
	write("server.properties.schema.yaml", configSchema)
	managed.Config[0].Delimiter = ""
	managed.Config[0].Format = "template"
	if _, err := ConfigSchemas(dir, managed); err != nil {
		t.Fatalf("template file: %v", err)
	}
	write("other.properties.schema.yaml", strings.Replace(strings.Replace(configSchema, "path: server.properties", "path: other.properties", 1), "key: motd,", "key: motd, managedBy: pvp,", 1))
	if _, err := ConfigSchemas(dir, definition); err == nil || !strings.Contains(err.Error(), "managedBy pvp") {
		t.Fatalf("managedBy of an unknown setting: %v", err)
	}
	write("other.properties.schema.yaml", strings.Replace(strings.Replace(configSchema, "path: server.properties", "path: other.properties", 1), "key: motd,", "key: motd, managedBy: motd,", 1))
	if schemas, err := ConfigSchemas(dir, definition); err != nil || schemas[0].Categories[0].Fields[0].ManagedBy != "motd" {
		t.Fatalf("managedBy: %v", err)
	}
	os.Remove(filepath.Join(files, "other.properties.schema.yaml"))
	// A key that a config entry writes from a setting names it in managedBy; literal values need nothing.
	written := &cartridge.Definition{Settings: definition.Settings, Config: []cartridge.ConfigFile{{
		Path: "server.properties", Format: "properties",
		Values: map[string]string{"MOTD": `{{ .Setting "motd" }}`, "pvp": "true"},
	}}}
	if _, err := ConfigSchemas(dir, written); err == nil || !strings.Contains(err.Error(), "managedBy must name one of them") {
		t.Fatalf("written key without managedBy: %v", err)
	}
	write("server.properties.schema.yaml", strings.Replace(configSchema, "key: motd,", "key: motd, managedBy: motd,", 1))
	if _, err := ConfigSchemas(dir, written); err != nil {
		t.Fatalf("written key with managedBy: %v", err)
	}
	write("server.properties.schema.yaml", configSchema)
	testMirrorsSetting(t, dir, write)
	write("server.properties.schema.yaml", configSchema)
	write("notes.txt", "x")
	if _, err := ConfigSchemas(dir, definition); err == nil || !strings.Contains(err.Error(), "only config schemas") {
		t.Fatalf("foreign file: %v", err)
	}
}

// testMirrorsSetting checks mirrorsSetting (SPEC §14.1): only a key that has exactly the value of its setting.
func testMirrorsSetting(t *testing.T, dir string, write func(name, content string)) {
	t.Helper()
	// Mirrors that an environment variable writes (envVar), and mirrors that a config entry writes.
	viaEnv := strings.NewReplacer(
		"key: motd,", "key: motd, managedBy: motd, mirrorsSetting: true, envVar: MOTD,",
		"key: pvp,", "key: pvp, managedBy: pvp, mirrorsSetting: true, envVar: PVP,",
	).Replace(configSchema)
	viaConfig := strings.NewReplacer(
		"key: motd,", "key: motd, managedBy: motd, mirrorsSetting: true,",
		"key: pvp,", "key: pvp, managedBy: pvp, mirrorsSetting: true,",
	).Replace(configSchema)
	motdDefault := "A Minecraft Server"
	settings := []cartridge.Setting{{Key: "motd", Type: "STRING", Default: &motdDefault}, {Key: "pvp", Type: "BOOLEAN"}}
	definition := func(env map[string]string, config ...cartridge.ConfigFile) *cartridge.Definition {
		return &cartridge.Definition{Settings: settings, Run: cartridge.Run{Env: env}, Config: config}
	}
	identityEnv := map[string]string{
		"MOTD": `{{ .Setting "motd" }}`,
		"PVP":  `{{ if .Setting "pvp" }}{{ .SettingBool "pvp" }}{{ end }}`,
	}
	properties := func(values map[string]string) cartridge.ConfigFile {
		return cartridge.ConfigFile{Path: "server.properties", Format: "properties", Values: values}
	}
	identityValues := map[string]string{"motd": `{{ .Setting "motd" }}`, "pvp": `{{ .SettingBool "pvp" }}`}
	cases := []struct {
		name   string
		schema string
		d      *cartridge.Definition
		err    string
	}{
		{"identity in the named environment variable", viaEnv, definition(identityEnv), ""},
		{"no envVar for a key that no config entry writes", viaConfig, definition(identityEnv), "name the environment variable"},
		{"envVar that the container does not have", viaEnv, definition(map[string]string{"PVP": identityEnv["PVP"]}), "envVar MOTD is not an environment variable"},
		{"a transformed environment variable", viaEnv, definition(map[string]string{
			"MOTD": `{{ .Setting "motd" | upper }}`, "PVP": identityEnv["PVP"],
		}), "not the value of motd unchanged"},
		{"a boolean setting written raw", viaEnv, definition(map[string]string{
			"MOTD": identityEnv["MOTD"], "PVP": `{{ .Setting "pvp" }}`,
		}), "not the value of pvp unchanged"},
		{"identity in a config entry", viaConfig, definition(nil, properties(identityValues)), ""},
		{"envVar although a config entry writes the key", viaEnv, definition(identityEnv, properties(identityValues)), "envVar is not needed"},
		{"a config entry that transforms", viaConfig, definition(nil, properties(map[string]string{
			"motd": `Server: {{ .Setting "motd" }}`, "pvp": identityValues["pvp"],
		})), "not the value of motd unchanged"},
		{"blanks around the template", viaConfig, definition(nil, properties(map[string]string{
			"motd": ` {{ .Setting "motd" }} `, "pvp": identityValues["pvp"],
		})), "not the value of motd unchanged"},
		{"boolInt in a file with true/false", viaConfig, definition(nil, properties(map[string]string{
			"motd": identityValues["motd"], "pvp": `{{ .SettingBool "pvp" | boolInt }}`,
		})), "not the value of pvp unchanged"},
		{"a config entry with a condition", viaConfig, definition(nil, cartridge.ConfigFile{
			Path: "server.properties", Format: "properties", Values: identityValues,
			When: &cartridge.Condition{Setting: "pvp"},
		}), "has a condition"},
		{"a config entry only if the file exists", viaConfig, definition(nil, cartridge.ConfigFile{
			Path: "server.properties", Format: "properties", Values: identityValues, OnlyIfExists: true,
		}), "has a condition"},
		{"a template that renders the whole file", viaEnv, definition(identityEnv, cartridge.ConfigFile{
			Path: "server.properties", Format: "template", Template: "x",
		}), "a template renders the whole file"},
		{"booleans of the file that no template writes", strings.NewReplacer("format: properties", "format: properties\nbooleans: { 'true': 'True', 'false': 'False' }", "default: 'true'", "default: 'True'").Replace(viaConfig),
			definition(nil, properties(identityValues)), "which no template of a setting writes unchanged"},
	}
	for _, c := range cases {
		write("server.properties.schema.yaml", c.schema)
		_, err := ConfigSchemas(dir, c.d)
		if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// The setting must fit the field: type, values, editable by the customer.
	write("server.properties.schema.yaml", viaEnv)
	locked := false
	for _, s := range []struct {
		name    string
		setting cartridge.Setting
		err     string
	}{
		{"other type", cartridge.Setting{Key: "pvp", Type: "STRING"}, "the field is BOOLEAN"},
		{"not editable", cartridge.Setting{Key: "pvp", Type: "BOOLEAN", UserEditable: &locked}, "cannot be edited"},
	} {
		d := definition(identityEnv)
		d.Settings = []cartridge.Setting{settings[0], s.setting}
		if _, err := ConfigSchemas(dir, d); err == nil || !strings.Contains(err.Error(), s.err) {
			t.Errorf("%s: %v", s.name, err)
		}
	}

	// A text setting of an environment variable must never be empty: the image would write its own value.
	write("server.properties.schema.yaml", viaEnv)
	for _, c := range []struct {
		name    string
		setting cartridge.Setting
		ok      bool
	}{
		{"without a default", cartridge.Setting{Key: "motd", Type: "STRING"}, false},
		{"with an empty default", cartridge.Setting{Key: "motd", Type: "STRING", Default: new(string)}, false},
		{"required", cartridge.Setting{Key: "motd", Type: "STRING", Validation: &cartridge.Validation{Required: true}}, true},
		{"generated", cartridge.Setting{Key: "motd", Type: "STRING", Generate: &cartridge.Generate{Length: 8}}, true},
	} {
		d := definition(identityEnv)
		d.Settings = []cartridge.Setting{c.setting, settings[1]}
		_, err := ConfigSchemas(dir, d)
		if c.ok && err != nil || !c.ok && (err == nil || !strings.Contains(err.Error(), "can be empty")) {
			t.Errorf("empty value %s: %v", c.name, err)
		}
	}

	// Two fields cannot name the same variable.
	write("server.properties.schema.yaml", strings.Replace(viaEnv, "envVar: PVP,", "envVar: MOTD,", 1))
	if _, err := ConfigSchemas(dir, definition(identityEnv)); err == nil || !strings.Contains(err.Error(), "already the variable of") {
		t.Errorf("duplicate envVar: %v", err)
	}

	// The constraints of field and setting together allow a value.
	write("server.properties.schema.yaml", strings.Replace(viaEnv, "key: motd,", "key: motd, validation: { maxLength: 30, pattern: 'A.*' },", 1))
	for _, c := range []struct {
		name       string
		validation cartridge.Validation
		err        string
	}{
		{"lengths that exclude each other", cartridge.Validation{MinLength: ptr(40)}, "need a length"},
		{"two patterns", cartridge.Validation{Pattern: "B.*"}, "two patterns"},
		{"the same pattern", cartridge.Validation{Pattern: "A.*"}, ""},
	} {
		d := definition(identityEnv)
		v := c.validation
		d.Settings = []cartridge.Setting{{Key: "motd", Type: "STRING", Default: &motdDefault, Validation: &v}, settings[1]}
		_, err := ConfigSchemas(dir, d)
		if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// cfg files write booleans as 1/0: only with boolInt.
	cfg := strings.NewReplacer("format: properties", "format: cfg", "default: 'true'", "default: '1'").Replace(viaConfig)
	write("server.properties.schema.yaml", cfg)
	lines := func(pvp string) *cartridge.Definition {
		return definition(nil, cartridge.ConfigFile{
			Path: "server.properties", Format: "lines",
			Values: map[string]string{"motd": identityValues["motd"], "pvp": pvp},
		})
	}
	if _, err := ConfigSchemas(dir, lines(`{{ .SettingBool "pvp" | boolInt }}`)); err != nil {
		t.Errorf("boolInt in a cfg file: %v", err)
	}
	if _, err := ConfigSchemas(dir, lines(`{{ .SettingBool "pvp" }}`)); err == nil {
		t.Error("SettingBool without boolInt in a cfg file accepted")
	}

	// mirrorsSetting needs managedBy, envVar needs mirrorsSetting.
	write("server.properties.schema.yaml", strings.Replace(configSchema, "key: motd,", "key: motd, mirrorsSetting: true,", 1))
	if _, err := ConfigSchemas(dir, definition(identityEnv)); err == nil || !strings.Contains(err.Error(), "needs managedBy") {
		t.Errorf("mirrorsSetting without managedBy: %v", err)
	}
	write("server.properties.schema.yaml", strings.Replace(configSchema, "key: motd,", "key: motd, envVar: MOTD,", 1))
	if _, err := ConfigSchemas(dir, definition(identityEnv)); err == nil || !strings.Contains(err.Error(), "only for a field with mirrorsSetting") {
		t.Errorf("envVar without mirrorsSetting: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }
