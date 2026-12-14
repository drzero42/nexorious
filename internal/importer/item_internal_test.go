package importer

import "testing"

func TestParseDate(t *testing.T) {
	tests := []struct {
		name, input string
		// want is the parsed date as "2006-01-02", or "" for nil.
		want string
	}{
		{"empty", "", ""},
		{"rfc3339", "2024-01-15T23:30:00-02:00", "2024-01-16"},
		{"date only", "2022-06-30", "2022-06-30"},
		{"unparseable", "not-a-date", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseDate(tc.input)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("parseDate(%q) = %v, want nil", tc.input, got)
				}
				return
			}
			if got == nil || got.Format("2006-01-02") != tc.want {
				t.Fatalf("parseDate(%q) = %v, want %s (UTC)", tc.input, got, tc.want)
			}
		})
	}
}
