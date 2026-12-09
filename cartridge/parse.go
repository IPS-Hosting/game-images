package cartridge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ValidationError collects all problems of one definition.
type ValidationError struct {
	Errors []Error
}

func (e *ValidationError) Error() string {
	messages := make([]string, 0, len(e.Errors))
	for _, err := range e.Errors {
		messages = append(messages, err.Error())
	}
	return strings.Join(messages, "\n")
}

func invalid(path string, format string, args ...any) *ValidationError {
	return &ValidationError{Errors: []Error{{Path: path, Message: fmt.Sprintf(format, args...)}}}
}

// ParseOptions change how Parse reads a definition.
type ParseOptions struct {
	// Compat reads definitions of a newer module version (SPEC §3.1), as a daemon does: unknown
	// fields are ignored and size limits only warn, up to CompatLimitFactor times the limit.
	// Every ignored problem is listed in Definition.Warnings. Structural and semantic errors
	// (types, required fields, ranges, references) are errors as with strict parsing.
	Compat bool
}

// CompatLimitFactor is how far Compat parsing lets a size limit be exceeded before it is an
// error: a newer module may raise a limit, but a definition never grows without bound.
const CompatLimitFactor = 8

// Parse decodes a game.yaml (or JSON) document strictly, rejecting unknown fields, and runs
// the structural and semantic checks (SPEC §15). The JSON schema check is separate
// (package schema) so that drivers do not need the schema library.
func Parse(data []byte) (*Definition, error) {
	return ParseWith(data, ParseOptions{})
}

// ParseWith is Parse with options (see ParseOptions).
func ParseWith(data []byte, options ParseOptions) (*Definition, error) {
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, invalid("", "invalid YAML: %v", err)
	}
	if raw == nil {
		return nil, invalid("", "document is empty")
	}
	if _, ok := raw.(map[string]any); !ok {
		return nil, invalid("", "document must be a mapping")
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, invalid("", "invalid YAML: %v", err)
	}
	var typeErrs []Error
	checkNodeTypes(root.Content[0], reflect.TypeFor[Definition](), "", &typeErrs)
	if len(typeErrs) > 0 {
		return nil, &ValidationError{Errors: typeErrs}
	}

	var warnings []Error
	if options.Compat {
		// Fields of a newer module: decode the document without them.
		pruneUnknown(root.Content[0], reflect.TypeFor[Definition](), "", &warnings)
		pruned, err := yaml.Marshal(&root)
		if err != nil {
			return nil, invalid("", "invalid YAML: %v", err)
		}
		data = pruned
		raw = nil
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return nil, invalid("", "invalid YAML: %v", err)
		}
	}

	var definition Definition
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&definition); err != nil {
		return nil, invalid("", "invalid definition: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("", "expected a single YAML document")
	}
	// A driver reads every apiVersion up to its own (SPEC §3).
	if definition.APIVersion < 1 || definition.APIVersion > APIVersion {
		return nil, invalid("/apiVersion", "must be between 1 and %d (this module implements apiVersion %d)", APIVersion, APIVersion)
	}
	definition.raw = raw
	definition.applyDefaults()

	var errs []Error
	factor := 0.0
	if options.Compat {
		factor = CompatLimitFactor
	}
	warnings = append(warnings, checkLimitsWith(raw, factor, &errs)...)
	if errs = append(errs, definition.validate()...); len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}
	definition.Warnings = warnings
	return &definition, nil
}
