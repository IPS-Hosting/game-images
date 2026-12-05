package cartridge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const base = `
apiVersion: 1
short: testgame
name: Test
ports:
  - { identifier: game, protocol: UDP, default: 2456 }
settings:
  - { key: name, name: Name, type: STRING, default: My Server }
  - { key: password, name: Passwort, type: HIDDENSTRING }
  - { key: crossplay, name: Crossplay, type: BOOLEAN, default: '0' }
`

// withRun appends a run section with the test image and the given extra lines (indented
// by two spaces).
func withRun(doc string, run string) string {
	return doc + "run:\n  image: ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000\n" + run
}

func mustParse(t *testing.T, doc string) *Definition {
	t.Helper()
	definition, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, doc)
	}
	return definition
}

// expectError parses doc and checks that the error contains every fragment.
func expectError(t *testing.T, doc string, fragments ...string) {
	t.Helper()
	_, err := Parse([]byte(doc))
	if err == nil {
		t.Fatalf("expected an error containing %q\n%s", fragments, doc)
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("error does not contain %q:\n%v", fragment, err)
		}
	}
}

func render(t *testing.T, d *Definition, settings map[string]string) *StartPlan {
	t.Helper()
	values := DefaultValues(d)
	for key, value := range settings {
		values.Settings[key] = value
	}
	plan, err := Render(d, values)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return plan
}

func renderInstall(t *testing.T, d *Definition, settings map[string]string) *InstallPlan {
	t.Helper()
	values := DefaultValues(d)
	for key, value := range settings {
		values.Settings[key] = value
	}
	plan, err := RenderInstall(d, values, InstallOptions{})
	if err != nil {
		t.Fatalf("render install: %v", err)
	}
	return plan
}

func ptr[T any](value T) *T { return &value }

// --- run, exec, shell -------------------------------------------------------------------

func TestPlainArgsKeepEmptyValues(t *testing.T) {
	d := mustParse(t, withRun(base, `  exec: [./server, -password, '{{ .Setting "password" }}', -savedir, data]
`))
	want := []string{"./server", "-password", "", "-savedir", "data"}
	if got := render(t, d, nil).Command; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestObjectArgsWithConditions(t *testing.T) {
	d := mustParse(t, withRun(base, `  exec:
    - ./server
    - arg: -crossplay
      when: { setting: crossplay, truthy: true }
    - arg: -password
      value: '{{ .Setting "password" }}'
    - arg: -name
      value: '{{ .Setting "name" }}'
`))
	if got, want := render(t, d, nil).Command, []string{"./server", "-name", "My Server"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("defaults: got %q, want %q", got, want)
	}
	got := render(t, d, map[string]string{"crossplay": "1", "password": "secret"}).Command
	want := []string{"./server", "-crossplay", "-password", "secret", "-name", "My Server"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("set: got %q, want %q", got, want)
	}
}

func TestShellStartAndEnv(t *testing.T) {
	d := mustParse(t, withRun(base, `  env:
    NAME: '{{ .Setting "name" }}'
  shell: exec ./server -name "$NAME"
`))
	plan := render(t, d, map[string]string{"name": `x"; rm -rf /`})
	if plan.Command[0] != "/bin/sh" || plan.Command[2] != `exec ./server -name "$NAME"` {
		t.Fatalf("unexpected command %q", plan.Command)
	}
	if plan.Env["NAME"] != `x"; rm -rf /` {
		t.Fatalf("setting must reach the shell via env only, got %q", plan.Env["NAME"])
	}
	if plan.Env["HOME"] != DefaultDataPath || plan.Env["IPS_PORT_GAME"] != "2456" {
		t.Fatalf("missing engine env: %v", plan.Env)
	}
}

func TestExecAndShellExclusive(t *testing.T) {
	expectError(t, withRun(base, "  exec: [./a]\n  shell: ./b\n"), "mutually exclusive")
}

func TestRenderedArgsAndSecretsStayVerbatim(t *testing.T) {
	d := mustParse(t, withRun(base, `  exec:
    - '{{ .Setting "password" }}'
    - arg: -name
      value: '{{ .Setting "name" }}'
`))
	got := render(t, d, map[string]string{"password": " secret ", "name": " "}).Command
	if want := []string{" secret ", "-name", " "}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMachineIDAndTmpfs(t *testing.T) {
	d := mustParse(t, withRun(base, "  machineId: true\n  tmpfs: [/tmp, /run/wine]\n"))
	plan := render(t, d, nil)
	if !plan.MachineID || !reflect.DeepEqual(plan.Tmpfs, []string{"/tmp", "/run/wine"}) {
		t.Fatalf("unexpected plan: machineId=%v tmpfs=%v", plan.MachineID, plan.Tmpfs)
	}
	for tmpfs, fragment := range map[string]string{
		"[/]":                                  "must be /tmp",
		"[/ips]":                               "must be /tmp",
		"[/home/ips-hosting/cache]":            "must be /tmp",
		"[/usr]":                               "must be /tmp",
		"[/lib]":                               "must be /tmp",
		"[/runner]":                            "must be /tmp",
		"[/tmpx]":                              "must be /tmp",
		"[tmp]":                                "clean absolute path",
		"[/tmp/../etc]":                        "clean absolute path",
		"[/tmp, /tmp]":                         "duplicate",
		"[/dev/shm]":                           "must be /tmp",
		"[/etc]":                               "must be /tmp",
		"[/a, /b, /c, /d, /e, /f, /g, /h, /i]": "at most 8",
	} {
		expectError(t, withRun(base, "  tmpfs: "+tmpfs+"\n"), "/run/tmpfs", fragment)
	}
}

// --- strict parsing -----------------------------------------------------------------------

func TestStrictParseRejectsUnknownFields(t *testing.T) {
	cases := map[string]string{
		"top level":       withRun(base, "") + "futureField: true\n",
		"nested":          withRun(base, "  mounts: []\n"),
		"i18n object":     strings.Replace(withRun(base, ""), "name: Test", "name: { de: Test, fr: Essai }", 1),
		"arg object":      withRun(base, "  exec: [{ arg: -x, valeu: y }]\n"),
		"condition":       withRun(base, "  exec: [{ arg: -x, when: { setting: name, equalz: y } }]\n"),
		"removed field":   withRun(base, "") + "requires: { engine: 1 }\n",
		"http query url":  withRun(base, "") + "query: { protocol: http, port: game, path: /, url: 'http://x' }\n",
		"container stage": withRun(base, "") + "install: [{ kind: container, image: 'ipshosting/x:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000', args: [a] }]\n",
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc)); err == nil {
				t.Fatalf("must be rejected:\n%s", doc)
			}
		})
	}
}

func TestStructuralChecksWithoutSchema(t *testing.T) {
	expectError(t, base, "/run", "image or imageVariants")
	expectError(t, withRun(strings.Replace(base, "short: testgame", "short: Test-Game", 1), ""), "/short")
	expectError(t, withRun(base, "  console: { via: telnet }\n"), "/run/console/via")
	expectError(t, withRun(base, "")+"install: [{ kind: steamcmd, appId: 1, url: 'https://x' }]\n", "another stage kind")
	expectError(t, withRun(base, "")+"hooks: { preStart: [{ ensureDir: { path: a }, symlink: { target: a, link: b } }] }\n", "exactly one operation")
}

// --- templates ------------------------------------------------------------------------------

func TestTemplateChecks(t *testing.T) {
	expectError(t, withRun(base, `  exec: ['{{ .Setting "nope" }}']`+"\n"), `undeclared setting "nope"`)
	expectError(t, withRun(base, `  exec: ['{{ (.Port "missing").Container }}']`+"\n"), `undeclared port "missing"`)
	expectError(t, withRun(base, `  exec: ['{{ call .Server }}']`+"\n"), "not allowed")
	for _, tmpl := range []string{`{{define "x"}}{{html "t"}}{{end}}{{template "x"}}`, `{{block "x" .}}{{html "t"}}{{end}}`} {
		expectError(t, withRun(base, "  exec: ['"+tmpl+"']\n"), "not allowed")
	}
	expectError(t, withRun(base, `  exec: ['{{ with .Port "game" }}{{ $.SettingValue "name" }}{{ end }}']`+"\n"), "not part of the template context")

	d := mustParse(t, withRun(base, `  exec: ['{{ with .Port "game" }}{{ .Container }}/{{ $.Setting "name" }}{{ end }}']`+"\n"))
	if got := render(t, d, nil).Command; !reflect.DeepEqual(got, []string{"2456/My Server"}) {
		t.Fatalf("got %q", got)
	}
}

