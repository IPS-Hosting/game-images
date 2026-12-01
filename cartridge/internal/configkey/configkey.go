// Package configkey holds the key and value rules of managed config files (SPEC §10.1) that
// validation, rendering and applying share: dot paths of json/yaml keys, element paths of xml
// keys, literal kinds of values and the characters XML allows.
package configkey

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Value kinds of json and yaml config values.
const (
	String = "string"
	Number = "number"
	Bool   = "bool"
)

var (
	numberPattern  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
	namePattern    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_:-]*$`)
	segmentPattern = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_:-]*)(?:\[([A-Za-z_][A-Za-z0-9_:-]*)=([^\]\r\n\x00]*)\])?$`)
)

// IsNumber reports whether value has the decimal number syntax of the format.
func IsNumber(value string) bool { return numberPattern.MatchString(value) }

// IsXMLName reports whether name is a valid element or attribute name of an xml key.
func IsXMLName(name string) bool { return namePattern.MatchString(name) }

// LiteralKind returns the kind a rendered value can be written as: Bool for true/false,
// Number for the decimal number syntax, otherwise "".
func LiteralKind(value string) string {
	switch {
	case value == "true" || value == "false":
		return Bool
	case IsNumber(value):
		return Number
	}
	return ""
}

// SplitPath splits a json/yaml key at unescaped dots; "\." is a literal dot.
func SplitPath(key string) []string {
	var segments []string
	var current strings.Builder
	for i := 0; i < len(key); i++ {
		switch {
		case key[i] == '\\' && i+1 < len(key) && key[i+1] == '.':
			current.WriteByte('.')
			i++
		case key[i] == '.':
			segments = append(segments, current.String())
			current.Reset()
		default:
			current.WriteByte(key[i])
		}
	}
	return append(segments, current.String())
}

// Segment is one element step of an xml key: a name and an optional attribute predicate.
type Segment struct {
	Name, Attr, Value string
}

// ParseXML splits "A.B[attr=value].C" or "A.B@attr" into element steps and the target
// attribute. Predicate values may contain "." and "@" but not "]".
func ParseXML(key string) ([]Segment, string, error) {
	var parts []string
	attr, start, inPredicate, hasAttr := "", 0, false, false
	for i := 0; i < len(key) && !hasAttr; i++ {
		switch {
		case key[i] == '[' && !inPredicate:
			inPredicate = true
		case key[i] == ']' && inPredicate:
			inPredicate = false
		case (key[i] == '.' || key[i] == '@') && !inPredicate:
			parts = append(parts, key[start:i])
			start = i + 1
			if key[i] == '@' {
				attr, hasAttr = key[i+1:], true
			}
		}
	}
	if !hasAttr {
		parts = append(parts, key[start:])
	}
	if hasAttr && !IsXMLName(attr) {
		return nil, "", fmt.Errorf("invalid attribute name in key %q", key)
	}
	segments := make([]Segment, 0, len(parts))
	for _, part := range parts {
		match := segmentPattern.FindStringSubmatch(part)
		if match == nil {
			return nil, "", fmt.Errorf("invalid element path in key %q (A.B.C, A.B[attr=value] or A.B@attr; predicate values must not contain ])", key)
		}
		segments = append(segments, Segment{Name: match[1], Attr: match[2], Value: match[3]})
	}
	return segments, attr, nil
}

// CheckXMLText rejects values that cannot appear in an XML 1.0 document: invalid UTF-8 and
// characters outside the XML Char production.
func CheckXMLText(value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("value is not valid UTF-8")
	}
	for _, r := range value {
		if !(r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)) {
			return fmt.Errorf("value contains the character %U, which XML 1.0 does not allow", r)
		}
	}
	return nil
}
