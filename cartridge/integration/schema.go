package integration

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// SchemaURL is the $id of the JSON schema of the generated integration.json.
const SchemaURL = "https://github.com/IPS-Hosting/game-images/cartridge/integration/schema/integration.v1.json"

// SchemaJSON returns the JSON schema of the generated integration.json. It comes from the types, so the two cannot
// drift apart; the platform keeps a copy (integration/schema/integration.v1.json). It checks the structure: references between the
// parts and to the definition are checked by Check in the catalog.
func SchemaJSON() []byte {
	b := schemaBuilder{definitions: map[string]any{}}
	root := b.object(reflect.TypeFor[Integration]())
	properties := root["properties"].(map[string]any)
	properties["apiVersion"] = map[string]any{"const": APIVersion}
	root["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	root["$id"] = SchemaURL
	root["title"] = "Game integration"
	root["$defs"] = b.definitions
	for name, limit := range map[string]int{
		"overview": 8, "lists": MaxItems, "tables": MaxItems, "facts": MaxItems, "metrics": MaxMetrics, "actions": MaxItems,
		"web": MaxItems, "join": MaxItems, "setup": MaxItems, "events": MaxItems, "artifacts": MaxItems,
	} {
		properties[name].(map[string]any)["maxItems"] = limit
	}
	properties["sources"].(map[string]any)["maxProperties"] = MaxSources
	properties["reads"].(map[string]any)["maxProperties"] = MaxReads
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(encoded, '\n')
}

type schemaBuilder struct{ definitions map[string]any }

var permissions = []string{PermissionModerate, PermissionWorld, PermissionConsole}

// enums are the allowed values of the fields <type>.<json name>.
var enums = map[string][]string{
	"Source.kind": {SourceHTTP, SourceRcon}, "Fact.type": ValueTypes, "Column.type": ValueTypes, "Input.type": InputTypes,
	"Join.type": JoinTypes, "Event.kind": EventKinds, "Metric.worse": {"lower", "higher"},
	"Action.permission": permissions, "Action.backup": {BackupOptional, BackupNone}, "ListFile.permission": permissions,
}

// ids are the types whose id is part of a reference.
var ids = map[string]bool{"Fact": true, "Metric": true, "Table": true, "Column": true, "Action": true, "Input": true, "Web": true, "Join": true, "Setup": true, "Event": true, "Artifact": true}

func (b schemaBuilder) object(t reflect.Type) map[string]any {
	properties := map[string]any{}
	required := []string{}
	var add func(t reflect.Type)
	add = func(t reflect.Type) {
		for n := range t.NumField() {
			field := t.Field(n)
			name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			if field.Anonymous && name == "" {
				add(field.Type)
				continue
			}
			property := b.of(field.Type)
			if values, ok := enums[t.Name()+"."+name]; ok {
				property = map[string]any{"enum": values}
			}
			if name == "icon" {
				property = map[string]any{"enum": Icons}
			}
			if name == "id" && ids[t.Name()] {
				property = map[string]any{"type": "string", "pattern": idPattern.String()}
			}
			properties[name] = property
			if !strings.Contains(options, "omitempty") {
				required = append(required, name)
			}
		}
	}
	add(t)
	result := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}

func (b schemaBuilder) of(t reflect.Type) map[string]any {
	switch t {
	case reflect.TypeFor[Text]():
		text := map[string]any{"type": "string", "minLength": 1, "maxLength": 800}
		return b.define("Text", func() map[string]any {
			return map[string]any{"type": "object", "properties": map[string]any{"de": text, "en": text}, "required": []string{"de", "en"}, "additionalProperties": false}
		})
	case reflect.TypeFor[Strings]():
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 8}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return b.of(t.Elem())
	case reflect.String:
		return map[string]any{"type": "string", "maxLength": maxTemplates}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]any{"type": "integer"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Interface:
		return map[string]any{}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": b.of(t.Elem()), "maxItems": 64}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": b.of(t.Elem()), "maxProperties": 64}
	case reflect.Struct:
		name := t.Name()
		if t.PkgPath() == reflect.TypeFor[cartridge.Condition]().PkgPath() {
			name = "Condition"
		}
		return b.define(name, func() map[string]any { return b.object(t) })
	}
	panic("integration: no schema for " + t.String())
}

func (b schemaBuilder) define(name string, build func() map[string]any) map[string]any {
	if _, ok := b.definitions[name]; !ok {
		b.definitions[name] = nil // a type may contain itself
		b.definitions[name] = build()
	}
	return map[string]any{"$ref": "#/$defs/" + name}
}