func TestTemplatesOnlyInValueFields(t *testing.T) {
	expectError(t, withRun(base, "")+"config: [{ path: '{{ .Setting \"name\" }}.cfg', format: kv, values: { a: b } }]\n", "templates are not allowed")
	expectError(t, withRun(base, "  workingDir: '{{ .Setting \"name\" }}'\n"), "templates are not allowed")
	expectError(t, strings.Replace(withRun(base, ""), "ipshosting/runtime-test:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000", `'{{ .Setting "name" }}'`, 1), "/run/image")
}

// --- paths, config ------------------------------------------------------------------------

func TestPathEscape(t *testing.T) {
	expectError(t, withRun(base, "")+"config: [{ path: ../../etc/passwd, format: kv, values: { a: b } }]\n", "escapes the data directory")
	d := mustParse(t, withRun(base, "")+"hooks: { preStart: [{ ensureDir: { path: 'saves/{{ .Setting \"name\" }}' } }] }\n")
	values := DefaultValues(d)
	values.Settings["name"] = "../../.."
	if _, err := Render(d, values); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("expected escape error, got %v", err)
	}
}

func TestConfigValuesRejectLineBreaks(t *testing.T) {
	d := mustParse(t, withRun(base, "")+"config: [{ path: server.properties, format: properties, values: { motd: '{{ .Setting \"name\" }}' } }]\n")
	values := DefaultValues(d)
	values.Settings["name"] = "A\nrcon.password=x"
	if _, err := Render(d, values); err == nil || !strings.Contains(err.Error(), "line breaks") {
		t.Fatalf("expected line break error, got %v", err)
	}
}

func TestConfigWhen(t *testing.T) {
	d := mustParse(t, withRun(base, "")+"config: [{ path: a.cfg, format: kv, values: { a: b }, when: { setting: crossplay, equals: '1' } }]\n")
	if len(render(t, d, nil).Config) != 0 || len(render(t, d, map[string]string{"crossplay": "1"}).Config) != 1 {
		t.Fatalf("config when not applied")
	}
}

func TestLinesPrefixEnforced(t *testing.T) {
	// A rendered line must keep its prefix, otherwise it would be appended on every start.
	expectError(t, withRun(base, "")+"config: [{ path: a.cfg, format: lines, values: { 'name=': '{{ .Setting \"name\" }}' } }]\n", "must start with its prefix")
}

// --- conditions -----------------------------------------------------------------------------

func TestEvalCondition(t *testing.T) {
	settings := map[string]string{"a": "Hello", "b": "0", "c": "", "name": "My hello server", "list": "x"}
	cases := []struct {
		condition Condition
		want      bool
	}{
		{Condition{Setting: "a", Equals: ptr("Hello")}, true},
		{Condition{Setting: "a", Equals: ptr("hello")}, false},
		{Condition{Setting: "a", NotEquals: ptr("")}, true},
		{Condition{Setting: "c", NotEquals: ptr("")}, false},
		{Condition{Setting: "missing", Equals: ptr("")}, true},
		{Condition{Setting: "a", In: []string{"x", "Hello"}}, true},
		{Condition{Setting: "a", In: []string{"x"}}, false},
		{Condition{Setting: "a", Truthy: ptr(true)}, true},
		{Condition{Setting: "b", Truthy: ptr(true)}, false},
		{Condition{Setting: "b", Truthy: ptr(false)}, true},
		{Condition{Setting: "c", Truthy: ptr(false)}, true},
		{Condition{Setting: "a", MinLength: ptr(5)}, true},
		{Condition{Setting: "a", MinLength: ptr(6)}, false},
		{Condition{Setting: "a", MaxLength: ptr(5)}, true},
		{Condition{Setting: "a", MaxLength: ptr(4)}, false},
		{Condition{Setting: "a", Matches: ptr("^H.l+o$")}, true},
		{Condition{Setting: "a", Matches: ptr("^x")}, false},
		{Condition{Setting: "a", NotContains: "name"}, false}, // case-insensitive: "hello" is in the name
		{Condition{Setting: "list", NotContains: "name"}, true},
		{Condition{Setting: "c", NotContains: "name"}, true}, // empty never matches
		{Condition{All: []Condition{{Setting: "a", Truthy: ptr(true)}, {Setting: "b", Equals: ptr("0")}}}, true},
		{Condition{All: []Condition{{Setting: "a", Truthy: ptr(true)}, {Setting: "b", Truthy: ptr(true)}}}, false},
		{Condition{Any: []Condition{{Setting: "b", Truthy: ptr(true)}, {Setting: "a", Equals: ptr("Hello")}}}, true},
		{Condition{Any: []Condition{{Setting: "b", Truthy: ptr(true)}, {Setting: "c", Truthy: ptr(true)}}}, false},
		{Condition{Not: &Condition{Setting: "a", Truthy: ptr(true)}}, false},
	}
	for i, c := range cases {
		if got := EvalCondition(c.condition, settings); got != c.want {
			t.Errorf("case %d %+v: got %v, want %v", i, c.condition, got, c.want)
		}
	}
	for value, want := range map[string]bool{"": false, " 0 ": false, "FALSE": false, "false": false, "1": true, "no": true, "x": true} {
		if Truthy(value) != want {
			t.Errorf("Truthy(%q) != %v", value, want)
		}
	}
}

func TestConditionValidation(t *testing.T) {
	for when, fragment := range map[string]string{
		"{ setting: name, equals: a, notEquals: b }":                "exactly one operator",
		"{ setting: name }":                                         "exactly one operator",
		"{ equals: a }":                                             "needs a setting",
		"{ setting: nope, equals: a }":                              `undeclared setting "nope"`,
		"{ setting: name, notContains: nope }":                      `undeclared setting "nope"`,
		"{ setting: name, matches: '(' }":                           "invalid regular expression",
		"{ setting: name, in: [] }":                                 "must have 1 to 64 items",
		"{ setting: name, all: [{ setting: name, truthy: true }] }": "not allowed with all",
		"{ setting: name, not: { setting: name, truthy: true } }":   "not allowed with not",
	} {
		expectError(t, withRun(base, "  exec: [{ arg: -x, when: "+when+" }]\n"), "/run/exec/0/when", fragment)
	}
	expectError(t, withRun(base, "  exec: [{ arg: -x, when: { all: [] } }]\n"), "/run/exec/0/when/all", "must have 1 to 16 items")
	deep := strings.Repeat("{ not: ", 9) + "{ setting: name, truthy: true }" + strings.Repeat(" }", 9)
	expectError(t, withRun(base, "  exec: [{ arg: -x, when: "+deep+" }]\n"), "nested deeper")
}

func TestConditionsEverywhere(t *testing.T) {
	d := mustParse(t, withRun(base, "")+`
install:
  - kind: download
    url: https://example.com/a.zip
    checksum: sha256:0000000000000000000000000000000000000000000000000000000000000000
    when: { setting: crossplay, truthy: true }
hooks:
  preStart:
    - ensureDir: { path: mods }
      when: { any: [{ setting: crossplay, truthy: true }, { setting: name, equals: modded }] }
preconditions:
  - check: { setting: password, minLength: 5 }
    message: zu kurz
  - check: { setting: password, notContains: name }
    message: im Namen
    severity: warning
`)
	d.Settings[0].VisibleWhen = &Condition{Setting: "crossplay", Truthy: ptr(true)}
	if n := len(renderInstall(t, d, nil).Stages); n != 0 {
		t.Fatalf("stage when ignored: %d stages", n)
	}
	if n := len(renderInstall(t, d, map[string]string{"crossplay": "1"}).Stages); n != 1 {
		t.Fatalf("stage when ignored: %d stages", n)
	}
	if len(render(t, d, map[string]string{"name": "modded"}).PreStart) != 1 || len(render(t, d, nil).PreStart) != 0 {
		t.Fatalf("hook when ignored")
	}
	plan := render(t, d, map[string]string{"password": "Serv", "name": "My Server"})
	if len(plan.Blocking()) != 1 || plan.Blocking()[0].Message.De != "zu kurz" || plan.Preconditions[1].Passed {
		t.Fatalf("unexpected preconditions: %+v", plan.Preconditions)
	}
	expectError(t, withRun(base, "")+"preconditions: [{ check: '{{ true }}', message: x }]\n", "must be an object")
}

