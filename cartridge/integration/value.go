package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// maxRows limits the rows of a table, maxCell the length of a text value.
	maxRows = 512
	maxCell = 256
)

// ErrInvalidInput is returned for an input that its declaration does not allow.
var ErrInvalidInput = errors.New("invalid input")

// lookup resolves a dot path in a document: keys of objects and indexes of lists. A dot of a key is written as \. .
func lookup(document any, path string) any {
	if path == "" {
		return document
	}
	for _, key := range splitPath(path) {
		switch node := document.(type) {
		case map[string]any:
			document = node[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			document = node[index]
		default:
			return nil
		}
	}
	return document
}

func splitPath(path string) []string {
	if !strings.Contains(path, `\.`) {
		return strings.Split(path, ".")
	}
	keys := strings.Split(strings.ReplaceAll(path, `\.`, "\x00"), ".")
	for n := range keys {
		keys[n] = strings.ReplaceAll(keys[n], "\x00", ".")
	}
	return keys
}

// documents are the documents of the reads by name.
type documents map[string]any

// resolve returns the first reference with a value.
func (d documents) resolve(refs Strings) any {
	for _, ref := range refs {
		read, path, _ := strings.Cut(ref, ".")
		document, ok := d[read]
		if !ok {
			continue
		}
		if value := lookup(document, path); value != nil && value != "" {
			return value
		}
	}
	return nil
}

func (v Value) resolve(d documents) any {
	value := d.resolve(v.From)
	if v.Count {
		switch node := value.(type) {
		case []any:
			return float64(len(node))
		case map[string]any:
			return float64(len(node))
		}
		return nil
	}
	return scaled(scalar(value), v.Scale)
}

// scalar returns a value the panel can show: a text, a finite number or a boolean, nil for everything else.
func scalar(value any) any {
	switch v := value.(type) {
	case string:
		return clamp(v)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		return v
	case bool:
		return v
	}
	return nil
}

func scaled(value any, scale *float64) any {
	if scale == nil {
		return value
	}
	if n, ok := asNumber(value); ok {
		return scalar(n * *scale)
	}
	return nil
}

var groupedNumber = regexp.MustCompile(`^-?\d{1,3}(,\d{3})+(\.\d+)?$`)

func asNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		v = strings.TrimSpace(v)
		if groupedNumber.MatchString(v) {
			v = strings.ReplaceAll(v, ",", "")
		}
		n, err := strconv.ParseFloat(v, 64)
		return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
	}
	return 0, false
}

func asText(value any) string {
	switch v := value.(type) {
	case string:
		return clamp(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func clamp(value string) string {
	value = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, value))
	for len(value) > maxCell {
		_, size := utf8.DecodeLastRuneInString(value)
		value = value[:len(value)-size]
	}
	return value
}

func jsonNumber(value string) (any, error) {
	if _, ok := asNumber(value); !ok {
		return nil, ErrInvalidInput
	}
	return json.Number(value), nil
}

// typed converts a value to its declared type, so that the panel gets numbers for numbers: seconds for durations,
// milliseconds since the epoch for dates.
func typed(value any, valueType string) any {
	switch valueType {
	case "number", "percent", "duration", "bytes":
		if n, ok := asNumber(value); ok {
			return n
		}
		return nil
	case "boolean":
		if text, ok := value.(string); ok {
			switch strings.ToLower(text) {
			case "true", "1", "yes", "on":
				return true
			case "false", "0", "no", "off":
				return false
			}
			return nil
		}
		if n, ok := value.(float64); ok {
			return n != 0
		}
		return value
	case "date", "countdown":
		if n, ok := asNumber(value); ok {
			if n <= 0 {
				return nil
			}
			if n < 1e11 {
				n *= 1000 // seconds
			}
			return n
		}
		if text, ok := value.(string); ok {
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
				if t, err := time.Parse(layout, text); err == nil && t.Year() > 1970 {
					return float64(t.UnixMilli())
				}
			}
		}
		return nil
	}
	return value
}

// Row is one row of a table.
type Row struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Cells are the values of the columns by id.
	Cells  map[string]any `json:"cells,omitempty"`
	Active bool           `json:"active,omitempty"`
}

// rows returns the rows of a table, with every column.
func (t *Table) rows(d documents, settings map[string]string) ([]Row, bool) {
	value := d.resolve(t.From)
	var entries []any
	switch node := value.(type) {
	case []any:
		entries = node
	case map[string]any:
		// An object by id.
		for _, key := range slices.Sorted(maps.Keys(node)) {
			entry := map[string]any{"key": key}
			if fields, ok := node[key].(map[string]any); ok {
				maps.Copy(entry, fields)
			} else {
				entry["value"] = node[key]
			}
			entries = append(entries, entry)
		}
	default:
		return nil, false
	}
	rows := []Row{}
	seen := map[string]bool{}
	for _, entry := range entries {
		if len(rows) >= maxRows {
			break
		}
		var row Row
		if t.Fields == nil {
			row.ID = asText(entry)
		} else {
			row.ID, row.Name = asText(lookupField(entry, t.Fields.ID)), asText(lookupField(entry, t.Fields.Name))
			if row.ID == "" {
				row.ID = row.Name
			}
		}
		if row.ID == "" || seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		for _, column := range t.Columns {
			if cell := typed(scaled(scalar(lookup(entry, column.Path)), column.Scale), column.Type); cell != nil {
				if row.Cells == nil {
					row.Cells = map[string]any{}
				}
				row.Cells[column.ID] = cell
			}
		}
		row.Active = t.Active != nil && settings[t.Active.Setting] == row.ID
		rows = append(rows, row)
	}
	return rows, true
}

func lookupField(entry any, path string) any {
	if path == "" {
		return nil
	}
	return lookup(entry, path)
}

// checkInput checks the value of an input and returns it as it is used.
func checkInput(input Input, value string) (string, error) {
	fail := func(reason string) (string, error) {
		return "", fmt.Errorf("%w: %s %s", ErrInvalidInput, input.ID, reason)
	}
	if value == "" {
		if input.Default != nil && *input.Default != "" {
			value = *input.Default
		} else if input.Optional {
			return "", nil
		} else {
			return fail("is required")
		}
	}
	limit := input.MaxLength
	if limit == 0 {
		limit = 256
	}
	if utf8.RuneCountInString(value) > limit {
		return fail("is too long")
	}
	switch input.Type {
	case "number":
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || !regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(value) {
			return fail("is no number")
		}
		if input.Min != nil && n < *input.Min || input.Max != nil && n > *input.Max {
			return fail("is out of range")
		}
	case "boolean":
		if value != "true" && value != "false" {
			return fail("is no boolean")
		}
	case "select":
		if !slices.ContainsFunc(input.Options, func(option InputOption) bool { return option.Value == value }) {
			return fail("is no option")
		}
	}
	if input.Pattern != "" {
		re, err := regexp.Compile(`^(?:` + input.Pattern + `)$`)
		// Also without the blanks around it: a command loses them, and " /op" must not pass a pattern against "/op".
		if err != nil || !re.MatchString(value) || !re.MatchString(strings.TrimSpace(value)) {
			return fail("has the wrong format")
		}
	}
	return value, nil
}
