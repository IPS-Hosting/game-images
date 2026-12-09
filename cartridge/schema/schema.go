// Package schema validates game definitions against the JSON schema
// game-definition.v1.json. It is used by the catalog CI and the platform API; drivers only
// need cartridge.Parse and do not link the schema library.
package schema

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/ips-hosting/game-images/cartridge"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

//go:embed game-definition.v1.json
var schemaJSON []byte

//go:embed config-schema.v1.json
var configSchemaJSON []byte

//go:embed mod-catalogs.v1.json
var modCatalogsJSON []byte

// URL is the $id of the schema of game definitions, ConfigSchemaURL that of config schemas.
const (
	URL             = "https://github.com/IPS-Hosting/game-images/cartridge/schema/game-definition.v1.json"
	ConfigSchemaURL = "https://github.com/IPS-Hosting/game-images/cartridge/schema/config-schema.v1.json"
	ModCatalogsURL  = "https://github.com/IPS-Hosting/game-images/cartridge/schema/mod-catalogs.v1.json"
)

// JSON returns the JSON schema of the definition format.
func JSON() []byte {
	return bytes.Clone(schemaJSON)
}

// ConfigSchemaJSON returns the JSON schema of config schemas (games/<short>/config-schemas/*.schema.yaml).
func ConfigSchemaJSON() []byte {
	return bytes.Clone(configSchemaJSON)
}

// ModCatalogsJSON returns the JSON schema of mod catalogs (games/<short>/mod-catalogs.yaml).
func ModCatalogsJSON() []byte {
	return bytes.Clone(modCatalogsJSON)
}

func compileSchema(url string, source []byte) func() (*jsonschema.Schema, error) {
	return sync.OnceValues(func() (*jsonschema.Schema, error) {
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(source))
		if err != nil {
			return nil, fmt.Errorf("embedded schema is invalid JSON: %w", err)
		}
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource(url, document); err != nil {
			return nil, fmt.Errorf("embedded schema: %w", err)
		}
		return compiler.Compile(url)
	})
}

var (
	compile             = compileSchema(URL, schemaJSON)
	compileConfigSchema = compileSchema(ConfigSchemaURL, configSchemaJSON)
	compileModCatalogs  = compileSchema(ModCatalogsURL, modCatalogsJSON)
)

var printer = message.NewPrinter(language.English)

// ValidateSchema validates a game.yaml (or JSON) document against the JSON schema. It
// returns a *cartridge.ValidationError listing the most specific violations.
func ValidateSchema(data []byte) error {
	return validate(compile, data)
}

// ValidateConfigSchema validates a config schema document against its JSON schema, like ValidateSchema.
func ValidateConfigSchema(data []byte) error {
	return validate(compileConfigSchema, data)
}

// ValidateModCatalogs validates a mod catalogs document against its JSON schema, like ValidateSchema.
func ValidateModCatalogs(data []byte) error {
	return validate(compileModCatalogs, data)
}

func validate(compile func() (*jsonschema.Schema, error), data []byte) error {
	compiled, err := compile()
	if err != nil {
		return err
	}
	var document any
	if err := yaml.Unmarshal(data, &document); err != nil {
		return &cartridge.ValidationError{Errors: []cartridge.Error{{Message: "invalid YAML: " + err.Error()}}}
	}
	// Round-trip through JSON so that the validator sees JSON types only.
	encoded, err := json.Marshal(document)
	if err != nil {
		return &cartridge.ValidationError{Errors: []cartridge.Error{{Message: "document cannot be represented as JSON: " + err.Error()}}}
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	err = compiled.Validate(instance)
	var validationErr *jsonschema.ValidationError
	if err == nil || !errors.As(err, &validationErr) {
		return err
	}
	seen := map[string]bool{}
	var errs []cartridge.Error
	collectLeaves(validationErr, &errs, seen)
	sort.SliceStable(errs, func(i, j int) bool { return errs[i].Path < errs[j].Path })
	return &cartridge.ValidationError{Errors: errs}
}

// collectLeaves flattens the validation error tree to its most specific causes.
func collectLeaves(err *jsonschema.ValidationError, out *[]cartridge.Error, seen map[string]bool) {
	if len(err.Causes) == 0 {
		path := "/" + strings.Join(err.InstanceLocation, "/")
		text := err.ErrorKind.LocalizedString(printer)
		if !seen[path+"\x00"+text] {
			seen[path+"\x00"+text] = true
			*out = append(*out, cartridge.Error{Path: path, Message: text})
		}
		return
	}
	for _, cause := range err.Causes {
		collectLeaves(cause, out, seen)
	}
}
