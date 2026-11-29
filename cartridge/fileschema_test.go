package cartridge

import (
	"strings"
	"testing"
)

const fileSchemaDoc = `apiVersion: 1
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

func TestParseFileSchema(t *testing.T) {
	schema, err := ParseFileSchema([]byte(fileSchemaDoc))
	if err != nil {
		t.Fatal(err)
	}
	if schema.Path != "garrysmod/cfg/server.cfg" || len(schema.Categories[0].Fields) != 5 || schema.Categories[0].Fields[3].Values[0].Label.En != "Europe" {
		t.Fatalf("schema %+v", schema)
	}
	if yes, no := FileBooleans(FileFormatCfg); yes != "1" || no != "0" {
		t.Fatal("cfg booleans")
	}
	if yes, no := FileBooleans(FileFormatProperties); yes != "true" || no != "false" {
		t.Fatal("properties booleans")
	}
	for name, change := range map[string][2]string{
		"/apiVersion":                       {"apiVersion: 1", "apiVersion: 2"},
		"/path":                             {"path: garrysmod/cfg/server.cfg", "path: /etc/passwd"},
		"/path ":                            {"path: garrysmod/cfg/server.cfg", "path: a/../b"},
		"/path  ":                           {"path: garrysmod/cfg/server.cfg", "path: .cartridge/x"},
		"/path   ":                          {"path: garrysmod/cfg/server.cfg", "path: 'cfg/*.cfg'"},
		"/format":                           {"format: cfg", "format: ini"},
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
		"invalid file schema":                        {"name: server.cfg", "name: server.cfg\nengine: 2"},
	} {
		doc := strings.Replace(fileSchemaDoc, change[0], change[1], 1)
		if doc == fileSchemaDoc {
			t.Fatalf("%s: nothing replaced", name)
		}
		if _, err := ParseFileSchema([]byte(doc)); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseFileSchemaMatchesTheJSONSchemaTypes(t *testing.T) {
	for name, change := range map[string][2]string{
		"number as default":  {"default: '0' }", "default: 0 }"},
		"number as key":      {"key: sv_lan", "key: 123"},
		"blank name":         {"name: server.cfg", "name: '  '"},
		"empty validation":   {"validation: { maxLength: 64 }", "validation: {}"},
		"values of a string": {"type: HIDDENSTRING", "type: HIDDENSTRING, values: []"},
		"length range":       {"validation: { maxLength: 64 }", "validation: { minLength: 9, maxLength: 3 }"},
	} {
		doc := strings.Replace(fileSchemaDoc, change[0], change[1], 1)
		if doc == fileSchemaDoc {
			t.Fatalf("%s: nothing replaced", name)
		}
		if _, err := ParseFileSchema([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
