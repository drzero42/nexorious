package tasks

// Internal tests for unexported helpers in the tasks package.
// These use package tasks (not tasks_test) to access unexported symbols.

import (
	"testing"
)

// ---------------------------------------------------------------------------
// parseFlexibleDate
// ---------------------------------------------------------------------------

func TestParseFlexibleDate(t *testing.T) {
	rfc3339 := "2024-01-15T00:00:00Z"
	dateOnly := "2022-06-30"
	unparseable := "not-a-date"

	tests := []struct {
		name  string
		input *string
		// wantNil is true when the result must be nil; otherwise wantY/M/D give
		// the expected parsed date components.
		wantNil             bool
		wantY, wantM, wantD int
	}{
		{name: "nil", input: nil, wantNil: true},
		{name: "rfc3339", input: &rfc3339, wantY: 2024, wantM: 1, wantD: 15},
		{name: "date_only", input: &dateOnly, wantY: 2022, wantM: 6, wantD: 30},
		{name: "unparseable", input: &unparseable, wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := parseFlexibleDate(tc.input)
			if tc.wantNil {
				if result != nil {
					t.Errorf("expected nil, got %v", result)
				}
				return
			}
			if result == nil {
				t.Fatalf("expected non-nil result for %q", *tc.input)
			} else if result.Year() != tc.wantY || int(result.Month()) != tc.wantM || result.Day() != tc.wantD {
				t.Errorf("unexpected date: got %v, want %d-%02d-%02d", result, tc.wantY, tc.wantM, tc.wantD)
			}
		})
	}
}
