package catalog

import (
	"strings"
	"testing"
)

func TestCheckComments(t *testing.T) {
	ok := "# The server saves on SIGINT.\nshort: test # TODOS app\nname: 'Server # TODO'\nurl: https://example.com/#TODO\n"
	if err := CheckComments([]byte(ok)); err != nil {
		t.Fatalf("clean definition: %v", err)
	}
	bad := "# STATUS: boot-tested\napiVersion: 1\n  timeout: 60 # TODO(M4): check\n"
	err := CheckComments([]byte(bad))
	if err == nil || !strings.Contains(err.Error(), "line 1") || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("expected lines 1 and 3, got %v", err)
	}
}