// --- settings ------------------------------------------------------------------------------

func TestValidateValue(t *testing.T) {
	number := Setting{Type: SettingNumber, Validation: &Validation{Min: ptr(1.0), Max: ptr(64.0), Integer: true}}
	text := Setting{Type: SettingString, Validation: &Validation{Required: true, MinLength: ptr(3), MaxLength: ptr(5), Pattern: "[a-zä]+"}}
	enum := Setting{Type: SettingStringEnum, Values: []SettingValue{{Value: "a"}, {Value: "b"}}}
	cases := []struct {
		setting Setting
		value   string
		ok      bool
	}{
		{number, "", true}, // not required
		{number, "1", true},
		{number, "64", true},
		{number, "0", false},
		{number, "65", false},
		{number, "1.5", false},
		{number, "abc", false},
		{text, "", false},
		{text, "äbc", true},
		{text, "ab", false},
		{text, "abcdef", false},
		{text, "abC", false}, // pattern must match the whole value
		{enum, "a", true},
		{enum, "c", false},
		{Setting{Type: SettingStringEnum, ValuesSource: "versions"}, "any", true},
		{Setting{Type: SettingBoolean}, "1", true},
		{Setting{Type: SettingBoolean}, "true", false},
		{Setting{Type: SettingStringList}, `["a"]`, true},
		{Setting{Type: SettingStringList}, `a`, false},
		{Setting{Type: SettingNumberEnum, Values: []SettingValue{{Value: "1"}}}, "1", true},
	}
	for i, c := range cases {
		if err := ValidateValue(c.setting, c.value); (err == nil) != c.ok {
			t.Errorf("case %d (%q): got %v, want ok=%v", i, c.value, err, c.ok)
		}
	}
}

func TestValidationRulesFitType(t *testing.T) {
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, validation: { min: 1 } }\n", ""), "NUMBER and NUMBERENUM")
	expectError(t, withRun(base+"  - { key: x, name: X, type: NUMBER, validation: { maxLength: 1 } }\n", ""), "STRINGENUM settings only")
	expectError(t, withRun(base+"  - { key: x, name: X, type: BOOLEAN, validation: { pattern: '0' } }\n", ""), "STRINGENUM settings only")
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRINGLIST, validation: { maxLength: 9 } }\n", ""), "STRINGENUM settings only")
	expectError(t, withRun(base+"  - { key: x, name: X, type: NUMBER, default: '0', validation: { min: 1 } }\n", ""), "/settings/3/default", "at least 1")
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, validation: { pattern: '(' } }\n", ""), "invalid regular expression")
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, validation: 'string|max:5' }\n", ""), "must be an object")
}

func TestGenerate(t *testing.T) {
	d := mustParse(t, withRun(base+"  - { key: token, name: Token, type: HIDDENSTRING, generate: { length: 32 } }\n", ""))
	if g := d.Setting("token").Generate; g.Charset != CharsetAlnum || g.Length != 32 {
		t.Fatalf("unexpected generate %+v", g)
	}
	mustParse(t, withRun(base+"  - { key: token, name: Token, type: STRING, default: '', generate: { length: 8, charset: hex } }\n", ""))
	expectError(t, withRun(base+"  - { key: token, name: Token, type: HIDDENSTRING, default: x, generate: { length: 8 } }\n", ""), "must not have a default")
	expectError(t, withRun(base+"  - { key: token, name: Token, type: NUMBER, generate: { length: 8 } }\n", ""), "only STRING and HIDDENSTRING")
	expectError(t, withRun(base+"  - { key: token, name: Token, type: STRING, generate: { length: 8, charset: base64 } }\n", ""), "/generate/charset")
	expectError(t, withRun(base+"  - { key: token, name: Token, type: STRING, validation: { maxLength: 4 }, generate: { length: 8 } }\n", ""), "minLength/maxLength")
}

func TestCategories(t *testing.T) {
	d := mustParse(t, withRun(base+"  - { key: x, name: X, type: STRING, category: steamBeta }\n", ""))
	if d.Settings[0].Category != CategoryGeneral || d.Setting("x").Category != "steamBeta" {
		t.Fatalf("unexpected categories")
	}
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, category: Allgemein }\n", ""), `unknown category "Allgemein"`)
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, sortOrder: 1 }\n", ""), "invalid definition")
}

func TestSettingKeysCaseInsensitiveUnique(t *testing.T) {
	expectError(t, withRun(base+"  - { key: Name, name: Name2, type: STRING }\n", ""), "case-insensitively")
}

func TestI18nShorthand(t *testing.T) {
	d := mustParse(t, strings.Replace(withRun(base, ""), "name: Test", "name: { de: Test DE, en: Test EN }", 1))
	if d.Name.Text("en") != "Test EN" || d.Name.Text("de") != "Test DE" {
		t.Fatalf("unexpected i18n %+v", d.Name)
	}
	// A plain string is the same text in both languages.
	if name := d.Settings[0].Name; name.De != "Name" || name.En != "Name" {
		t.Fatalf("plain string %+v", name)
	}
	// A mapping needs both languages.
	expectError(t, strings.Replace(withRun(base, ""), "name: Test", "name: { de: Test }", 1), "needs en")
}

// --- images -------------------------------------------------------------------------------

const digest = "@sha256:c851b055fa784608244b9e494ada4af421f78001e42e71bf5aa73ded2b321ad1"

func TestImageAllowlist(t *testing.T) {
	cases := map[string]bool{
		"ipshosting/runtime-steam:2026.11.30" + digest:      true,
		"ghcr.io/ips-hosting/mirror/games:valheim" + digest: true,
		"ipshosting/runtime-steam:v1":                       false, // own images need a digest too
		"ipshosting/runtime-steam" + digest:                 false, // and a tag
		"ghcr.io/parkervcp/games:valheim" + digest:          true,
		"ghcr.io/parkervcp/games:valheim":                   false, // external images need a digest
		"evil.example.com/miner:latest":                     false,
		"ubuntu:24.04" + digest:                             true,
	}
	for image, ok := range cases {
		if err := CheckImage(image); (err == nil) != ok {
			t.Errorf("%s: got %v, want ok=%v", image, err, ok)
		}
	}
}

func TestImageVariants(t *testing.T) {
	enum := base + "  - { key: java, name: Java, type: STRINGENUM, default: '21', values: [{ value: '17' }, { value: '21' }] }\n"
	variants := "run:\n  imageVariants:\n    setting: java\n    images:\n      '17': ipshosting/java:17" + digest + "\n      '21': ghcr.io/parkervcp/yolks:java_21" + digest + "\n"
	d := mustParse(t, enum+variants)
	if got := render(t, d, nil).Image; got != "ghcr.io/parkervcp/yolks:java_21"+digest {
		t.Fatalf("default variant: got %s", got)
	}
	if got := render(t, d, map[string]string{"java": "17"}).Image; got != "ipshosting/java:17"+digest {
		t.Fatalf("variant 17: got %s", got)
	}
	if got := d.Images(); len(got) != 2 {
		t.Fatalf("Images: %v", got)
	}
	expectError(t, enum+strings.Replace(variants, "'17'", "'11'", 1), "must equal the values")
	expectError(t, enum+strings.Replace(variants, "ipshosting/java:17"+digest, "ghcr.io/parkervcp/yolks:java_17", 1), "must be pinned")
	expectError(t, enum+strings.Replace(variants, "setting: java", "setting: name", 1), "must be of type STRINGENUM")
	expectError(t, enum+strings.Replace(variants, "run:\n", "run:\n  image: ipshosting/x:v1@sha256:0000000000000000000000000000000000000000000000000000000000000000\n", 1), "mutually exclusive")
	expectError(t, base+"  - { key: java, name: Java, type: STRINGENUM, valuesSource: javaVersions }\n"+variants, "no valuesSource")
}

