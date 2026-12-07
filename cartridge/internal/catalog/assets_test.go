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
		"game.yaml": false, "README.md": false, "cover.webp": false, "config-schemas/server.properties.schema.yaml": false,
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
	write("notes.txt", "x")
	if _, err := ConfigSchemas(dir, definition); err == nil || !strings.Contains(err.Error(), "only config schemas") {
		t.Fatalf("foreign file: %v", err)
	}
}
