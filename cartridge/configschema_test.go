package cartridge

import (
	"strings"
	"testing"
)

const configSchemaDoc = `apiVersion: 1
path: garrysmod/cfg/server.cfg
format: cfg
name: server.cfg
description: { de: Die Konfiguration des Servers., en: The configuration of the server. }
categories:
  - name: { de: Allgemein, en: General }
    fields:
      - { key: hostname, name: { de: Servername, en: Server name }, type: STRING, default: Garry's Mod, validation: { maxLength: 64 } }
      - { key: sv_password, name: { de: Passwort, en: Password }, type: HIDDENSTRING }
      - { key: sv_lan, name: LAN, type: BOOLEAN, default: '0' }
      - { key: sv_region, name: Region, type: STRINGENUM, default: '3', values: [{ value: '3', label: { de: Europa, en: Europe } }, { value: '255' }] }
      - { key: sv_maxrate, name: { de: Max. Rate, en: Max rate }, type: NUMBER, default: '0', validation: { integer: true, min: 0 } }
`

func TestParseConfigSchema(t *testing.T) {
	schema, err := ParseConfigSchema([]byte(configSchemaDoc))
	if err != nil {
		t.Fatal(err)
	}
	if schema.Path != "garrysmod/cfg/server.cfg" || len(schema.Categories[0].Fields) != 5 || schema.Categories[0].Fields[3].Values[0].Label.En != "Europe" {
		t.Fatalf("schema %+v", schema)
	}
	if yes, no := schema.BooleanValues(); yes != "1" || no != "0" {
		t.Fatal("cfg booleans")
	}
	if yes, no := SchemaFormatBooleans(SchemaFormatProperties); yes != "true" || no != "false" {
		t.Fatal("properties booleans")
	}
	for name, change := range map[string][2]string{
		"/apiVersion":                       {"apiVersion: 1", "apiVersion: 2"},
		"/path":                             {"path: garrysmod/cfg/server.cfg", "path: /etc/passwd"},
		"/path ":                            {"path: garrysmod/cfg/server.cfg", "path: a/../b"},
		"/path  ":                           {"path: garrysmod/cfg/server.cfg", "path: .cartridge/x"},
		"/path   ":                          {"path: garrysmod/cfg/server.cfg", "path: 'cfg/*.cfg'"},
		"/format":                           {"format: cfg", "format: toml"},
		"/name":                             {"name: server.cfg", "name: ''"},
		"needs en":                          {"{ de: Allgemein, en: General }", "{ de: Allgemein }"},
		"duplicate key":                     {"key: sv_lan", "key: HOSTNAME"},
		"/categories/0/fields/0/key":        {"key: hostname", "key: 'host name'"},
		"/categories/0/fields/2/default":    {"default: '0' }", "default: 'true' }"},
		"/categories/0/fields/3/default":    {"default: '3'", "default: '4'"},
		"/categories/0/fields/4/default":    {"default: '0', validation: { integer: true, min: 0 }", "default: '-1', validation: { integer: true, min: 0 }"},
		"/categories/0/fields/1/values":     {"type: HIDDENSTRING", "type: HIDDENSTRING, values: [{ value: a }]"},
		"/categories/0/fields/1/type":       {"type: HIDDENSTRING", "type: STRINGLIST"},
		"/categories/0/fields/0/validation": {"validation: { maxLength: 64 }", "validation: { min: 1 }"},
		"/categories/0/fields/0/validation/required": {"validation: { maxLength: 64 }", "validation: { required: true }"},
		"invalid config schema":                      {"name: server.cfg", "name: server.cfg\nengine: 2"},
	} {
		doc := strings.Replace(configSchemaDoc, change[0], change[1], 1)
		if doc == configSchemaDoc {
			t.Fatalf("%s: nothing replaced", name)
		}
		if _, err := ParseConfigSchema([]byte(doc)); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseConfigSchemaMatchesTheJSONSchemaTypes(t *testing.T) {
	for name, change := range map[string][2]string{
		"number as default":  {"default: '0' }", "default: 0 }"},
		"number as key":      {"key: sv_lan", "key: 123"},
		"blank name":         {"name: server.cfg", "name: '  '"},
		"empty validation":   {"validation: { maxLength: 64 }", "validation: {}"},
		"values of a string": {"type: HIDDENSTRING", "type: HIDDENSTRING, values: []"},
		"length range":       {"validation: { maxLength: 64 }", "validation: { minLength: 9, maxLength: 3 }"},
	} {
		doc := strings.Replace(configSchemaDoc, change[0], change[1], 1)
		if doc == configSchemaDoc {
			t.Fatalf("%s: nothing replaced", name)
		}
		if _, err := ParseConfigSchema([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestConfigSchemaFormats(t *testing.T) {
	doc := func(head, field string) string {
		return "apiVersion: 1\npath: a/b.conf\n" + head + "\nname: b\ncategories:\n  - name: General\n    fields:\n      - " + field + "\n"
	}
	for name, test := range map[string]struct {
		head, field string
		valid       bool
	}{
		"ini section key":       {"format: ini", "{ key: /Script/Engine.GameSession.MaxPlayers, name: Slots, type: NUMBER }", true},
		"ini booleans":          {"format: ini\nbooleans: { 'true': 'True', 'false': 'False' }", "{ key: ServerSettings.PVP, name: PvP, type: BOOLEAN, default: 'True' }", true},
		"ini wrong boolean":     {"format: ini\nbooleans: { 'true': 'True', 'false': 'False' }", "{ key: ServerSettings.PVP, name: PvP, type: BOOLEAN, default: 'true' }", false},
		"same booleans":         {"format: ini\nbooleans: { 'true': 'x', 'false': 'x' }", "{ key: a.b, name: b, type: BOOLEAN }", false},
		"json path":             {"format: json", "{ key: userGroups.0.password, name: Password, type: HIDDENSTRING }", true},
		"json boolean":          {"format: json", "{ key: a.b, name: b, type: BOOLEAN, default: 'true' }", true},
		"json booleans":         {"format: json\nbooleans: { 'true': 'yes', 'false': 'no' }", "{ key: a.b, name: b, type: BOOLEAN }", false},
		"yaml":                  {"format: yaml", "{ key: listeners.0.motd, name: MOTD, type: STRING }", true},
		"xml predicate":         {"format: xml", "{ key: 'ServerSettings.property[name=ServerName]@value', name: Name, type: STRING }", true},
		"kv delimiter":          {"format: kv\ndelimiter: ' '", "{ key: MaxPlayers, name: Slots, type: NUMBER }", true},
		"kv path key":           {"format: kv", "{ key: 'a b', name: b, type: STRING }", false},
		"delimiter without kv":  {"format: ini\ndelimiter: ':'", "{ key: a.b, name: b, type: STRING }", false},
		"key with a line break": {"format: json", "{ key: \"a\\nb\", name: b, type: STRING }", false},
		"key ends with a space": {"format: json", "{ key: 'a ', name: b, type: STRING }", false},
	} {
		data := []byte(doc(test.head, test.field))
		_, err := ParseConfigSchema(data)
		if (err == nil) != test.valid {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Keys of json, yaml and xml are case-sensitive, those of the other formats are not.
	two := "{ key: a.B, name: b, type: STRING }\n      - { key: a.b, name: b, type: STRING }"
	if _, err := ParseConfigSchema([]byte(doc("format: json", two))); err != nil {
		t.Errorf("json keys differing in case: %v", err)
	}
	if _, err := ParseConfigSchema([]byte(doc("format: ini", two))); err == nil {
		t.Error("ini keys differing in case accepted")
	}
}

func TestConfigSchemaKeysUseConfigPathSyntax(t *testing.T) {
	for format, key := range map[string]string{"json": "a..b", "yaml": ".a", "xml": "A.B["} {
		doc := strings.NewReplacer("path: garrysmod/cfg/server.cfg", "path: server."+format, "format: cfg", "format: "+format,
			"key: hostname", "key: '"+key+"'").Replace(configSchemaDoc)
		if _, err := ParseConfigSchema([]byte(doc)); err == nil || !strings.Contains(err.Error(), "/key") {
			t.Errorf("%s key %q: %v", format, key, err)
		}
	}
}