// --- install ------------------------------------------------------------------------------

const betaSettings = "  - { key: betaBranch, name: Beta, type: STRING, default: public, category: steamBeta }\n" +
	"  - { key: betaPassword, name: Beta-Passwort, type: HIDDENSTRING, category: steamBeta }\n"

func TestSteamcmdRunscript(t *testing.T) {
	d := mustParse(t, withRun(base+"  - { key: branch, name: Branch, type: STRING, default: public }\n", "")+`
install:
  - kind: steamcmd
    appId: 896660
    login: host
    branch: '{{ .Setting "branch" }}'
`)
	values := DefaultValues(d)
	values.Settings["branch"] = " beta "
	plan, err := RenderInstall(d, values, InstallOptions{Validate: true})
	if err != nil {
		t.Fatal(err)
	}
	stage := plan.Stages[0]
	if strings.Join(stage.Command, " ") != "steamcmd +runscript "+SteamcmdRunscriptPath {
		t.Fatalf("credentials must not be in argv: %q", stage.Command)
	}
	if stage.Env["HOME"] != SteamHomePath {
		t.Fatalf("steamcmd HOME must be private, got %q", stage.Env["HOME"])
	}
	if _, err := stage.Steamcmd.Runscript("", ""); err == nil {
		t.Fatalf("host login without credentials must fail")
	}
	script, err := stage.Steamcmd.Runscript("user", "p a s s")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`force_install_dir "/home/ips-hosting"`, `login "user" "p a s s"`, `app_update 896660 -beta "beta" validate`, "quit"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %q in runscript:\n%s", want, script)
		}
	}
	if _, err := stage.Steamcmd.Runscript("user", `pa"ss`); err == nil {
		t.Fatalf("quotes in credentials must be rejected")
	}
}

func TestSteamcmdBeta(t *testing.T) {
	d := mustParse(t, withRun(base+betaSettings, "")+`
install:
  - kind: steamcmd
    appId: 1
    beta: { branchSetting: betaBranch, passwordSetting: betaPassword }
`)
	for _, c := range []struct{ branch, password, wantBranch, wantPassword string }{
		{"public", "secret", "", ""},
		{"", "secret", "", ""},
		{"experimental", "", "experimental", ""},
		{"experimental", " secret ", "experimental", " secret "},
	} {
		stage := renderInstall(t, d, map[string]string{"betaBranch": c.branch, "betaPassword": c.password}).Stages[0].Steamcmd
		if stage.Branch != c.wantBranch || stage.BranchPassword != c.wantPassword {
			t.Errorf("%+v: got branch %q password %q", c, stage.Branch, stage.BranchPassword)
		}
	}
	expectError(t, withRun(base+betaSettings, "")+"install: [{ kind: steamcmd, appId: 1, branch: x, beta: { branchSetting: betaBranch } }]\n", "mutually exclusive")
	expectError(t, withRun(base+betaSettings, "")+"install: [{ kind: steamcmd, appId: 1, beta: { branchSetting: betaBranch, passwordSetting: name } }]\n", "HIDDENSTRING")
	expectError(t, withRun(base+betaSettings, "")+"install: [{ kind: steamcmd, appId: 1, beta: { branchSetting: crossplay } }]\n", "STRING or STRINGENUM")
}

func TestSteamSDKHooks(t *testing.T) {
	d := mustParse(t, withRun(base, "")+`
install:
  - kind: steamcmd
    appId: 1
    dir: server
    steamSdk: true
  - kind: steamcmd
    appId: 2
    steamSdk: true
    when: { setting: crossplay, truthy: true }
hooks:
  postInstall:
    - ensureDir: { path: saves }
`)
	want := []PlanHookOp{
		{EnsureDir: &EnsureDir{Path: ".steam/sdk64"}},
		{Symlink: &Symlink{Target: "server/linux64/steamclient.so", Link: ".steam/sdk64/steamclient.so"}},
		{EnsureDir: &EnsureDir{Path: ".steam/sdk32"}},
		{Symlink: &Symlink{Target: "server/steamclient.so", Link: ".steam/sdk32/steamclient.so"}},
		{EnsureDir: &EnsureDir{Path: "saves"}},
	}
	if got := renderInstall(t, d, nil).PostInstall; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := renderInstall(t, d, map[string]string{"crossplay": "1"}).PostInstall; len(got) != 9 || got[5].Symlink.Target != "linux64/steamclient.so" {
		t.Fatalf("second stage: got %+v", got)
	}
}

func TestLoginHostExcludesScripts(t *testing.T) {
	script := "  - { kind: script, shell: 'echo hi' }\n"
	expectError(t, withRun(base, "")+"install:\n  - { kind: steamcmd, appId: 1, login: host }\n"+script, "login: host")
	expectError(t, withRun(base+"  - { key: mods, name: Mods, type: STRINGLIST }\n", "")+"mods: [{ provider: steamworkshop, settings: [mods], dir: mods, steamworkshop: { appId: 1, login: host } }]\ninstall:\n  - { kind: steamcmd, appId: 1 }\n"+script, "login: host")
	mustParse(t, withRun(base, "")+"install:\n  - { kind: steamcmd, appId: 1 }\n"+script)

	// A download could place a preloaded library or a replaced binary that steamcmd then runs with the credentials.
	download := "  - { kind: download, url: 'https://example.com/a.so', checksum: sha256:0000000000000000000000000000000000000000000000000000000000000000 }\n"
	expectError(t, withRun(base, "")+"install:\n"+download+"  - { kind: steamcmd, appId: 1, login: host }\n", "login: host")
	mustParse(t, withRun(base, "")+"install:\n"+download+"  - { kind: steamcmd, appId: 1 }\n")
}

func TestDataPathAndPortsStayOutOfSystemPlaces(t *testing.T) {
	for _, dataPath := range []string{"/home/container", "/home/ips-hosting", "/data", "/data/x", "/server", "/srv/game"} {
		mustParse(t, withRun(base, "  dataPath: "+dataPath+"\n"))
	}
	for _, dataPath := range []string{"/", "/ips", "/etc", "/usr", "/usr/local/bin", "/opt/steamcmd", "/home", "/srv", "/root", "/tmp", "/lib", "/dataset", "/home/../etc"} {
		expectError(t, withRun(base, "  dataPath: "+dataPath+"\n"), "/run/dataPath")
	}
	for _, port := range []string{"22", "53", "443", "1023"} {
		expectError(t, strings.Replace(base, "default: 2456", "default: "+port, 1), "/ports/0/default", "1024")
	}
}

func TestDownloadStage(t *testing.T) {
	stage := "install: [{ kind: download, url: %s, checksum: sha256:0000000000000000000000000000000000000000000000000000000000000000 }]\n"
	mustParse(t, withRun(base, "")+strings.Replace(stage, "%s", "https://example.com/a.zip", 1))
	expectError(t, withRun(base, "")+strings.Replace(stage, "%s", "http://example.com/a.zip", 1), "https URL")
	expectError(t, withRun(base, "")+strings.Replace(stage, "%s", `'https://example.com/{{ .Setting "name" }}.zip'`, 1), "templates are not allowed")
	expectError(t, withRun(base, "")+"install: [{ kind: download, url: 'https://example.com/a.zip' }]\n", "/install/0/checksum")
}

// --- query, flags ---------------------------------------------------------------------------

