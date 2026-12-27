// Package schema validates generated integrations (integration.json) against their JSON schema. It is separate from
// package integration, so that ipsd does not link the schema library.
package schema

import (
	"bytes"
	_ "embed"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ips-hosting/game-images/cartridge/integration"
)

//go:embed integration.v1.json
var schemaJSON []byte

var compile = sync.OnceValues(func() (*jsonschema.Schema, error) {
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(integration.SchemaURL, document); err != nil {
		return nil, err
	}
	return compiler.Compile(integration.SchemaURL)
})

// JSON returns the JSON schema of the generated integrations. The platform keeps a copy.
func JSON() []byte { return bytes.Clone(schemaJSON) }

// Validate validates a generated integration.json.
func Validate(data []byte) error {
	compiled, err := compile()
	if err != nil {
		return err
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return err
	}
	return compiled.Validate(document)
}
