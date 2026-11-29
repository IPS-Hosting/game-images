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
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// File schema formats: how the panel editor reads and writes the lines of the file.
const (
	// FileFormatProperties is a Java .properties file (key=value), booleans are true/false.
	FileFormatProperties = "properties"
	// FileFormatCfg is a Source engine config (key "value"), booleans are 1/0.
	FileFormatCfg = "cfg"
)

// Limits of a file schema.
const (
	MaxFileSchemas          = 16
	MaxFileSchemaCategories = 32
	MaxFileSchemaFields     = 256
)

// FileSchema describes the known keys of one config file of a game (games/<short>/files/<name>.yaml, SPEC §7.5).
// The panel shows a form for the file next to its text editor. A file schema is documentation for the editor:
// engines ignore it, and it is not part of the game image.
type FileSchema struct {
	APIVersion int `yaml:"apiVersion" json:"apiVersion"`
	// Path is the file, relative to run.dataPath.
	Path        string               `yaml:"path" json:"path"`
	Format      string               `yaml:"format" json:"format"`
	Name        I18n                 `yaml:"name" json:"name"`
	Description *I18n                `yaml:"description,omitempty" json:"description,omitempty"`
	Categories  []FileSchemaCategory `yaml:"categories" json:"categories"`
}

// FileSchemaCategory groups fields in the form.
type FileSchemaCategory struct {
	Name        I18n              `yaml:"name" json:"name"`
	Description *I18n             `yaml:"description,omitempty" json:"description,omitempty"`
	Fields      []FileSchemaField `yaml:"fields" json:"fields"`
}

// FileSchemaField is one key of the file. Type, Values and Validation are those of settings (SPEC §7.2); the types
// are STRING, HIDDENSTRING, NUMBER, BOOLEAN and STRINGENUM. Default is the value the game uses when the key is
// missing, as written in the file.
type FileSchemaField struct {
	Key         string         `yaml:"key" json:"key"`
	Name        I18n           `yaml:"name" json:"name"`
	Description *I18n          `yaml:"description,omitempty" json:"description,omitempty"`
	Type        string         `yaml:"type" json:"type"`
	Default     *string        `yaml:"default,omitempty" json:"default,omitempty"`
	Values      []SettingValue `yaml:"values,omitempty" json:"values,omitempty"`
	Validation  *Validation    `yaml:"validation,omitempty" json:"validation,omitempty"`
	// ManagedBy is the key of the setting that decides the value of this key: the game or its image writes it at
	// every start, without a config entry of the definition (keys of config entries are managed anyway). The panel
	// shows the field read-only and points to the setting.
	ManagedBy string `yaml:"managedBy,omitempty" json:"managedBy,omitempty"`
}

var fileSchemaKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// FileBooleans returns how a file format writes true and false.
func FileBooleans(format string) (string, string) {
	if format == FileFormatCfg {
		return "1", "0"
	}
	return "true", "false"
}

// ParseFileSchema decodes a file schema strictly (unknown fields are rejected) and checks it.
func ParseFileSchema(data []byte) (*FileSchema, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, invalid("", "invalid file schema: must be a YAML mapping")
	}
	// JSON types as in the schema: no number for a string, no null.
	var typeErrs []Error
	checkNodeTypes(root.Content[0], reflect.TypeFor[FileSchema](), "", &typeErrs)
	if len(typeErrs) > 0 {
		return nil, &ValidationError{Errors: typeErrs}
	}
	var schema FileSchema
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&schema); err != nil {
		return nil, invalid("", "invalid file schema: %v", err)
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

func (s *FileSchema) validate() []Error {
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
	if s.Format != FileFormatProperties && s.Format != FileFormatCfg {
		add("/format", "must be one of %s, %s", FileFormatProperties, FileFormatCfg)
	}
	text("/name", &s.Name, true)
	text("/description", s.Description, false)
	if len(s.Categories) == 0 || len(s.Categories) > MaxFileSchemaCategories {
		add("/categories", "needs 1 to %d categories", MaxFileSchemaCategories)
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
			if !fileSchemaKeyPattern.MatchString(field.Key) {
				add(at+"/key", "must match %s", fileSchemaKeyPattern)
			}
			// Keys of both formats are case-insensitive for the games that read them.
			if lower := strings.ToLower(field.Key); keys[lower] {
				add(at+"/key", "duplicate key %s", field.Key)
			} else {
				keys[lower] = true
			}
			if field.ManagedBy != "" && !settingKeyPattern.MatchString(field.ManagedBy) {
				add(at+"/managedBy", "must be a setting key")
			}
			text(at+"/name", &field.Name, true)
			text(at+"/description", field.Description, false)
			for _, err := range field.validate(s.Format) {
				add(at+err.Path, "%s", err.Message)
			}
		}
	}
	if fields > MaxFileSchemaFields {
		add("/categories", "at most %d fields", MaxFileSchemaFields)
	}
	return errs
}

// validate checks type, values, validation and default of a field. Paths are relative to the field.
func (f FileSchemaField) validate(format string) []Error {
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
			if yes, no := FileBooleans(format); value != yes && value != no {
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