func TestHTTPQuery(t *testing.T) {
	d := mustParse(t, withRun(base, "")+"query: { protocol: http, port: game, path: /status, scheme: https, insecure: true, paths: { players: players.online, map: world } }\n")
	q := render(t, d, nil).Query
	if q.Port == nil || q.Port.Exposed != 2456 || q.Path != "/status" || q.Scheme != "https" || !q.Insecure || q.Paths.Players != "players.online" {
		t.Fatalf("unexpected query %+v", q)
	}
	if q := render(t, mustParse(t, withRun(base, "")+"query: { protocol: http, port: game, path: / }\n"), nil).Query; q.Scheme != "http" {
		t.Fatalf("default scheme: %+v", q)
	}
	expectError(t, withRun(base, "")+"query: { protocol: http, port: game, path: /, insecure: true }\n", "scheme https only")
	expectError(t, withRun(base, "")+"query: { protocol: http, port: game, path: status }\n", "/query/path")
	expectError(t, withRun(base, "")+"query: { protocol: http, path: / }\n", "/query/port")
	expectError(t, withRun(base, "")+"query: { protocol: a2s, port: game, path: / }\n", "not allowed for protocol a2s")
}

func TestEffectiveFlags(t *testing.T) {
	cases := []struct {
		extra string
		want  PanelFlags
	}{
		{"", PanelFlags{ConsoleCommands: true}},
		{"steamAppId: 1\nquery: { protocol: a2s, port: game }\n", PanelFlags{ShowMap: true, ShowPlayerCount: true, SteamConnect: true, ConsoleCommands: true}},
		{"query: { protocol: a2s, port: game }\nflags: { showMap: false }\n", PanelFlags{ShowPlayerCount: true, ConsoleCommands: true}},
		{"query: { protocol: minecraft, port: game }\n", PanelFlags{ShowPlayerCount: true, ConsoleCommands: true}},
		{"query: { protocol: http, port: game, path: /, paths: { map: m } }\n", PanelFlags{ShowMap: true, ShowPlayerCount: true, ConsoleCommands: true}},
		{"query: { protocol: rcon, port: game, passwordSetting: password, command: status, pattern: 'map (?P<map>\\S+)' }\n", PanelFlags{ShowMap: true, ShowPlayerCount: true, ConsoleCommands: true}},
		{"players: { joinPattern: joined }\n", PanelFlags{ShowPlayerCount: true, ConsoleCommands: true}},
		{"install: [{ kind: steamcmd, appId: 1 }]\nflags: { consoleCommands: false }\n", PanelFlags{Installable: true}},
	}
	for i, c := range cases {
		if got := EffectiveFlags(mustParse(t, withRun(base, "")+c.extra)); got != c.want {
			t.Errorf("case %d: got %+v, want %+v", i, got, c.want)
		}
	}
	expectError(t, withRun(base, "  console: { via: none }\n")+"flags: { consoleCommands: true }\n", "console channel")
	expectError(t, withRun(base, "")+"flags: { installable: true }\n", "invalid definition")
}

// --- versioned fields ------------------------------------------------------------------------

func TestVersionedFields(t *testing.T) {
	doc := withRun(base, "  tmpfs: [/tmp]\n") + "install: [{ kind: steamcmd, appId: 1, steamSdk: true }]\n"
	mustParse(t, doc)
	saved := VersionedFields
	t.Cleanup(func() { VersionedFields = saved })
	// A field of a later apiVersion is rejected in a definition that declares an earlier one.
	VersionedFields = append(slicesClone(saved), VersionedField{Path: "/install/*/steamSdk", Since: 2}, VersionedField{Path: "/run/env/~1x", Since: 3})
	expectError(t, doc, "/install/0/steamSdk", "needs apiVersion 2")
	if !matchPointer("/run/env/~1x", []string{"run", "env", "/x"}) || matchPointer("/install/*", []string{"install"}) {
		t.Fatalf("pointer matching")
	}
	if got := pointerString([]string{"run", "env", "a/b~c"}); got != "/run/env/a~1b~0c" {
		t.Fatalf("pointer %q", got)
	}
	for _, field := range saved {
		if field.Since > APIVersion || field.Since < 2 {
			t.Errorf("field %s: apiVersion %d, this module implements %d", field.Path, field.Since, APIVersion)
		}
	}
	// A definition of a newer apiVersion than this module implements is rejected.
	expectError(t, strings.Replace(doc, "apiVersion: 1", "apiVersion: 2", 1), "/apiVersion")
}

func slicesClone[T any](s []T) []T { return append([]T(nil), s...) }

// TestGeneratedFiles fails when the generated JSON files are stale (run go generate).
func TestGeneratedFiles(t *testing.T) {
	for file, want := range map[string][]byte{
		"schema/categories.v1.json": CategoriesJSON(),
	} {
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run go generate", file)
		}
	}
}

// --- misc -----------------------------------------------------------------------------------

func TestProtectedFiles(t *testing.T) {
	mustParse(t, withRun(base, "")+"protectedFiles: [{ path: /server.bin, readOnly: true }, { path: 'secrets/**', hidden: true }]\n")
	expectError(t, withRun(base, "")+"protectedFiles: [{ path: /server.bin }]\n", "readOnly or hidden")
	expectError(t, withRun(base, "")+"protectedFiles: [{ path: ../x, readOnly: true }]\n", "inside the data directory")
	expectError(t, withRun(base, "")+"filePermissions: [{ match: /x, allowWrite: false }]\n", "invalid definition")
}

func TestSources(t *testing.T) {
	mustParse(t, withRun(base, "")+"sources: [{ kind: manual }, { kind: egg, ref: a@b:c, license: MIT, converter: egg2cartridge@0.1.0, importedSha256: "+strings.Repeat("a", 64)+" }]\n")
	expectError(t, withRun(base, "")+"sources: [{ kind: egg }]\n", "need ref and license")
	expectError(t, withRun(base, "")+"sources: [{ kind: manual, converter: x }]\n", "name@version")
}

func TestPortEnvNameCollision(t *testing.T) {
	doc := strings.Replace(base, "ports:\n", "ports:\n  - { identifier: game_exposed, protocol: UDP, default: 2457 }\n", 1)
	expectError(t, withRun(doc, ""), "IPS_PORT_GAME_EXPOSED")
}

func TestConnectPort(t *testing.T) {
	// Another port is the connect port only when the port game is not.
	doc := strings.Replace(base, "ports:\n", "ports:\n  - { identifier: proxy, protocol: TCP, default: 25577, connect: true }\n", 1)
	expectError(t, withRun(doc, "  exec: [./server]\n"), "only one port can be the connect port")
	d := mustParse(t, withRun(strings.Replace(doc, "{ identifier: game, protocol: UDP, default: 2456 }",
		"{ identifier: game, protocol: UDP, default: 2456, connect: false }", 1), "  exec: [./server]\n"))
	for _, port := range d.Ports {
		if port.IsConnect() != (port.Identifier == "proxy") {
			t.Errorf("%s: IsConnect %v", port.Identifier, port.IsConnect())
		}
	}
	if !mustParse(t, withRun(base, "  exec: [./server]\n")).Ports[0].IsConnect() {
		t.Error("the port game is the connect port without connect")
	}
}

// --- hardening ----------------------------------------------------------------------------

func TestRenderRejectsUndeclaredAndInvalidSettings(t *testing.T) {
	d := mustParse(t, withRun(base, "  exec: [./server]\n"))
	for name, settings := range map[string]map[string]string{
		"is not declared":    {"unknown": "x"},
		"must be '0' or '1'": {"crossplay": "yes"},
		"line breaks":        {"name": "a\nb"},
	} {
		values := DefaultValues(d)
		for key, value := range settings {
			values.Settings[key] = value
		}
		if _, err := Render(d, values); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("render: want %q, got %v", name, err)
		}
		if _, err := RenderInstall(d, values, InstallOptions{}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("render install: want %q, got %v", name, err)
		}
	}
}

