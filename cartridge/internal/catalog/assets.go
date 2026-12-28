package catalog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/ips-hosting/game-images/cartridge/schema"
)

// Files of a game directory next to the definition that the platform shows and that are not part of the game image.
const (
	// CoverFile is the cover of the game (SPEC §4.3).
	CoverFile = "cover.webp"
	// ModCatalogsFile lists the mod catalogs of the game (SPEC §14.3).
	ModCatalogsFile = "mod-catalogs.yaml"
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
// the config schemas, the console commands, the mod catalogs and the integration are for the platform, and the source of
// the definition with its embedded files is part of the definition: they must not rebuild the image.
func InImage(rel string) bool {
	switch rel {
	case DefinitionFile, SourceFile, ReadmeFile, CoverFile, ConsoleCommandsFile, ConsoleCommandsJSONFile, ModCatalogsFile, IntegrationFile, IntegrationJSONFile:
		return false
	}
	return filepath.ToSlash(filepath.Dir(rel)) != ConfigSchemaDir && !strings.HasPrefix(rel, FilesDir+"/")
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
		envVars := map[string]string{}
		for _, category := range parsed.Categories {
			for _, field := range category.Fields {
				if field.EnvVar != "" {
					if other, taken := envVars[field.EnvVar]; taken {
						return nil, fmt.Errorf("%s: %s: envVar %s is already the variable of %s", name, field.Key, field.EnvVar, other)
					}
					envVars[field.EnvVar] = field.Key
				}
				if field.ManagedBy != "" && d.Setting(field.ManagedBy) == nil {
					return nil, fmt.Errorf("%s: %s: managedBy %s is not a setting of the definition", name, field.Key, field.ManagedBy)
				}
				// A key that a config entry writes from settings names one of them, so that the panel can say which
				// setting decides the value.
				if settings, ok := managed[schemaKey(parsed.Format, field.Key)]; ok && !slices.Contains(settings, field.ManagedBy) {
					return nil, fmt.Errorf("%s: %s: the definition writes this key from the setting(s) %s, managedBy must name one of them",
						name, field.Key, strings.Join(settings, ", "))
				}
				if field.MirrorsSetting {
					if err := checkMirror(d, parsed, field); err != nil {
						return nil, fmt.Errorf("%s: %s: mirrorsSetting: %w", name, field.Key, err)
					}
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

// checkMirror proves that a field with mirrorsSetting has exactly the value of its setting (SPEC §14.1): the setting
// can be edited by the customer, has the type and the values of the field, and its value reaches the file unchanged.
// (The constraints of the setting apply in the panel as well: the api adds them to those of the field.) A config entry of the file that writes the key does so with an identity template and
// without a condition; without one, the field names the environment variable (envVar) from which the image writes
// the key, and that variable passes the setting with an identity template.
func checkMirror(d *cartridge.Definition, s *cartridge.ConfigSchema, field cartridge.ConfigSchemaField) error {
	setting := d.Setting(field.ManagedBy)
	if setting == nil {
		return fmt.Errorf("managedBy %s is not a setting of the definition", field.ManagedBy)
	}
	if setting.UserEditable != nil && !*setting.UserEditable {
		return fmt.Errorf("the setting %s cannot be edited by the customer", setting.Key)
	}
	if setting.ValuesSource != "" {
		return fmt.Errorf("the values of the setting %s come from %s", setting.Key, setting.ValuesSource)
	}
	if !mirrorTypes(field.Type, setting.Type) {
		return fmt.Errorf("the field is %s, the setting %s is %s", field.Type, setting.Key, setting.Type)
	}
	if field.Type == cartridge.SettingStringEnum && !sameValues(field.Values, setting.Values) {
		return fmt.Errorf("the values of the field differ from those of the setting %s", setting.Key)
	}
	if err := satisfiable(field.Validation, setting.Validation); err != nil {
		return fmt.Errorf("the constraints of the field and of the setting %s together %w", setting.Key, err)
	}
	yes, no := cartridge.SchemaFormatBooleans(s.Format)
	if s.Booleans != nil {
		yes, no = s.Booleans.True, s.Booleans.False
	}
	booleans := ""
	if field.Type == cartridge.SettingBoolean {
		switch {
		case yes == "true" && no == "false":
			booleans = "words"
		case yes == "1" && no == "0":
			booleans = "numbers"
		default:
			return fmt.Errorf("the file writes booleans as %s/%s, which no template of a setting writes unchanged", yes, no)
		}
	}

	key := schemaKey(s.Format, field.Key)
	written := false
	for _, file := range d.Config {
		if path.Clean(file.Path) != s.Path {
			continue
		}
		if file.Format == "template" {
			return fmt.Errorf("a template renders the whole file %s", s.Path)
		}
		for k, value := range file.Values {
			if schemaKey(s.Format, k) != key {
				continue
			}
			written = true
			if file.When != nil || file.OnlyIfExists {
				return fmt.Errorf("the config entry that writes the key has a condition (when or onlyIfExists)")
			}
			if !isIdentityTemplate(value, setting.Key, booleans) {
				return fmt.Errorf("the config entry writes %q, not the value of %s unchanged", value, setting.Key)
			}
		}
	}
	if written {
		if field.EnvVar != "" {
			return fmt.Errorf("a config entry writes the key, envVar is not needed")
		}
		return nil
	}
	if field.EnvVar == "" {
		return fmt.Errorf("no config entry writes the key: name the environment variable from which the image writes it (envVar)")
	}
	value, ok := d.Run.Env[field.EnvVar]
	if !ok {
		return fmt.Errorf("envVar %s is not an environment variable of the container", field.EnvVar)
	}
	// Images treat an empty variable like a missing one and write their own value (a random password, their default
	// motd): the setting must never be empty.
	if (field.Type == cartridge.SettingString || field.Type == cartridge.SettingHiddenString) && mayBeEmpty(setting) {
		return fmt.Errorf("the setting %s can be empty, and the image writes its own value for an empty %s: give it a default, generate or validation that rules out an empty value", setting.Key, field.EnvVar)
	}
	// The image writes what the variable has: booleans as the words of SettingBool.
	if booleans == "numbers" {
		return fmt.Errorf("the image writes the boolean of %s as true/false, the file as 1/0", field.EnvVar)
	}
	if !isIdentityTemplate(value, setting.Key, booleans) {
		return fmt.Errorf("the environment variable %s is %q, not the value of %s unchanged", field.EnvVar, value, setting.Key)
	}
	return nil
}

// mayBeEmpty reports whether a text setting can have an empty value: no default (or an empty one), nothing generated,
// and no validation that rules it out.
func mayBeEmpty(s *cartridge.Setting) bool {
	if s.Generate != nil {
		return false
	}
	if v := s.Validation; v != nil && (v.Required || (v.MinLength != nil && *v.MinLength > 0)) {
		return false
	}
	return s.Default == nil || *s.Default == ""
}

// satisfiable checks that the constraints of the field and of the setting, as the panel checks them together (the
// stricter one; the pattern of the setting), allow a value at all.
func satisfiable(field, setting *cartridge.Validation) error {
	f, st := cartridge.Validation{}, cartridge.Validation{}
	if field != nil {
		f = *field
	}
	if setting != nil {
		st = *setting
	}
	maxOf := func(a, b *float64) *float64 {
		if a == nil || (b != nil && *b > *a) {
			return b
		}
		return a
	}
	minOf := func(a, b *float64) *float64 {
		if a == nil || (b != nil && *b < *a) {
			return b
		}
		return a
	}
	lo, hi := maxOf(f.Min, st.Min), minOf(f.Max, st.Max)
	if lo != nil && hi != nil && *lo > *hi {
		return fmt.Errorf("need a number from %g to %g", *lo, *hi)
	}
	intOf := func(p *int) *float64 {
		if p == nil {
			return nil
		}
		v := float64(*p)
		return &v
	}
	minLen, maxLen := maxOf(intOf(f.MinLength), intOf(st.MinLength)), minOf(intOf(f.MaxLength), intOf(st.MaxLength))
	if minLen != nil && maxLen != nil && *minLen > *maxLen {
		return fmt.Errorf("need a length from %g to %g", *minLen, *maxLen)
	}
	if f.Pattern != "" && st.Pattern != "" && f.Pattern != st.Pattern {
		return fmt.Errorf("have two patterns; the panel checks the one of the setting, so the field must have none or the same")
	}
	return nil
}

// mirrorTypes reports whether a field of the type can show the value of a setting of the other type unchanged.
func mirrorTypes(field, setting string) bool {
	text := func(t string) bool { return t == cartridge.SettingString || t == cartridge.SettingHiddenString }
	return field == setting || (text(field) && text(setting))
}

func sameValues(a, b []cartridge.SettingValue) bool {
	if len(a) != len(b) {
		return false
	}
	values := map[string]bool{}
	for _, v := range a {
		values[v.Value] = true
	}
	for _, v := range b {
		if !values[v.Value] {
			return false
		}
	}
	return true
}

// isIdentityTemplate reports whether a template renders exactly the value of a setting, character for character:
// `{{ .Setting "k" }}` for every type but BOOLEAN; for BOOLEAN (booleans "words", true/false)
// `{{ .SettingBool "k" }}` and `{{ if .Setting "k" }}{{ .SettingBool "k" }}{{ end }}` (passes an empty value
// through), and for files with 1/0 (booleans "numbers") the same with `| boolInt`.
func isIdentityTemplate(text, key, booleans string) bool {
	k := regexp.QuoteMeta(strconv.Quote(key))
	var patterns []string
	switch booleans {
	case "":
		patterns = []string{`^\{\{ ?\.Setting ` + k + ` ?\}\}$`}
	default:
		boolean := `\.SettingBool ` + k
		if booleans == "numbers" {
			boolean += ` \| boolInt`
		}
		patterns = []string{
			`^\{\{ ?` + boolean + ` ?\}\}$`,
			`^\{\{ ?if \.Setting ` + k + ` ?\}\}\{\{ ?` + boolean + ` ?\}\}\{\{ ?end ?\}\}$`,
		}
	}
	for _, pattern := range patterns {
		if regexp.MustCompile(pattern).MatchString(text) {
			return true
		}
	}
	return false
}

// ModCatalogs reads and checks the mod catalogs of a game directory (mod-catalogs.yaml): the JSON schema,
// cartridge.ParseModCatalogs and cartridge.CheckModCatalogs against the definition. Nil when the game has none.
func ModCatalogs(gameDir string, d *cartridge.Definition) (*cartridge.ModCatalogs, error) {
	data, err := os.ReadFile(filepath.Join(gameDir, ModCatalogsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := schema.ValidateModCatalogs(data); err != nil {
		return nil, fmt.Errorf("%s: %w", ModCatalogsFile, err)
	}
	parsed, err := cartridge.ParseModCatalogs(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ModCatalogsFile, err)
	}
	if errs := cartridge.CheckModCatalogs(parsed, d); len(errs) > 0 {
		return nil, fmt.Errorf("%s: %w", ModCatalogsFile, &cartridge.ValidationError{Errors: errs})
	}
	return parsed, nil
}
