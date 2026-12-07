package cartridge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Config schema formats: how the panel editor reads and writes the file. Except for cfg they are the formats of
// managed config files (SPEC §10.1) and address keys the same way, so that a key of a schema and a key of
// config[].values of the same file are the same key.
const (
	// SchemaFormatProperties is a Java .properties file (key=value).
	SchemaFormatProperties = "properties"
	// SchemaFormatCfg is a Source engine config (key "value"), booleans are 1/0.
	SchemaFormatCfg = "cfg"
	// SchemaFormatKV is a file of key<delimiter>value lines.
	SchemaFormatKV = "kv"
	// SchemaFormatINI is an INI file, keys are Section.key (split at the last dot).
	SchemaFormatINI = "ini"
	// SchemaFormatJSON is a JSON document, keys are dot paths. Numbers and booleans are written as JSON values.
	SchemaFormatJSON = "json"
	// SchemaFormatYAML is a YAML document, keys and types as for JSON.
	SchemaFormatYAML = "yaml"
	// SchemaFormatXML is an XML document, keys are element paths (A.B, A.B@attr, A.b[attr=value]@attr).
	SchemaFormatXML = "xml"
)

var schemaFormats = []string{
	SchemaFormatProperties, SchemaFormatCfg, SchemaFormatKV, SchemaFormatINI, SchemaFormatJSON, SchemaFormatYAML, SchemaFormatXML,
}

// SchemaBooleans is how a config file writes true and false.
type SchemaBooleans struct {
	True  string `yaml:"true" json:"true"`
	False string `yaml:"false" json:"false"`
}

// Limits of a config schema.
const (
	MaxConfigSchemas          = 16
	MaxConfigSchemaCategories = 32
	MaxConfigSchemaFields     = 256
)

// ConfigSchema describes the known keys of one config file of a game (games/<short>/config-schemas/<file>.schema.yaml, SPEC §14).
// The panel shows a form for the file next to its text editor. A config schema is documentation for the editor:
// drivers ignore it, and it is not part of the game image.
type ConfigSchema struct {
	APIVersion int `yaml:"apiVersion" json:"apiVersion"`
	// Path is the file, relative to run.dataPath.
	Path   string `yaml:"path" json:"path"`
	Format string `yaml:"format" json:"format"`
	// Delimiter separates key and value of a kv file, default "=".
	Delimiter string `yaml:"delimiter,omitempty" json:"delimiter,omitempty"`
	// Booleans is how the file writes true and false when that differs from the format (SchemaFormatBooleans). Not
	// for json and yaml, which have booleans of their own.
	Booleans    *SchemaBooleans        `yaml:"booleans,omitempty" json:"booleans,omitempty"`
	Name        I18n                   `yaml:"name" json:"name"`
	Description *I18n                  `yaml:"description,omitempty" json:"description,omitempty"`
	Categories  []ConfigSchemaCategory `yaml:"categories" json:"categories"`
}

// ConfigSchemaCategory groups fields in the form.
type ConfigSchemaCategory struct {
	Name        I18n                `yaml:"name" json:"name"`
	Description *I18n               `yaml:"description,omitempty" json:"description,omitempty"`
	Fields      []ConfigSchemaField `yaml:"fields" json:"fields"`
}

// ConfigSchemaField is one key of the file. Type, Values and Validation are those of settings (SPEC §5); the types
// are STRING, HIDDENSTRING, NUMBER, BOOLEAN and STRINGENUM. Default is the value the game uses when the key is
// missing, as written in the file.
type ConfigSchemaField struct {
	Key         string         `yaml:"key" json:"key"`
	Name        I18n           `yaml:"name" json:"name"`
	Description *I18n          `yaml:"description,omitempty" json:"description,omitempty"`
	Type        string         `yaml:"type" json:"type"`
	Default     *string        `yaml:"default,omitempty" json:"default,omitempty"`
	Values      []SettingValue `yaml:"values,omitempty" json:"values,omitempty"`
	Validation  *Validation    `yaml:"validation,omitempty" json:"validation,omitempty"`
	// ManagedBy is the key of the setting that decides the value of this key: the game or its image writes it at
	// every start, or a config entry of the definition renders it from this setting (then it is required). The panel
	// shows the field read-only and points to the setting.
	ManagedBy string `yaml:"managedBy,omitempty" json:"managedBy,omitempty"`
	// MirrorsSetting says that the key has exactly the value of the setting ManagedBy, written unchanged into the file
	// (cartridge catalog check proves it): the panel then lets the key be edited in the form and saves it to the
	// setting. Without it, a managed key is read-only.
	MirrorsSetting bool `yaml:"mirrorsSetting,omitempty" json:"mirrorsSetting,omitempty"`
	// EnvVar names the environment variable of the container from which the image writes the key, for a mirror that
	// no config entry writes (e.g. MOTD for motd of Minecraft). It is the declaration that the image writes exactly
	// this variable into exactly this key, unchanged.
	EnvVar string `yaml:"envVar,omitempty" json:"envVar,omitempty"`
}

