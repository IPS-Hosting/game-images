package cartridge

import (
	"strings"
	"testing"
)

func TestPrintfCoercesFloatsForIntegerVerbs(t *testing.T) {
	for _, tc := range []struct {
		format string
		args   []any
		want   string
	}{
		{"%dM", []any{3.7}, "3M"},
		{"%s-%d", []any{"a", 2.5}, "a-2"},
		{"%5.1f|%d", []any{1.25, 4.9}, "  1.2|4"},
		{"%*d", []any{3, 7.9}, "  7"},
		{"%[2]d-%[1]s", []any{"a", 10 / 3.0}, "3-a"},
		{"%[1]d %[1]d %d", []any{1.5, 2.5}, "1 1 2"},
		{"%[2]*[1]d", []any{4.2, 3}, "  4"},
		{"%%d %d", []any{6.6}, "%d 6"},
	} {
		got, err := printfFunc(tc.format, tc.args...)
		if err != nil {
			t.Fatalf("printf %q: %v", tc.format, err)
		}
		if got != tc.want {
			t.Errorf("printf %q %v = %q, want %q", tc.format, tc.args, got, tc.want)
		}
	}
}

func TestReplaceAndPrintfSizeLimit(t *testing.T) {
	long := strings.Repeat("a", 60000)
	if _, err := replaceFunc("a", long, long); err == nil {
		t.Fatal("replace: huge result accepted")
	}
	if got, err := replaceFunc("a", "bb", "xa"); err != nil || got != "xbb" {
		t.Fatalf("replace: %q %v", got, err)
	}
	if got, err := replaceFunc("zz", long, long); err != nil || got != long {
		t.Fatalf("replace without match: %v", err)
	}
	if _, err := printfFunc(strings.Repeat("%999999d", 3), 1, 2, 3); err == nil {
		t.Fatal("printf: huge widths accepted")
	}
	if _, err := printfFunc("%*d", 1000000, 1); err == nil {
		t.Fatal("printf: huge * width accepted")
	}
	if got, err := printfFunc("%05.1f|%d|%*d", 3.5, 3.0, 3, 7); err != nil || got != "003.5|3|  7" {
		t.Fatalf("printf: %q %v", got, err)
	}
}
