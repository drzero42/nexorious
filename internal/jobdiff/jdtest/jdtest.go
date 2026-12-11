// Package jdtest reads a Job's Diff for tests in any package: the lines that
// internal/jobdiff returns, so a test asserts on what the jobs API and the
// sync.diff notification show rather than on the changes table's rows. Only
// test code may import it; the module's guard test fails otherwise.
package jdtest

import (
	"context"
	"slices"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/jobdiff"
)

// Lines returns the Job's lines in any of lists, or all of them when no list
// is given, failing the test on an error.
func Lines(t testing.TB, db bun.IDB, jobID string, lists ...enum.ChangeType) []jobdiff.Line {
	t.Helper()
	all, err := jobdiff.Lines(context.Background(), db, jobID)
	if err != nil {
		t.Fatalf("read diff of job %s: %v", jobID, err)
	}
	if len(lists) == 0 {
		return all
	}
	var out []jobdiff.Line
	for _, l := range all {
		if slices.Contains(lists, l.List) {
			out = append(out, l)
		}
	}
	return out
}

// Titles returns the lines' titles, in order; an empty slice, not nil, when
// there are none.
func Titles(lines []jobdiff.Line) []string {
	out := []string{}
	for _, l := range lines {
		out = append(out, l.Title)
	}
	return out
}