var (
	// Keys of the line formats (properties, cfg, kv).
	configSchemaKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	// Keys of the structured formats (ini, json, yaml, xml) are paths.
	configSchemaPathPattern = regexp.MustCompile(`^[^\s\x00-\x1f\x7f]([^\x00-\x1f\x7f]{0,254}[^\s\x00-\x1f\x7f])?$`)
	schemaBooleanPattern    = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)
)

// SchemaFormatBooleans returns how a config schema format writes true and false by default: 1/0 for cfg, true/false
// for every other format.
func SchemaFormatBooleans(format string) (string, string) {
	if format == SchemaFormatCfg {
		return "1", "0"
	}
	return "true", "false"
}

// BooleanValues returns how the file writes true and false: Booleans, or the default of the format.
func (s *ConfigSchema) BooleanValues() (string, string) {
	if s.Booleans != nil {
		return s.Booleans.True, s.Booleans.False
	}
	return SchemaFormatBooleans(s.Format)
}

// schemaKeyRules returns the pattern of the keys of a format and whether keys are unique without regard to case.
func schemaKeyRules(format string) (*regexp.Regexp, bool) {
	switch format {
	case SchemaFormatINI:
		return configSchemaPathPattern, true
	case SchemaFormatJSON, SchemaFormatYAML, SchemaFormatXML:
		return configSchemaPathPattern, false
	}
	return configSchemaKeyPattern, true
}

// ParseConfigSchema decodes a config schema strictly (unknown fields are rejected) and checks it.
func ParseConfigSchema(data []byte) (*ConfigSchema, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("", "invalid config schema: must be a YAML mapping")
	}
	// JSON types as in the schema: no number for a string, no null.
	var typeErrs []Error
	checkNodeTypes(root.Content[0], reflect.TypeFor[ConfigSchema](), "", &typeErrs)
	if len(typeErrs) > 0 {
		return nil, &ValidationError{Errors: typeErrs}
	}
	var schema ConfigSchema
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&schema); err != nil {
		return nil, invalid("", "invalid config schema: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("", "expected a single YAML document")
	}
	if errs := schema.validate(); len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}
	return &schema, nil
}

func (s *ConfigSchema) validate() []Error {
	var errs []Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	text := func(at string, value *I18n, required bool) {
		switch {
		case value == nil || (strings.TrimSpace(value.De) == "" && strings.TrimSpace(value.En) == ""):
			if required {
				add(at, "required")
			}
		case strings.TrimSpace(value.De) == "" || strings.TrimSpace(value.En) == "":
			add(at, "needs de and en")
		case utf8.RuneCountInString(value.De) > 4096 || utf8.RuneCountInString(value.En) > 4096:
			add(at, "at most 4096 characters")
		}
	}
	if s.APIVersion != APIVersion {
		add("/apiVersion", "must be %d", APIVersion)
	}
	if clean := path.Clean(s.Path); s.Path == "" || len(s.Path) > 512 || clean != s.Path || !fs.ValidPath(clean) || clean == "." ||
		strings.ContainsAny(s.Path, "\x00{}*?[") || clean == ".cartridge" || strings.HasPrefix(clean, ".cartridge/") {
		add("/path", "must be a clean literal path of a file inside the data directory")
	}
	if !slices.Contains(schemaFormats, s.Format) {
		add("/format", "must be one of %s", strings.Join(schemaFormats, ", "))
	}
	if s.Delimiter != "" && (s.Format != SchemaFormatKV || len(s.Delimiter) > 8 || strings.ContainsAny(s.Delimiter, "\r\n\x00")) {
		add("/delimiter", "is for kv: at most 8 bytes on one line")
	}
	if b := s.Booleans; b != nil {
		if s.Format == SchemaFormatJSON || s.Format == SchemaFormatYAML {
			add("/booleans", "not for %s, which has booleans of its own", s.Format)
		} else if !schemaBooleanPattern.MatchString(b.True) || !schemaBooleanPattern.MatchString(b.False) || b.True == b.False {
			add("/booleans", "true and false must be two different words matching %s", schemaBooleanPattern)
		}
	}
	keyPattern, foldKeys := schemaKeyRules(s.Format)
	yes, no := s.BooleanValues()
	text("/name", &s.Name, true)
	text("/description", s.Description, false)
	if len(s.Categories) == 0 || len(s.Categories) > MaxConfigSchemaCategories {
		add("/categories", "needs 1 to %d categories", MaxConfigSchemaCategories)
	}
	keys := map[string]bool{}
	fields := 0
	for i, category := range s.Categories {
		at := fmt.Sprintf("/categories/%d", i)
		text(at+"/name", &category.Name, true)
		text(at+"/description", category.Description, false)
		if len(category.Fields) == 0 {
			add(at+"/fields", "required")
		}
		for j, field := range category.Fields {
			at := fmt.Sprintf("%s/fields/%d", at, j)
			fields++
			if !keyPattern.MatchString(field.Key) {
				add(at+"/key", "must match %s", keyPattern)
			} else if err := checkConfigKey(s.Format, field.Key); err != nil {
				// Keys are addressed like config[].values (SPEC §10.1): the same path syntax.
				add(at+"/key", "%v", err)
			}
			// Keys of the line formats and of INI files are case-insensitive for the games that read them.
			lower := field.Key
			if foldKeys {
				lower = strings.ToLower(lower)
			}
			if keys[lower] {
				add(at+"/key", "duplicate key %s", field.Key)
			} else {
				keys[lower] = true
			}
			if field.ManagedBy != "" && !settingKeyPattern.MatchString(field.ManagedBy) {
				add(at+"/managedBy", "must be a setting key")
			}
			if field.MirrorsSetting && field.ManagedBy == "" {
				add(at+"/mirrorsSetting", "needs managedBy")
			}
			if field.EnvVar != "" && !field.MirrorsSetting {
				add(at+"/envVar", "only for a field with mirrorsSetting")
			}
			text(at+"/name", &field.Name, true)
			text(at+"/description", field.Description, false)
			for _, err := range field.validate(yes, no) {
				add(at+err.Path, "%s", err.Message)
			}
		}
	}
	if fields > MaxConfigSchemaFields {
		add("/categories", "at most %d fields", MaxConfigSchemaFields)
	}
	return errs
}

