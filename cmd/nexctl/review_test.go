package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/cliclient"
)

// fakeReview records what a review loop asked for.
type fakeReview struct {
	matched []string
	skipped []string
}

func (f *fakeReview) review(results []cliclient.IGDBCandidate, searchErr error) review {
	return review{
		search: func(string) ([]cliclient.IGDBCandidate, error) { return results, searchErr },
		match: func(it *reviewItem, igdbID int) error {
			f.matched = append(f.matched, fmt.Sprintf("%s=%d", it.id, igdbID))
			return nil
		},
		skip: func(it *reviewItem) error {
			f.skipped = append(f.skipped, it.id)
			return nil
		},
		matchedVerb: "matched",
		matchFailed: func(err error) string { return "match error: " + err.Error() },
	}
}

var reviewItems = []reviewItem{
	{id: "a", title: "Alpha", detail: "https://store/alpha"},
	{id: "b", title: "Beta"},
	{id: "c", title: "Gamma"},
}

var igdbResults = []cliclient.IGDBCandidate{
	{IgdbID: 10, Title: "Alpha", ReleaseDate: "2001"},
	{IgdbID: 20, Title: "Alpha 2", ReleaseDate: "2002"},
}

func TestReviewLoop(t *testing.T) {
	cases := []struct {
		name        string
		in          string
		results     []cliclient.IGDBCandidate
		searchErr   error
		wantMatched []string
		wantSkipped []string
		wantOut     []string
		notOut      []string
	}{
		{
			name:        "search and select, skip, next",
			in:          "s\n2\nk\nn\n",
			results:     igdbResults,
			wantMatched: []string{"a=20"},
			wantSkipped: []string{"b"},
			wantOut: []string{
				"\nAlpha\n  https://store/alpha\n",
				"   1) Alpha (2001)\n   2) Alpha 2 (2002)\nSelect [1]: ",
				"matched Alpha -> igdb 20\n",
				"skipped Beta\n",
				"\nGamma\n",
			},
		},
		{
			name:        "empty selection takes the first",
			in:          "s\n\n",
			results:     igdbResults,
			wantMatched: []string{"a=10"},
		},
		{
			name:    "invalid selection moves on",
			in:      "s\n9\nq\n",
			results: igdbResults,
			wantOut: []string{"invalid selection \"9\"\n", "\nBeta\n"},
		},
		{
			name:    "quit stops",
			in:      "q\n",
			results: igdbResults,
			notOut:  []string{"Beta"},
		},
		{
			name:    "EOF mid-selection stops",
			in:      "s\n",
			results: igdbResults,
			notOut:  []string{"Beta", "matched"},
		},
		{
			name:    "EOF at the prompt stops",
			in:      "",
			notOut:  []string{"Beta"},
			results: igdbResults,
		},
		{
			name:    "no results",
			in:      "s\nq\n",
			wantOut: []string{"No results found.\n", "\nBeta\n"},
		},
		{
			name:      "search error",
			in:        "s\nq\n",
			searchErr: errors.New("boom"),
			wantOut:   []string{"search failed: boom\n", "\nBeta\n"},
		},
		{
			name:    "unknown choice",
			in:      "x\nq\n",
			wantOut: []string{"Unknown choice; skipping to next.\n", "\nBeta\n"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var f fakeReview
			var out bytes.Buffer
			f.review(tc.results, tc.searchErr).run(strings.NewReader(tc.in), &out, reviewItems)
			if fmt.Sprint(f.matched) != fmt.Sprint(tc.wantMatched) {
				t.Errorf("matched = %v, want %v", f.matched, tc.wantMatched)
			}
			if fmt.Sprint(f.skipped) != fmt.Sprint(tc.wantSkipped) {
				t.Errorf("skipped = %v, want %v", f.skipped, tc.wantSkipped)
			}
			for _, w := range tc.wantOut {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output lacks %q:\n%s", w, out.String())
				}
			}
			for _, w := range tc.notOut {
				if strings.Contains(out.String(), w) {
					t.Errorf("output has %q:\n%s", w, out.String())
				}
			}
		})
	}
}

func TestReviewLoopReportsFailures(t *testing.T) {
	r := review{
		search:      func(string) ([]cliclient.IGDBCandidate, error) { return igdbResults, nil },
		match:       func(*reviewItem, int) error { return errors.New("conflict") },
		skip:        func(*reviewItem) error { return errors.New("gone") },
		matchedVerb: "resolved",
		matchFailed: func(err error) string { return "resolve error: " + err.Error() },
	}
	var out bytes.Buffer
	r.run(strings.NewReader("s\n1\nk\n"), &out, reviewItems[:2])
	for _, w := range []string{"resolve error: conflict\n", "skip error: gone\n"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output lacks %q:\n%s", w, out.String())
		}
	}
	if strings.Contains(out.String(), "resolved") {
		t.Errorf("a failed match printed the verb:\n%s", out.String())
	}
}
