package cartridge

import "testing"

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
