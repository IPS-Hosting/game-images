package integration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v4"

	"github.com/ips-hosting/game-images/cartridge"
)

// MaxSize limits an integration document.
const MaxSize = 256 << 10

func invalid(path string, format string, args ...any) *cartridge.ValidationError {
	return &cartridge.ValidationError{Errors: []cartridge.Error{{Path: path, Message: fmt.Sprintf(format, args...)}}}
}

func unmarshalStrict(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

// Parse decodes games/<short>/integration.yaml strictly and checks everything that needs no definition (see Check).
func Parse(data []byte) (*Integration, error) {
	if len(data) > MaxSize {
		return nil, invalid("", "at most %d bytes", MaxSize)
	}
	var document any
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&document); err != nil {
		return nil, invalid("", "invalid YAML: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, invalid("", "expected a single YAML document")
	}
	if _, ok := document.(map[string]any); !ok {
		return nil, invalid("", "document must be a mapping")
	}
	encoded, err := json.Marshal(document)
	if err != nil {
		return nil, invalid("", "the document cannot be represented as JSON: %v", err)
	}
	var result Integration
	if err := unmarshalStrict(encoded, &result); err != nil {
		return nil, invalid("", "invalid integration: %v", err)
	}
	result.expand()
	if errs := result.validate(); len(errs) > 0 {
		return nil, &cartridge.ValidationError{Errors: errs}
	}
	return &result, nil
}

// ParseCompat decodes a generated integration.json as a daemon does: fields of a newer module are ignored, everything
// else is checked as by Parse.
func ParseCompat(data []byte) (*Integration, error) {
	if len(data) > MaxSize*cartridge.CompatLimitFactor {
		return nil, invalid("", "the integration is too large")
	}
	var result Integration
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, invalid("", "invalid integration: %v", err)
	}
	result.expand()
	if errs := result.validate(); len(errs) > 0 {
		return nil, &cartridge.ValidationError{Errors: errs}
	}
	return &result, nil
}

// Marshal returns the generated integration.json.
func Marshal(i *Integration) []byte {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(i); err != nil {
		panic(err) // the types hold nothing that JSON cannot express
	}
	return out.Bytes()
}
