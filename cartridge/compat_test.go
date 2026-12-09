package cartridge

import (
	"fmt"
	"strings"
	"testing"
)

// envLines returns n env entries of a run section.
func envLines(n int) string {
	var b strings.Builder
	b.WriteString("  env:\n")
	for i := range n {
		fmt.Fprintf(&b, "    VAR_%d: x\n", i)
	}
	return b.String()
}

func parseCompat(t *testing.T, doc string) *Definition {
	t.Helper()
	definition, err := ParseWith([]byte(doc), ParseOptions{Compat: true})
	if err != nil {
		t.Fatalf("compat parse: %v\n%s", err, doc)
	}
	return definition
}

func TestCompatParseWarnsAboutRaisedLimits(t *testing.T) {
	doc := withRun(base, envLines(200)+"  shell: exec ./server\n")
	expectError(t, doc, "/run/env", "at most 128 properties")

	d := parseCompat(t, doc)
	if len(d.Warnings) != 1 || d.Warnings[0].Path != "/run/env" {
		t.Fatalf("expected one warning about /run/env, got %v", d.Warnings)
	}
	if len(render(t, d, nil).Env) < 200 {
		t.Fatal("the env entries above the limit must be kept")
	}

	// A size far beyond any raised limit stays an error.
	if _, err := ParseWith([]byte(withRun(base, envLines(128*CompatLimitFactor+1)+"  shell: exec ./server\n")), ParseOptions{Compat: true}); err == nil {
		t.Fatal("a definition beyond the hard limit must be rejected")
	}
}

func TestCompatParseIgnoresUnknownFields(t *testing.T) {
	doc := withRun(base, "  shell: exec ./server\n  mounts: []\n") + "futureField: { a: 1 }\n"
	expectError(t, doc, "futureField")

	d := parseCompat(t, doc)
	if len(d.Warnings) != 2 {
		t.Fatalf("expected a warning per unknown field, got %v", d.Warnings)
	}
	for _, warning := range d.Warnings {
		if !strings.Contains(warning.Message, "ignored") {
			t.Fatalf("unexpected warning %v", warning)
		}
	}
}

func TestCompatParseIgnoresUnknownFieldsOfTextsAndArgs(t *testing.T) {
	doc := strings.Replace(withRun(base, "  exec: [{ arg: --x, secret: true }]\n"), "name: Test", "name: { de: Test, en: Test, fr: Essai }", 1)
	expectError(t, doc, "fr")

	d := parseCompat(t, doc)
	if len(d.Warnings) != 2 || d.Name.De != "Test" {
		t.Fatalf("expected warnings about fr and secret, got %v", d.Warnings)
	}
	if plan := render(t, d, nil); len(plan.Command) == 0 || plan.Command[len(plan.Command)-1] != "--x" {
		t.Fatalf("the known part of the arg must stay, got %q", plan.Command)
	}
}

func TestCompatParseKeepsStructuralErrors(t *testing.T) {
	cases := map[string]string{
		"wrong type":          withRun(base, "  shell: [exec]\n"),
		"missing run":         base,
		"port out of range":   strings.Replace(withRun(base, "  shell: x\n"), "default: 2456", "default: 70000", 1),
		"empty enum":          withRun(base+"  - { key: mode, name: Mode, type: STRINGENUM, values: [] }\n", "  shell: x\n"),
		"unknown and invalid": withRun(base, "  shell: [exec]\n") + "futureField: 1\n",
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseWith([]byte(doc), ParseOptions{Compat: true}); err == nil {
				t.Fatalf("must be rejected:\n%s", doc)
			}
		})
	}
	if d := mustParse(t, withRun(base, "  shell: x\n")); len(d.Warnings) != 0 {
		t.Fatalf("strict parsing has no warnings, got %v", d.Warnings)
	}
}

func TestSanitizeValuesFallsBackToDefaults(t *testing.T) {
	d := mustParse(t, withRun(base+`  - { key: java, name: Java, type: STRINGENUM, default: '21', values: [{ value: '17', label: '17' }, { value: '21', label: '21' }] }
`, "  shell: x\n"))
	values := DefaultValues(d)
	values.Settings["java"] = "AUTO" // a value of a newer revision
	values.Settings["crossplay"] = "1"
	values.Settings["removed"] = "x" // a setting of a newer revision

	if _, err := Render(d, values); err == nil {
		t.Fatal("the unknown value must fail without sanitizing")
	}
	sanitized, substitutions := SanitizeValues(d, values)
	if len(substitutions) != 2 {
		t.Fatalf("expected two substitutions, got %+v", substitutions)
	}
	java := substitutions[0]
	if java.Key != "java" || java.Value != "AUTO" || java.Used != "21" || !java.Declared {
		t.Fatalf("unexpected substitution %+v", java)
	}
	if removed := substitutions[1]; removed.Key != "removed" || removed.Declared {
		t.Fatalf("unexpected substitution %+v", removed)
	}
	if _, err := Render(d, sanitized); err != nil {
		t.Fatalf("render after sanitizing: %v", err)
	}
	if resolved := ResolveSettings(d, sanitized); resolved["java"] != "21" || resolved["crossplay"] != "1" {
		t.Fatalf("unexpected settings %v", resolved)
	}
}

func TestSanitizeValuesKeepsValuesWithoutAValidDefault(t *testing.T) {
	d := mustParse(t, withRun(base+`  - { key: token, name: Token, type: STRING, validation: { required: true, maxLength: 4 } }
`, "  shell: x\n"))
	values := DefaultValues(d)
	values.Settings["token"] = "toolongvalue"
	sanitized, substitutions := SanitizeValues(d, values)
	if len(substitutions) != 0 || sanitized.Settings["token"] != "toolongvalue" {
		t.Fatalf("the value must stay, got %v %+v", sanitized.Settings, substitutions)
	}
	if _, err := Render(d, sanitized); err == nil {
		t.Fatal("a required setting must not render empty")
	}
}
