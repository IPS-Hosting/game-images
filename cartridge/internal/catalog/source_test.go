package catalog

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSource(t *testing.T) {
	const source = `# A comment stays.
short: example
install:
  - kind: script
    shell: |
      cat > a.lua <<'EOF'
      {% embed "files/a.lua" %}
      EOF
hooks:
  - writeFile:
      content: |
        {% embed "files/sub/b.json" %}
`
	const lua = "-- first\n\nif x then\n    print(\"{% embed %} is only text here\")\nend\n"
	const want = sourceHeader + `# A comment stays.
short: example
install:
  - kind: script
    shell: |
      cat > a.lua <<'EOF'
      -- first

      if x then
          print("{% embed %} is only text here")
      end
      EOF
hooks:
  - writeFile:
      content: |
        { "b": 1 }
`
	dir := t.TempDir()
	if got, err := Source(dir); got != nil || err != nil {
		t.Fatalf("a game without a source: %q, %v", got, err)
	}
	writeFile(t, filepath.Join(dir, SourceFile), source)
	writeFile(t, filepath.Join(dir, "files", "a.lua"), lua)
	writeFile(t, filepath.Join(dir, "files", "sub", "b.json"), "{ \"b\": 1 }\n")
	got, err := Source(dir)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	writeFile(t, filepath.Join(dir, DefinitionFile), want)
	if err := CheckSource(dir); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, DefinitionFile), want+"# edited by hand\n")
	if err := CheckSource(dir); err == nil || !strings.Contains(err.Error(), "not current") {
		t.Fatalf("an edited game.yaml: %v", err)
	}
}

func TestSourceErrors(t *testing.T) {
	const heredoc = "shell: |\n  cat <<'EOF'\n  {% embed \"files/a\" %}\n  EOF\n"
	for name, test := range map[string]struct {
		source string
		files  map[string]string
		want   string
	}{
		"files without a source":   {"", map[string]string{"a": "x\n"}, "only for a definition with"},
		"nothing embedded":         {"a: 1\n", nil, "embeds no file"},
		"missing file":             {heredoc, nil, `needs a file below files/, got "files/a"`},
		"no path":                  {"a: |\n  {% embed %}\n", map[string]string{"a": "x\n"}, "wrong number of args"},
		"unknown value":            {"a: {% .Setting %}\n", nil, "Setting"},
		"not alone on its line":    {"a: |\n  x {% embed \"files/a\" %}\n", map[string]string{"a": "x\n"}, "line of its own"},
		"path outside":             {"a: |\n  {% embed \"files/../game.yaml\" %}\n", map[string]string{"a": "x\n"}, "needs a file"},
		"unused file":              {heredoc, map[string]string{"a": "x\n", "b": "x\n"}, "files/b: not embedded"},
		"end of the heredoc":       {heredoc, map[string]string{"a": "x\nEOF\ny\n"}, "ends the heredoc"},
		"end of a longer heredoc":  {"shell: |\n  cat <<-'EOF'\n  first\n  {% embed \"files/a\" %}\n  last\n  EOF\n", map[string]string{"a": "x\nEOF\ny\n"}, "ends the heredoc"},
		"heredoc without quotes":   {"shell: |\n  cat <<EOF\n  {% embed \"files/a\" %}\n  EOF\n", map[string]string{"a": "$x\n"}, "quote the delimiter"},
		"no line break at the end": {heredoc, map[string]string{"a": "x"}, "exactly one line break"},
		"CRLF":                     {heredoc, map[string]string{"a": "x\r\n"}, "LF line ends"},
		"not UTF-8":                {heredoc, map[string]string{"a": "\xff\n"}, "UTF-8"},
		"empty":                    {heredoc, map[string]string{"a": "\n"}, "must have content"},
		"file name":                {heredoc, map[string]string{"a": "x\n", "b c": "x\n"}, "only regular files"},
		// The indentation of the first line decides the indentation of the block.
		"first line with a blank": {"a: |\n  {% embed \"files/a\" %}\n", map[string]string{"a": "  x\ny\n"}, "files"},
		"folded block":            {"a: >\n  {% embed \"files/a\" %}\n", map[string]string{"a": "x\ny\n"}, "changes the YAML"},
		"not in a block":          {"a:\n{% embed \"files/a\" %}\n", map[string]string{"a": "b: 1\n"}, SourceFile},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if test.source != "" {
				writeFile(t, filepath.Join(dir, SourceFile), test.source)
			}
			for file, content := range test.files {
				writeFile(t, filepath.Join(dir, "files", file), content)
			}
			if got, err := Source(dir); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want an error with %q, got %v and:\n%s", test.want, err, got)
			}
		})
	}
}

// The embedded files of the catalog are current, and a file named .json is JSON (a file with templates is named .tmpl)
// and a file named .sh is a shell script.
func TestCatalogSources(t *testing.T) {
	root, err := Root(".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Files(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if err := CheckSource(filepath.Dir(file)); err != nil {
			t.Errorf("%s: %v", file, err)
		}
		embedded, err := embeddedFiles(filepath.Dir(file))
		if err != nil {
			t.Errorf("%s: %v", file, err)
		}
		for name, content := range embedded {
			if filepath.Ext(name) == ".json" && !json.Valid([]byte(content)) {
				t.Errorf("%s of %s is no JSON", name, file)
			}
			if filepath.Ext(name) == ".sh" {
				cmd := exec.Command("sh", "-n")
				cmd.Stdin = strings.NewReader(content)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Errorf("%s of %s is no shell script: %v\n%s", name, file, err, out)
				}
			}
		}
	}
}
