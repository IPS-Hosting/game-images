package catalog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// Files of a game directory next to the definition that the platform shows and that are not part of the game image.
const (
	// CoverFile is the cover of the game (SPEC §4.3).
	CoverFile = "cover.webp"
	// ConfigSchemaDir holds the config schemas of the game (SPEC §14).
	ConfigSchemaDir = "config-schemas"
	// ConfigSchemaSuffix ends the name of a config schema: <name of the config file>.schema.yaml.
	ConfigSchemaSuffix = ".schema.yaml"
	// ReadmeFile is generated from the definition.
	ReadmeFile = "README.md"
)

// Limits of a cover.
const (
	MaxCoverSize = 300 << 10
	MinCoverSide = 300
	MaxCoverSide = 2048
)

// InImage reports whether a file of a game directory (rel: its slash path inside the directory) can end up in the
// game image when the directory is the build context. The definition is hashed on its own; the README, the cover,
// the config schemas and the console commands are for the platform and must not rebuild the image.
func InImage(rel string) bool {
	switch rel {
	case DefinitionFile, ReadmeFile, CoverFile, ConsoleCommandsFile, ConsoleCommandsJSONFile:
		return false
	}
	return filepath.ToSlash(filepath.Dir(rel)) != ConfigSchemaDir
}

// CoverCreditsFile lists the owner and the source of every cover (games/COVERS.md).
const CoverCreditsFile = "COVERS.md"

// CheckCoverCredit requires a table row "| <short> |" in CoverCreditsFile next to the game directory when the game
// has a cover: covers are third-party artwork, and the file says whose.
func CheckCoverCredit(gameDir string) error {
	if _, err := os.Stat(filepath.Join(gameDir, CoverFile)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	credits := filepath.Join(filepath.Dir(gameDir), CoverCreditsFile)
	data, err := os.ReadFile(credits)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	row := "| " + filepath.Base(gameDir) + " |"
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, row) {
			return nil
		}
	}
	return fmt.Errorf("%s: %s needs a row %q with the rights holder and the source of the cover", CoverFile, filepath.ToSlash(filepath.Join("games", CoverCreditsFile)), row+" …")
}

// CheckCover checks the cover of a game directory: a WebP image of at most MaxCoverSize bytes with sides between
// MinCoverSide and MaxCoverSide pixels. A game without a cover is fine.
func CheckCover(gameDir string) error {
	data, err := os.ReadFile(filepath.Join(gameDir, CoverFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) > MaxCoverSize {
		return fmt.Errorf("%s: %d bytes, at most %d", CoverFile, len(data), MaxCoverSize)
	}
	width, height, err := webpSize(data)
	if err != nil {
		return fmt.Errorf("%s: %w", CoverFile, err)
	}
	for _, side := range []int{width, height} {
		if side < MinCoverSide || side > MaxCoverSide {
			return fmt.Errorf("%s: %dx%d pixels, every side must be %d to %d", CoverFile, width, height, MinCoverSide, MaxCoverSide)
		}
	}
	return nil
}

// webpSize reads the canvas size from the header of a WebP file (lossy, lossless or extended).
func webpSize(data []byte) (int, int, error) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, errors.New("not a WebP image")
	}
	chunk := data[20:]
	switch string(data[12:16]) {
	case "VP8X":
		return int(chunk[4]) | int(chunk[5])<<8 | int(chunk[6])<<16 + 1, int(chunk[7]) | int(chunk[8])<<8 | int(chunk[9])<<16 + 1, nil
	case "VP8 ":
		if chunk[3] != 0x9d || chunk[4] != 0x01 || chunk[5] != 0x2a {
			return 0, 0, errors.New("broken WebP header")
		}
		return int(binary.LittleEndian.Uint16(chunk[6:8]) & 0x3fff), int(binary.LittleEndian.Uint16(chunk[8:10]) & 0x3fff), nil
	case "VP8L":
		if chunk[0] != 0x2f {
			return 0, 0, errors.New("broken WebP header")
		}
		bits := binary.LittleEndian.Uint32(chunk[1:5])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1, nil
	}
	return 0, 0, errors.New("unknown WebP format")
}

