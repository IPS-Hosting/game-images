package cartridge

import (
	"strconv"
	"strings"
)

// VersionedField maps a JSON pointer pattern of the source document to the apiVersion that introduced the field. In
// patterns, "*" matches any single segment (array index or map key), and segments use RFC 6901 escaping.
type VersionedField struct {
	Path  string
	Since int
}

// VersionedFields lists the fields added after apiVersion 1 (SPEC §1.1). Every field of the first release is part of
// apiVersion 1, so the table starts empty. A field added later gets an entry with the next apiVersion, and APIVersion
// is raised to it: a definition that uses the field must declare that apiVersion, so the platform sends it only to
// drivers that implement it.
var VersionedFields = []VersionedField{}

// checkVersionedFields rejects fields that are newer than the apiVersion the definition declares.
func (v *validator) checkVersionedFields() {
	if v.definition.raw == nil {
		return
	}
	walkPointers(v.definition.raw, nil, func(pointer []string) {
		for _, field := range VersionedFields {
			if field.Since > v.definition.APIVersion && matchPointer(field.Path, pointer) {
				v.add(pointerString(pointer), "needs apiVersion %d (the definition declares %d)", field.Since, v.definition.APIVersion)
			}
		}
	})
}

// pointerString formats pointer segments as a JSON pointer (RFC 6901).
func pointerString(pointer []string) string {
	escape := strings.NewReplacer("~", "~0", "/", "~1")
	var b strings.Builder
	for _, segment := range pointer {
		b.WriteString("/" + escape.Replace(segment))
	}
	return b.String()
}

// walkPointers calls visit with the pointer segments of every non-null value below the
// root (the root itself excluded).
func walkPointers(value any, pointer []string, visit func([]string)) {
	if value == nil {
		return
	}
	if len(pointer) > 0 {
		visit(pointer)
	}
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			walkPointers(child, append(pointer[:len(pointer):len(pointer)], key), visit)
		}
	case []any:
		for i, child := range node {
			walkPointers(child, append(pointer[:len(pointer):len(pointer)], strconv.Itoa(i)), visit)
		}
	}
}

// matchPointer matches unescaped pointer segments against a pattern like /install/*/beta.
func matchPointer(pattern string, pointer []string) bool {
	segments := strings.Split(strings.TrimPrefix(pattern, "/"), "/")
	if len(segments) != len(pointer) {
		return false
	}
	for i, segment := range segments {
		segment = strings.NewReplacer("~1", "/", "~0", "~").Replace(segment)
		if segment != "*" && segment != pointer[i] {
			return false
		}
	}
	return true
}
