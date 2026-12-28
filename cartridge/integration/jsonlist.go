package integration

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// changeJSONList changes the list at the dot path of a JSON document and leaves the rest of the file as it is.
func changeJSONList(content string, at string, change func([]any) ([]any, error)) ([]byte, error) {
	content = strings.TrimPrefix(content, "\ufeff")
	if strings.TrimSpace(content) == "" {
		content = "[]"
		if at != "" {
			content = "{}"
		}
	}
	if !gjson.Valid(content) {
		return nil, fmt.Errorf("the file is no valid JSON")
	}
	list := []any{}
	existing := gjson.Parse(content)
	if at != "" {
		existing = existing.Get(at)
	}
	if existing.Exists() && existing.Type != gjson.Null {
		if !existing.IsArray() {
			return nil, fmt.Errorf("the file has no list at %q", at)
		}
		// The numbers stay as they are written: a Steam ID does not fit into a float64.
		decoder := json.NewDecoder(strings.NewReader(existing.Raw))
		decoder.UseNumber()
		if err := decoder.Decode(&list); err != nil {
			return nil, err
		}
	}
	list, err := change(list)
	if err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, err
	}
	if at == "" {
		return append(encoded, '\n'), nil
	}
	result, err := sjson.SetRaw(content, at, string(encoded))
	return []byte(result), err
}