// ConfigSchemas reads and checks the config schemas of a game directory (config-schemas/*.schema.yaml), sorted by file name. Every
// schema passes the JSON schema and cartridge.ParseConfigSchema, every path has one schema, and managedBy names a
// setting of the definition.
func ConfigSchemas(gameDir string, d *cartridge.Definition) ([]*cartridge.ConfigSchema, error) {
	dir := filepath.Join(gameDir, ConfigSchemaDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	if len(entries) > cartridge.MaxConfigSchemas {
		return nil, fmt.Errorf("%s: at most %d config schemas", ConfigSchemaDir, cartridge.MaxConfigSchemas)
	}
	var schemas []*cartridge.ConfigSchema
	paths := map[string]string{}
	for _, entry := range entries {
		name := ConfigSchemaDir + "/" + entry.Name()
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ConfigSchemaSuffix) {
			return nil, fmt.Errorf("%s: only config schemas (<file>%s) belong here", name, ConfigSchemaSuffix)
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if err := schema.ValidateConfigSchema(data); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		parsed, err := cartridge.ParseConfigSchema(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		// The name says which file the schema describes: server.properties.schema.yaml, or with a prefix when two
		// files of the game have the same name (caves-server.ini.schema.yaml).
		base := path.Base(parsed.Path)
		if stem := strings.TrimSuffix(entry.Name(), ConfigSchemaSuffix); stem != base && !strings.HasSuffix(stem, "-"+base) {
			return nil, fmt.Errorf("%s: must be named %s%s or <prefix>-%s%s after its path %s", name, base, ConfigSchemaSuffix, base, ConfigSchemaSuffix, parsed.Path)
		}
		for _, file := range d.Config {
			if path.Clean(file.Path) != parsed.Path || file.Format == "template" {
				continue
			}
			// A Source engine config has no config format of its own: the definition manages it as lines, or as kv
			// with a blank as delimiter.
			if parsed.Format == cartridge.SchemaFormatCfg && (file.Format == "lines" || (file.Format == "kv" && strings.TrimSpace(file.Delimiter) == "" && file.Delimiter != "")) {
				continue
			}
			if file.Format != parsed.Format || (file.Format == cartridge.SchemaFormatKV && delimiter(file.Delimiter) != delimiter(parsed.Delimiter)) {
				return nil, fmt.Errorf("%s: the definition manages %s with format %s, the schema must use the same format and delimiter", name, parsed.Path, file.Format)
			}
		}
		if other, taken := paths[parsed.Path]; taken {
			return nil, fmt.Errorf("%s: %s already has the schema %s", name, parsed.Path, other)
		}
		paths[parsed.Path] = name
		managed := managedBySettings(d, parsed)
		for _, category := range parsed.Categories {
			for _, field := range category.Fields {
				if field.ManagedBy != "" && d.Setting(field.ManagedBy) == nil {
					return nil, fmt.Errorf("%s: %s: managedBy %s is not a setting of the definition", name, field.Key, field.ManagedBy)
				}
				// A key that a config entry writes from settings names one of them, so that the panel can say which
				// setting decides the value.
				if settings, ok := managed[schemaKey(parsed.Format, field.Key)]; ok && !slices.Contains(settings, field.ManagedBy) {
					return nil, fmt.Errorf("%s: %s: the definition writes this key from the setting(s) %s, managedBy must name one of them",
						name, field.Key, strings.Join(settings, ", "))
				}
			}
		}
		schemas = append(schemas, parsed)
	}
	return schemas, nil
}

// managedBySettings returns the keys of the file of a config schema that config entries of the definition write
// from settings (SPEC §14), with those settings. Keys with literal values and template files are left out.
func managedBySettings(d *cartridge.Definition, s *cartridge.ConfigSchema) map[string][]string {
	keys := map[string][]string{}
	for _, file := range d.Config {
		if path.Clean(file.Path) != s.Path || file.Format == "template" {
			continue
		}
		for key, value := range file.Values {
			if settings := cartridge.TemplateSettings(value); len(settings) > 0 {
				k := schemaKey(s.Format, key)
				keys[k] = append(keys[k], settings...)
			}
		}
	}
	return keys
}

// schemaKey normalizes a key for comparison: line prefixes lose their separator, and the keys of properties, cfg,
// kv and ini files are compared without letter case (SPEC §14).
func schemaKey(format, key string) string {
	key = strings.TrimSpace(key)
	switch format {
	case cartridge.SchemaFormatJSON, cartridge.SchemaFormatYAML, cartridge.SchemaFormatXML:
		return key
	}
	return strings.ToLower(key)
}

func delimiter(value string) string {
	if value == "" {
		return "="
	}
	return value
}
