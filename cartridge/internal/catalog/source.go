package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Source of a definition with embedded files (SPEC §17.1).
const (
	// SourceFile is the source of a game.yaml that embeds files. A game without embedded files has only the game.yaml.
	SourceFile = "game.src.yaml"
	// FilesDir holds the embedded files of a game.
	FilesDir = "files"
)

// sourceHeader is the first line of a generated game.yaml.
const sourceHeader = "# Generated from " + SourceFile + " and " + FilesDir + "/ by `cartridge catalog generate`. Do not edit.\n"

// maxEmbeddedFile limits one embedded file: the definition carries its content.
const maxEmbeddedFile = 64 << 10

var (
	embedLine = regexp.MustCompile(`^([ ]*)@embed(?:[ \t](.*))?$`)
	embedPath = regexp.MustCompile(`^` + FilesDir + `(?:/[A-Za-z0-9_-][A-Za-z0-9._-]*)+$`)
	// The start of a heredoc of a shell: its quote and its delimiter. <<< is something else.
	heredocStart = regexp.MustCompile(`(?:^|[^<])<<-?[ \t]*(['"]?)([A-Za-z_][A-Za-z0-9_]*)`)
)

// Source returns the game.yaml generated from the source of a game directory, nil when the game has none.
//
// A line `@embed files/<path>` in a block scalar of the source stands for the content of that file. The lines are
// replaced in the text, so that comments and layout stay. The result is parsed again and compared with the source, so a
// file whose content would change the meaning of the YAML is an error.
func Source(gameDir string) ([]byte, error) {
	source, err := os.ReadFile(filepath.Join(gameDir, SourceFile))
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(filepath.Join(gameDir, FilesDir)); err == nil {
			return nil, fmt.Errorf("%s/ is only for a definition with a %s", FilesDir, SourceFile)
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files, err := embeddedFiles(gameDir)
	if err != nil {
		return nil, err
	}

	used := map[string]bool{}
	text, err := embed(string(source), files, used, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", SourceFile, err)
	}
	for _, name := range sortedNames(files) {
		if !used[name] {
			return nil, fmt.Errorf("%s: not embedded by %s", name, SourceFile)
		}
	}
	if len(used) == 0 {
		return nil, fmt.Errorf("%s embeds no file: use only %s", SourceFile, DefinitionFile)
	}

	var want, got yaml.Node
	if err := yaml.Unmarshal(source, &want); err != nil {
		return nil, fmt.Errorf("%s: %w", SourceFile, err)
	}
	if err := yaml.Unmarshal([]byte(text), &got); err != nil {
		return nil, fmt.Errorf("%s with its files: %w", SourceFile, err)
	}
	if err := sameWithFiles(&want, &got, files); err != nil {
		return nil, fmt.Errorf("%s: %w", SourceFile, err)
	}
	return []byte(sourceHeader + text), nil
}

// CheckSource checks that the game.yaml of a game directory with a source is current.
func CheckSource(gameDir string) error {
	want, err := Source(gameDir)
	if err != nil || want == nil {
		return err
	}
	existing, err := os.ReadFile(filepath.Join(gameDir, DefinitionFile))
	if err != nil {
		return err
	}
	if string(existing) != string(want) {
		return fmt.Errorf("%s is not current: edit %s and %s/, then run: cartridge catalog generate", DefinitionFile, SourceFile, FilesDir)
	}
	return nil
}

// embeddedFiles reads the files below files/ of a game directory by their slash path (files/<path>).
func embeddedFiles(gameDir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(filepath.Join(gameDir, FilesDir), func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(gameDir, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !embedPath.MatchString(rel) {
			return fmt.Errorf("%s: only regular files with letters, digits, '.', '_' and '-' in their name", rel)
		}
		if info.Size() > maxEmbeddedFile {
			return fmt.Errorf("%s: %d bytes, at most %d", rel, info.Size(), maxEmbeddedFile)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		content := string(data)
		if !utf8.ValidString(content) || strings.ContainsAny(content, "\r\x00") || strings.HasPrefix(content, "\ufeff") {
			return fmt.Errorf("%s: must be UTF-8 text without BOM and with LF line ends", rel)
		}
		if strings.TrimSpace(content) == "" || !strings.HasSuffix(content, "\n") || strings.HasSuffix(content, "\n\n") {
			return fmt.Errorf("%s: must have content and end with exactly one line break", rel)
		}
		files[rel] = content
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	return files, err
}

// embed replaces the @embed lines of a text with the content of the files. With indent every line of a file gets the
// indentation of its @embed line (the text of a YAML file), without it the content stays as it is (a parsed scalar).
func embed(text string, files map[string]string, used map[string]bool, indent bool) (string, error) {
	lines := strings.Split(text, "\n")
	var out strings.Builder
	// The heredoc around the line, empty outside of one.
	quote, delimiter := "", ""
	for i, line := range lines {
		match := embedLine.FindStringSubmatch(line)
		if match == nil {
			if delimiter != "" {
				if strings.TrimSpace(line) == delimiter {
					delimiter = ""
				}
			} else if start := heredocStart.FindStringSubmatch(line); start != nil {
				quote, delimiter = start[1], start[2]
			}
			out.WriteString(line)
			if i < len(lines)-1 {
				out.WriteByte('\n')
			}
			continue
		}
		name := match[2]
		content, ok := files[name]
		if !ok || path.Clean(name) != name {
			return "", fmt.Errorf("line %d: @embed needs a file below %s/, got %q", i+1, FilesDir, name)
		}
		used[name] = true
		if delimiter != "" {
			// The shell would change the file.
			if quote == "" {
				return "", fmt.Errorf("line %d: quote the delimiter of the heredoc: <<'%s'", i+1, delimiter)
			}
			// A line of the file that equals the delimiter would end the heredoc early.
			for _, contentLine := range strings.Split(content, "\n") {
				if strings.TrimSpace(contentLine) == delimiter {
					return "", fmt.Errorf("line %d: %s has the line %q, which ends the heredoc", i+1, name, delimiter)
				}
			}
		}
		for _, contentLine := range strings.SplitAfter(content, "\n") {
			if indent && contentLine != "\n" && contentLine != "" {
				out.WriteString(match[1])
			}
			out.WriteString(contentLine)
		}
	}
	return out.String(), nil
}

// sameWithFiles checks that got is want with the files embedded in its text values, and nothing else.
func sameWithFiles(want *yaml.Node, got *yaml.Node, files map[string]string) error {
	value := want.Value
	if want.Kind == yaml.ScalarNode {
		var err error
		if value, err = embed(want.Value, files, map[string]bool{}, false); err != nil {
			return err
		}
	}
	if want.Kind != got.Kind || want.Tag != got.Tag || want.Anchor != got.Anchor || value != got.Value || len(want.Content) != len(got.Content) {
		return fmt.Errorf("line %d: an embedded file changes the YAML; @embed belongs on a line of its own in a block scalar (|), and the first line of a value must not start with a blank", want.Line)
	}
	for i := range want.Content {
		if err := sameWithFiles(want.Content[i], got.Content[i], files); err != nil {
			return err
		}
	}
	return nil
}

func sortedNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