func TestValueSyntax(t *testing.T) {
	number := Setting{Type: SettingNumber}
	integer := Setting{Type: SettingNumber, Validation: &Validation{Integer: true}}
	for value, ok := range map[string]bool{"1": true, "-0.5": true, "1e5": true, "1E-3": true, "1.": false, ".5": false,
		"01": false, "+1": false, "0x10": false, "Inf": false, "NaN": false, " 1": false} {
		if err := ValidateValue(number, value); (err == nil) != ok {
			t.Errorf("NUMBER %q: %v", value, err)
		}
	}
	for value, ok := range map[string]bool{"-12": true, "1.0": false, "1e5": false} {
		if err := ValidateValue(integer, value); (err == nil) != ok {
			t.Errorf("integer %q: %v", value, err)
		}
	}
	for _, value := range []string{"a\nb", "a\rb", "a\x00b", "\xff"} {
		if ValidateValue(Setting{Type: SettingString}, value) == nil {
			t.Errorf("STRING %q accepted", value)
		}
	}
	if err := ValidateValue(Setting{Type: SettingMultilineString}, "a\r\nb"); err != nil {
		t.Errorf("MULTILINESTRING: %v", err)
	}
	if ValidateValue(Setting{Type: SettingMultilineString}, "a\x00") == nil {
		t.Errorf("MULTILINESTRING with NUL accepted")
	}
}

func TestMultilineStringNotInConfigValues(t *testing.T) {
	doc := base + "  - { key: motd, name: MOTD, type: MULTILINESTRING }\n"
	expectError(t, withRun(doc, "")+"config: [{ path: a.cfg, format: kv, values: { motd: '{{ .Setting \"motd\" }}' } }]\n", "MULTILINESTRING")
	mustParse(t, withRun(doc, "")+"config: [{ path: a.txt, format: template, template: '{{ .Setting \"motd\" }}' }]\n")
}

func TestRangeOnlyOverSettingList(t *testing.T) {
	doc := base + "  - { key: list, name: List, type: STRINGLIST }\n"
	mustParse(t, withRun(doc, "  exec: [./server]\n")+"config: [{ path: a.txt, format: template, template: '{{ range .SettingList \"list\" }}{{ . }}{{ end }}' }]\n")
	expectError(t, withRun(doc, "  exec: [./server]\n")+"config: [{ path: a.txt, format: template, template: '{{ range $i := 9 }}x{{ end }}' }]\n", "range is only allowed")
}

func TestRenderLimits(t *testing.T) {
	doc := base + "  - { key: list, name: List, type: STRINGLIST }\n"
	d := mustParse(t, withRun(doc, "  exec: [./server]\n")+"config: [{ path: a.txt, format: template, template: '{{ range .SettingList \"list\" }}{{ . }}{{ end }}' }]\n")
	values := DefaultValues(d)
	values.Settings["list"] = `["` + strings.Repeat("x", MaxRenderedField+1) + `"]`
	if _, err := Render(d, values); err == nil {
		t.Fatalf("oversized field accepted")
	}

	// The customer sizes the range: the output is cut off while rendering.
	d = mustParse(t, withRun(doc, "  exec: [./server]\n")+"config: [{ path: a.txt, format: template, template: '{{ range .SettingList \"list\" }}{{ $.Setting \"name\" }}{{ end }}' }]\n")
	values = DefaultValues(d)
	values.Settings["name"] = strings.Repeat("n", 60<<10)
	values.Settings["list"] = `[` + strings.TrimSuffix(strings.Repeat(`"a",`, MaxSettingListItems), ",") + `]`
	if _, err := Render(d, values); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected the render limit, got %v", err)
	}

	list := Setting{Key: "list", Type: SettingStringList}
	if err := ValidateValue(list, `[`+strings.TrimSuffix(strings.Repeat(`"a",`, MaxSettingListItems+1), ",")+`]`); err == nil {
		t.Fatal("oversized list accepted")
	}
	if err := ValidateValue(Setting{Key: "s", Type: SettingString}, strings.Repeat("x", MaxSettingValue+1)); err == nil {
		t.Fatal("oversized value accepted")
	}
}

func TestRangeCannotMultiplyWork(t *testing.T) {
	doc := base + "  - { key: list, name: List, type: STRINGLIST }\n" + "  - { key: pw, name: PW, type: HIDDENSTRING, default: secret }\n"
	config := func(template string) string {
		return withRun(doc, "  exec: [./server]\n") + "config: [{ path: a.txt, format: template, template: '" + template + "' }]\n"
	}
	mustParse(t, config(`{{ .Setting "pw" | bcrypt }}`))
	expectError(t, config(`{{ range .SettingList "list" }}{{ . | bcrypt }}{{ end }}`), "bcrypt is not allowed inside range")
	expectError(t, config(`{{ range .SettingList "list" }}{{ bcrypt . }}{{ end }}`), "bcrypt is not allowed inside range")
	expectError(t, config(`{{ range .SettingList "list" }}{{ range $.SettingList "list" }}x{{ end }}{{ end }}`), "nested range")
	mustParse(t, config(`{{ range .SettingList "list" }}{{ . }}{{ end }}{{ range .SettingList "list" }}{{ . }}{{ end }}{{ .Setting "pw" | bcrypt }}`))
}

func TestInstallEnvRules(t *testing.T) {
	expectError(t, withRun(base, "")+"install: [{ kind: steamcmd, appId: 1, env: { A: b } }]\n", "env")
	expectError(t, withRun(base, "  env: { LD_PRELOAD: '{{ .Setting \"name\" }}' }\n"), "loader variable")
	expectError(t, withRun(base, "")+"install: [{ kind: script, shell: 'true', env: { DYLD_LIBRARY_PATH: '{{ .Setting \"name\" }}' } }]\n", "loader variable")
	mustParse(t, withRun(base, "  env: { LD_LIBRARY_PATH: ./lib }\n  exec: [./server]\n"))
}

func TestSteamcmdBranchSyntax(t *testing.T) {
	d := mustParse(t, withRun(base+betaSettings, "")+"install: [{ kind: steamcmd, appId: 1, beta: { branchSetting: betaBranch } }]\n")
	for branch, ok := range map[string]bool{"experimental": true, "v1.2_rc-3": true, "a b": false, "x\"y": false, "+login": false, strings.Repeat("a", 65): false} {
		values := DefaultValues(d)
		values.Settings["betaBranch"] = branch
		if _, err := RenderInstall(d, values, InstallOptions{}); (err == nil) != ok {
			t.Errorf("branch %q: %v", branch, err)
		}
	}
}

func TestDownloadChecksumAlwaysSerialized(t *testing.T) {
	data, err := json.Marshal(DownloadStage{URL: "https://x"})
	if err != nil || !strings.Contains(string(data), `"checksum":""`) {
		t.Fatalf("got %s, %v", data, err)
	}
}

func TestWriteFileIfMissing(t *testing.T) {
	d := mustParse(t, withRun(base, "  exec: [./server]\n")+"hooks:\n  preStart:\n    - writeFile: { path: a.txt, content: x, ifMissing: true }\n")
	plan := render(t, d, nil)
	if len(plan.PreStart) != 1 || plan.PreStart[0].WriteFile == nil || !plan.PreStart[0].WriteFile.IfMissing {
		t.Fatalf("ifMissing not in plan: %+v", plan.PreStart)
	}
}

func TestLinesLongerManagedPrefix(t *testing.T) {
	d := mustParse(t, withRun(base, "  exec: [./server]\n")+"config: [{ path: a.cfg, format: lines, values: { 'set a': 'set a{{ .Setting \"name\" }}', 'set ab': 'set ab 1' } }]\n")
	values := DefaultValues(d)
	values.Settings["name"] = "b"
	if _, err := Render(d, values); err == nil || !strings.Contains(err.Error(), "prefix") {
		t.Fatalf("want longer prefix error, got %v", err)
	}
}

func TestConfigTypeInference(t *testing.T) {
	doc := base + "  - { key: count, name: Count, type: NUMBER, default: '4' }\n"
	d := mustParse(t, withRun(doc, "  exec: [./server]\n")+`config:
  - path: a.json
    format: json
    values: { name: '{{ .Setting "name" }}', count: '{{ .Setting "count" }}', cross: '{{ .SettingBool "crossplay" }}', port: '{{ (.Port "game").Container }}', lit: 'false', mixed: 'x{{ .Setting "count" }}' }
`)
	want := map[string]string{"name": TypeString, "count": TypeNumber, "cross": TypeBool, "port": TypeNumber, "lit": TypeBool}
	if got := render(t, d, nil).Config[0].Types; !reflect.DeepEqual(got, want) {
		t.Fatalf("types %v, want %v", got, want)
	}
}

