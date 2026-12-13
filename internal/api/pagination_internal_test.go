package api

import "testing"

// pageSize is the one parser of per_page (#1823): too large clamps to the
// endpoint's maximum, anything unusable gets its default, and nothing is an
// error.
func TestPageSize(t *testing.T) {
	const def, maxSize = 25, 200
	tests := []struct {
		param string
		want  int
	}{
		{"", def},
		{"abc", def},
		{"0", def},
		{"-1", def},
		{"-99999999999999999999", def},
		{"1", 1},
		{"50", 50},
		{"200", maxSize},
		{"201", maxSize},
		{"99999999999999999999", maxSize},
	}
	for _, tt := range tests {
		if got := pageSize(tt.param, def, maxSize); got != tt.want {
			t.Errorf("pageSize(%q) = %d, want %d", tt.param, got, tt.want)
		}
	}
}