// validate checks type, values, validation and default of a field. Paths are relative to the field.
func (f ConfigSchemaField) validate(yes, no string) []Error {
	var errs []Error
	add := func(at string, format string, args ...any) {
		errs = append(errs, Error{Path: at, Message: fmt.Sprintf(format, args...)})
	}
	setting := Setting{Key: f.Key, Type: f.Type, Values: f.Values, Validation: f.Validation}
	switch f.Type {
	case SettingString, SettingHiddenString, SettingNumber, SettingBoolean, SettingStringEnum:
	default:
		add("/type", "must be one of STRING, HIDDENSTRING, NUMBER, BOOLEAN, STRINGENUM")
		return errs
	}
	if (f.Type == SettingStringEnum) != (len(f.Values) > 0) || (f.Type != SettingStringEnum && f.Values != nil) {
		add("/values", "required for STRINGENUM, not allowed for other types")
	}
	if len(f.Values) > 512 {
		add("/values", "at most 512 values")
	}
	seen := map[string]bool{}
	for i, value := range f.Values {
		at := fmt.Sprintf("/values/%d", i)
		if utf8.RuneCountInString(value.Value) > 256 || strings.ContainsAny(value.Value, "\r\n\x00") {
			add(at+"/value", "at most 256 characters on one line")
		}
		if seen[value.Value] {
			add(at+"/value", "duplicate value")
		}
		seen[value.Value] = true
		if value.Label != nil && (value.Label.De == "" || value.Label.En == "") {
			add(at+"/label", "needs de and en")
		}
	}
	if v := f.Validation; v != nil {
		numeric := f.Type == SettingNumber
		text := f.Type == SettingString || f.Type == SettingHiddenString
		if *v == (Validation{}) {
			add("/validation", "must not be empty")
		}
		if v.MinLength != nil && v.MaxLength != nil && *v.MinLength > *v.MaxLength {
			add("/validation", "minLength is greater than maxLength")
		}
		if v.Required {
			add("/validation/required", "keys of a file are never required")
		}
		if (v.Min != nil || v.Max != nil || v.Integer) && !numeric {
			add("/validation", "min, max and integer are for NUMBER")
		}
		if (v.MinLength != nil || v.MaxLength != nil || v.Pattern != "") && !text {
			add("/validation", "minLength, maxLength and pattern are for STRING and HIDDENSTRING")
		}
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			add("/validation", "min is greater than max")
		}
		if v.Pattern != "" {
			if _, err := regexp.Compile(v.Pattern); err != nil || len(v.Pattern) > 512 {
				add("/validation/pattern", "must be an RE2 expression of at most 512 bytes")
			}
		}
	}
	if f.Default != nil && *f.Default != "" && len(errs) == 0 {
		value := *f.Default
		if f.Type == SettingBoolean {
			// ValidateValue knows the boolean values of settings; files have those of their format.
			if value != yes && value != no {
				add("/default", "must be %s or %s", yes, no)
			}
		} else if err := ValidateValue(setting, value); err != nil {
			add("/default", "%v", err)
		}
		if utf8.RuneCountInString(value) > 2048 {
			add("/default", "at most 2048 characters")
		}
	}
	return errs
}
