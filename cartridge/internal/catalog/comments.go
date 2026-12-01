package catalog

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// internalMarker matches the work notes that do not belong into a published definition: status notes and to-dos.
var internalMarker = regexp.MustCompile(`\bSTATUS:|\bTODO\b|\bFIXME\b|\bXXX\b`)

// CheckComments rejects a definition of the catalog whose comments contain work notes (STATUS, TODO, FIXME, XXX).
// The definitions are public: a comment describes the current state of the definition, internal notes are kept
// elsewhere.
func CheckComments(data []byte) error {
	var problems []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		index := commentStart(line)
		if index < 0 {
			continue
		}
		if marker := internalMarker.FindString(line[index:]); marker != "" {
			problems = append(problems, fmt.Sprintf("line %d: the comment contains the work note %q (definitions are public)", number, marker))
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return nil
}

// commentStart returns the index of the YAML comment of a line, or -1. A # starts a comment at the start of the line
// or after whitespace, outside of quotes.
func commentStart(line string) int {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return i
		}
	}
	return -1
}