// java.util.Properties reads backslashes as escapes and skips leading whitespace: values are
// escaped, so the game reads exactly the rendered value.
func TestPropertiesValuesAreEscaped(t *testing.T) {
	d := mustParse(t, withRun(base, "")+"config: [{ path: server.properties, format: properties, values: { motd: '{{ .Setting \"name\" }}' } }]\n")
	values := DefaultValues(d)
	values.Settings["name"] = `Welcome\`
	if _, err := Render(d, values); err != nil {
		t.Fatalf("a trailing backslash is escaped and must be accepted: %v", err)
	}
}

func TestReservedTmpfsTargetsIsACopy(t *testing.T) {
	targets := ReservedTmpfsTargets()
	targets[0] = "/changed"
	if ReservedTmpfsTargets()[0] == "/changed" {
		t.Fatal("ReservedTmpfsTargets must return a copy")
	}
}

// --- mods, rich query, bcrypt ----------------------------------------------------------------

const modsBase = base + "  - { key: mods, name: Mods, type: STRINGLIST, default: '[\"12\",\"34:56\",\"12:99\"]' }\n"

func TestMods(t *testing.T) {
	d := mustParse(t, withRun(modsBase, "")+"mods: [{ provider: curseforge, settings: [mods], dir: mods, curseforge: { gameId: 70216 } }]\n")
	plan := render(t, d, nil)
	want := []PlanMods{{Provider: "curseforge", Dir: "mods", GameID: 70216, Mods: []ModRef{{ModID: 12}, {ModID: 34, FileID: 56}}}}
	if !reflect.DeepEqual(plan.Mods, want) {
		t.Fatalf("mods %+v", plan.Mods)
	}
	// A mistyped entry is skipped with a warning instead of blocking the start.
	skipped, err := Render(d, Values{Settings: map[string]string{"mods": `["x","12"]`}})
	if err != nil || len(skipped.Mods) != 1 || !reflect.DeepEqual(skipped.Mods[0].Mods, []ModRef{{ModID: 12}}) ||
		len(skipped.Mods[0].Skipped) != 1 || !strings.Contains(skipped.Mods[0].Skipped[0], "numeric id") {
		t.Fatalf("invalid entry: %+v %v", skipped.Mods, err)
	}
	many := make([]string, MaxMods+2)
	for i := range many {
		many[i] = strconv.Itoa(i + 1)
	}
	list, _ := json.Marshal(many)
	limited, err := Render(d, Values{Settings: map[string]string{"mods": string(list)}})
	if err != nil || len(limited.Mods[0].Mods) != MaxMods || len(limited.Mods[0].Skipped) != 2 {
		t.Fatalf("limit: %d mods, %d skipped, %v", len(limited.Mods[0].Mods), len(limited.Mods[0].Skipped), err)
	}
	for _, value := range []string{"0", "-1", "1:", ":1", "1:2:3", "12345678901"} {
		if _, err := ParseModRef(ModProviderCurseForge, value); err == nil {
			t.Errorf("%q accepted", value)
		}
	}
	if ref, err := ParseModRef(ModProviderCurseForge, " 7:8 "); err != nil || ref.String() != "7:8" {
		t.Errorf("ref %v %v", ref, err)
	}
	doc := withRun(modsBase, "")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: mods }]\n", "/mods/0/curseforge")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [name], dir: mods, curseforge: { gameId: 1 } }]\n", "/mods/0/settings/0")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: ../mods, curseforge: { gameId: 1 } }]\n", "/mods/0/dir")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: .cartridge/x, curseforge: { gameId: 1 } }]\n", "/mods/0/dir")
	expectError(t, doc+"mods: [{ provider: modrinth, settings: [mods], dir: mods }]\n", "/mods/0/provider")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: a, curseforge: { gameId: 1 } }, { provider: curseforge, settings: [mods], dir: a, curseforge: { gameId: 1 } }]\n", "another mods entry")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: a, curseforge: { gameId: 1 } }, { provider: curseforge, settings: [mods], dir: ./a/, curseforge: { gameId: 1 } }]\n", "another mods entry")
}

func TestHTTPQueryAuthAndPlayers(t *testing.T) {
	q := "query: { protocol: http, port: game, path: /q, scheme: https, user: svc, passwordSetting: password, paths: { version: v, playerList: list, playerName: n, playerId: id } }\n"
	d := mustParse(t, withRun(base, "")+q)
	plan := render(t, d, map[string]string{"password": "secret"}).Query
	if plan.User != "svc" || plan.Password != "secret" || plan.Paths.PlayerList != "list" || plan.Paths.PlayerID != "id" {
		t.Fatalf("query %+v", plan)
	}
	doc := withRun(base, "")
	expectError(t, doc+"query: { protocol: http, port: game, path: /, scheme: https, user: svc }\n", "passwordSetting")
	expectError(t, doc+"query: { protocol: http, port: game, path: /, user: svc, passwordSetting: password }\n", "https")
	expectError(t, doc+"query: { protocol: http, port: game, path: /, paths: { playerName: n } }\n", "playerList")
}

func TestBcryptOnGeneratedSetting(t *testing.T) {
	doc := withRun(base+"  - { key: secret, name: Secret, type: HIDDENSTRING, generate: { length: 16 } }\n", "") +
		"hooks:\n  preStart:\n    - writeFile: { path: account.json, content: '{{ .Setting \"secret\" | bcrypt }}' }\n"
	d := mustParse(t, doc) // validation renders with a placeholder for the generated value
	plan := render(t, d, map[string]string{"secret": "s3cret"})
	hash := plan.PreStart[0].WriteFile.Content
	if !strings.HasPrefix(hash, "$2a$10$") || len(hash) != 60 {
		t.Fatalf("hash %q", hash)
	}
}

func TestXMLKeyValidation(t *testing.T) {
	for _, key := range []string{"A..B", "A.p[name=a]b]@v", "A.p[name=a", "A.p[=a]", "A.p[name]", "A.p[name=a][id=b]"} {
		expectError(t, withRun(base, "")+"config: [{ path: a.xml, format: xml, values: { '"+key+"': x } }]\n", "invalid element path")
	}
}

func TestSteamWorkshopMods(t *testing.T) {
	doc := withRun(modsBase+"  - { key: serverMods, name: Server mods, type: STRINGLIST }\n", "") + "install:\n  - { kind: steamcmd, appId: 233780 }\n"
	d := mustParse(t, doc+"mods: [{ provider: steamworkshop, settings: [mods, serverMods], dir: mods, steamworkshop: { appId: 107410, login: host } }]\n")

	// Folder names of the user's own mods are not workshop items; an item listed in two settings is downloaded once.
	plan, err := Render(d, Values{Settings: map[string]string{"mods": `["@ace","450814997","ws"]`, "serverMods": `["450814997","463939057"]`}})
	if err != nil {
		t.Fatal(err)
	}
	mods := plan.Mods[0]
	if !reflect.DeepEqual(mods.Mods, []ModRef{{ModID: 450814997}, {ModID: 463939057}}) || mods.AppID != 107410 || mods.Dir != "mods" {
		t.Fatalf("mods %+v", mods)
	}
	stage := mods.Stage
	if stage == nil || stage.Steamcmd.Dir != "/home/ips-hosting/.cartridge/mods/steamworkshop" || stage.Env["HOME"] != SteamHomePath ||
		strings.Join(stage.Command, " ") != "steamcmd +runscript "+SteamcmdRunscriptPath {
		t.Fatalf("stage %+v", stage)
	}
	if _, err := stage.Steamcmd.Runscript("", ""); err == nil {
		t.Fatal("host login without credentials must fail")
	}
	script, err := stage.Steamcmd.Runscript("user", "secret")
	if err != nil {
		t.Fatal(err)
	}
	want := "@ShutdownOnFailedCommand 1\n@NoPromptForPassword 1\n" +
		"force_install_dir \"/home/ips-hosting/.cartridge/mods/steamworkshop\"\nlogin \"user\" \"secret\"\n" +
		"@ShutdownOnFailedCommand 0\nworkshop_download_item 107410 450814997\nworkshop_download_item 107410 463939057\nquit\n"
	if script != want {
		t.Fatalf("runscript:\n%s", script)
	}
	if got := WorkshopItemDir(107410, 450814997); got != ".cartridge/mods/steamworkshop/steamapps/workshop/content/107410/450814997" {
		t.Fatalf("item dir %s", got)
	}

	// Without items there is nothing to download, but the driver still removes the links of former items.
	empty, err := Render(d, Values{Settings: map[string]string{"mods": `["@ace"]`}})
	if err != nil || empty.Mods[0].Stage != nil || len(empty.Mods[0].Mods) != 0 {
		t.Fatalf("empty: %+v %v", empty.Mods, err)
	}
	if _, err := ParseModRef(ModProviderSteamWorkshop, "1:2"); err == nil {
		t.Fatal("workshop items have no pinned files")
	}

	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: mods }]\n", "/mods/0/steamworkshop")
	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: mods, steamworkshop: { appId: 1, login: guest } }]\n", "/mods/0/steamworkshop/login")
	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: mods, steamworkshop: { appId: 1 }, curseforge: { gameId: 1 } }]\n", "/mods/0/curseforge")
	expectError(t, doc+"mods: [{ provider: curseforge, settings: [mods], dir: mods, curseforge: { gameId: 1 }, steamworkshop: { appId: 1 } }]\n", "/mods/0/steamworkshop")
	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [], dir: mods, steamworkshop: { appId: 1 } }]\n", "/mods/0/settings")
	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: a, steamworkshop: { appId: 1 } }, { provider: steamworkshop, settings: [mods], dir: b, steamworkshop: { appId: 1 } }]\n", "/mods/1/settings/0")
	// steamcmd is only part of images of steamcmd games.
	expectError(t, withRun(modsBase, "")+"mods: [{ provider: steamworkshop, settings: [mods], dir: mods, steamworkshop: { appId: 1 } }]\n", "steamcmd install stage")
}

func TestSteamWorkshopReviewRules(t *testing.T) {
	doc := withRun(modsBase+"  - { key: serverMods, name: Server mods, type: STRINGLIST }\n", "") + "install:\n  - { kind: steamcmd, appId: 233780 }\n"
	// The downloads of an app are shared, so two entries of one app would remove each other's items.
	expectError(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: a, steamworkshop: { appId: 1 } }, { provider: steamworkshop, settings: [serverMods], dir: b, steamworkshop: { appId: 1 } }]\n", "/mods/1/steamworkshop/appId")
	// A directory that only starts like the private directory is allowed, as at runtime.
	d := mustParse(t, doc+"mods: [{ provider: steamworkshop, settings: [mods], dir: .cartridge-mods, steamworkshop: { appId: 1 } }]\n")
	// The game gets the entries as written: only exact ids are items.
	plan, err := Render(d, Values{Settings: map[string]string{"mods": `["0123"," 456 ","789"]`}})
	if err != nil || !reflect.DeepEqual(plan.Mods[0].Mods, []ModRef{{ModID: 789}}) {
		t.Fatalf("mods %+v %v", plan.Mods, err)
	}
	// Parse alone (drivers) enforces the limit of the schema.
	entry := "{ provider: curseforge, settings: [mods], dir: d%d, curseforge: { gameId: 1 } }"
	var entries []string
	for i := range 5 {
		entries = append(entries, fmt.Sprintf(entry, i))
	}
	if _, err := Parse([]byte(withRun(modsBase, "") + "mods: [" + strings.Join(entries, ", ") + "]\n")); err == nil || !strings.Contains(err.Error(), "/mods") {
		t.Fatalf("5 mods entries: %v", err)
	}
}

func TestCoverURL(t *testing.T) {
	doc := withRun(base, "")
	mustParse(t, doc+"image: https://cdn.example.com/covers/a.webp?v=2\n")
	for _, value := range []string{"'javascript:alert(1)'", "http://example.com/a.png", "not-a-url", "'https://user:pw@example.com/a.png'", "'https:example.com'", "'data:image/png;base64,AAAA'"} {
		expectError(t, doc+"image: "+value+"\n", "/image")
	}
}

func TestPortableTruthinessAndConditions(t *testing.T) {
	for value, want := range map[string]bool{"": false, " 0 ": false, "FaLsE": false, "\tfalse\n": false, "falſe": true, "\u00a0false": true, "\ufefffalse": true, "1": true, "no": true} {
		if got := Truthy(value); got != want {
			t.Errorf("Truthy(%q) = %v", value, got)
		}
	}
	notContains := Condition{Setting: "password", NotContains: "name"}
	for password, want := range map[string]bool{"SECRET": false, "secrét": true, "İ": true, "": true} {
		if got := EvalCondition(notContains, map[string]string{"password": password, "name": "my secret server i"}); got != want {
			t.Errorf("notContains %q = %v", password, got)
		}
	}
	nested := "{ setting: name, truthy: true }"
	for i := 0; i < 7; i++ {
		nested = "{ not: " + nested + " }"
	}
	doc := withRun(base, "") + "preconditions:\n  - { message: m, check: %s }\n"
	mustParse(t, fmt.Sprintf(doc, nested)) // 8 levels
	expectError(t, fmt.Sprintf(doc, "{ not: "+nested+" }"), "deeper than 8")
	if err := ValidateValue(Setting{Type: SettingNumber}, "1e999"); err == nil {
		t.Error("1e999 accepted")
	}
}

func TestRenderedNULAndNullList(t *testing.T) {
	expectError(t, withRun(base, "")+"hooks:\n  preStart:\n    - writeFile: { path: a.txt, content: '{{ printf \"%c\" 0 }}' }\n", "NUL byte")
	if err := ValidateValue(Setting{Type: SettingStringList}, "null"); err == nil {
		t.Fatal("null accepted as STRINGLIST")
	}
}

func TestOptionalTextsMustNotBeBlank(t *testing.T) {
	expectError(t, withRun(base, "")+"description: { de: ' ', en: x }\n", "/description")
	expectError(t, withRun(base+"  - { key: x, name: X, type: STRING, description: { de: a, en: '' } }\n", ""), "/settings/3/description")
}

func TestStopCommands(t *testing.T) {
	d := mustParse(t, withRun(base, "  exec: [./a]\n  stop: { via: command, commands: [Save, Shutdown 5] }\n"))
	if got := d.Run.Stop.Commands; len(got) != 2 || got[0] != "Save" || got[1] != "Shutdown 5" {
		t.Fatalf("commands %v", got)
	}
	expectError(t, withRun(base, "  exec: [./a]\n  stop: { via: command }\n"), "/run/stop/commands")
	expectError(t, withRun(base, "  exec: [./a]\n  stop: { via: command, commands: [\"quit\\n\"] }\n"), "/run/stop/commands/0")
	expectError(t, withRun(base, "  exec: [./a]\n  stop: { via: signal, commands: [quit] }\n"), "/run/stop/commands")
	expectError(t, withRun(base, "  exec: [./a]\n  stop: { via: command, commands: [a, b, c, d, e, f, g, h, i] }\n"), "/run/stop/commands")
}

func TestConsoleEnter(t *testing.T) {
	d := mustParse(t, withRun(base, "  exec: [./a]\n  console: { via: stdin, enter: cr }\n"))
	if plan := render(t, d, nil); plan.Console.Enter != EnterCR {
		t.Fatalf("enter %q", plan.Console.Enter)
	}
	expectError(t, withRun(base, "  exec: [./a]\n  console: { via: stdin, enter: crlf }\n"), "/run/console/enter")
	expectError(t, withRun(base, "  exec: [./a]\n  console: { via: none, enter: cr }\n"), "/run/console/enter")
	d = mustParse(t, withRun(base, "  exec: [./a]\n  console: { via: stdin, terminal: controlling }\n"))
	if plan := render(t, d, nil); !plan.Console.Controlling {
		t.Fatal("console.terminal: controlling is not rendered")
	}
	expectError(t, withRun(base, "  exec: [./a]\n  console: { via: stdin, terminal: pipe }\n"), "/run/console/terminal")
	expectError(t, withRun(base, "  exec: [./a]\n  console: { via: none, terminal: controlling }\n"), "/run/console/terminal")
}
