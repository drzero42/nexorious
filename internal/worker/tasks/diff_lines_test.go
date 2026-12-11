package tasks_test

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/jobdiff"
)

// diffLines returns the Job's Diff lines, failing the test on an error.
func diffLines(t *testing.T, jobID string) []jobdiff.Line {
	t.Helper()
	lines, err := jobdiff.Lines(context.Background(), testDB, jobID)
	if err != nil {
		t.Fatalf("read diff: %v", err)
	}
	return lines
}

// linesIn returns the Job's Diff lines in list.
func linesIn(t *testing.T, jobID string, list enum.ChangeType) []jobdiff.Line {
	t.Helper()
	var out []jobdiff.Line
	for _, l := range diffLines(t, jobID) {
		if l.List == list {
			out = append(out, l)
		}
	}
	return out
}

// countLines returns how many of the Job's Diff lines are in list.
func countLines(t *testing.T, jobID string, list enum.ChangeType) int {
	t.Helper()
	return len(linesIn(t, jobID, list))
}

// countAllLines returns how many Diff lines the Job has.
func countAllLines(t *testing.T, jobID string) int {
	t.Helper()
	return len(diffLines(t, jobID))
}
