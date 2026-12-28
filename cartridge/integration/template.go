package integration

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// placeholder is {{ name }} or {{ name.part }}: the templates of an integration only insert values, they have no logic.
var placeholder = regexp.MustCompile(`\{\{\s*([A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_-]+)?)\s*\}\}`)

// placeholders returns the names a template uses, and an error for braces that are no placeholder.
func placeholders(template string) ([]string, error) {
	var names []string
	for _, match := range placeholder.FindAllStringSubmatch(template, -1) {
		names = append(names, match[1])
	}
	if rest := placeholder.ReplaceAllString(template, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return nil, fmt.Errorf("invalid placeholder in %q: only {{ name }} and {{ name.part }}", template)
	}
	return names, nil
}

// expand inserts the values into the template. escape changes or rejects a value for the place it goes to.
func expand(template string, values map[string]string, escape func(string) (string, error)) (string, error) {
	var firstErr error
	result := placeholder.ReplaceAllStringFunc(template, func(match string) string {
		name := placeholder.FindStringSubmatch(match)[1]
		value, ok := values[name]
		if !ok {
			if firstErr == nil {
				firstErr = fmt.Errorf("no value for %s", name)
			}
			return ""
		}
		if escape != nil {
			escaped, err := escape(value)
			if err != nil && firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", name, err)
			}
			value = escaped
		}
		return value
	})
	return result, firstErr
}

// escapeCommand makes a value safe inside a console or RCON command: a customer who may kick a player must not be able
// to run another command with the reason. Quotes and separators of commands become harmless characters. Control
// characters (a line break ends a command) and backslashes are refused: games read a backslash as an escape, and
// without it a name could become the one of another player.
func escapeCommand(value string) (string, error) {
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\\' {
			return "", ErrInvalidInput
		}
	}
	return strings.NewReplacer(`"`, "'", ";", ",", "`", "'", "$", "").Replace(value), nil
}

// escapeLine refuses what would add a second line to a text file.
func escapeLine(value string) (string, error) {
	for _, r := range value {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", ErrInvalidInput
		}
	}
	return value, nil
}

// expandJSON inserts the values into every string of a JSON document. A string that is only one placeholder of a
// number or a boolean input keeps its type.
func expandJSON(document any, values map[string]string, types map[string]string) (any, error) {
	switch node := document.(type) {
	case string:
		if match := placeholder.FindStringSubmatch(node); match != nil && match[0] == strings.TrimSpace(node) {
			switch types[match[1]] {
			case "number":
				return jsonNumber(values[match[1]])
			case "boolean":
				return values[match[1]] == "true", nil
			}
		}
		return expand(node, values, nil)
	case map[string]any:
		result := make(map[string]any, len(node))
		for key, value := range node {
			expanded, err := expandJSON(value, values, types)
			if err != nil {
				return nil, err
			}
			result[key] = expanded
		}
		return result, nil
	case []any:
		result := make([]any, len(node))
		for i, value := range node {
			expanded, err := expandJSON(value, values, types)
			if err != nil {
				return nil, err
			}
			result[i] = expanded
		}
		return result, nil
	}
	return document, nil
}
