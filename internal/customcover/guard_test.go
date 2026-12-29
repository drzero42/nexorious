package customcover_test

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// A query that selects g.cover_art_url itself sends IGDB's cover to a user who
// chose their own, so every read of a user's Game selects Columns instead.
func TestQueriesSelectTheCoverThroughColumns(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if strings.HasSuffix(file.ImportPath, "/internal/customcover") {
			continue
		}
		scanned++
		for _, l := range repotest.StringLiterals(t, fset, file.Path, nil, func(s string) bool {
			// A GROUP BY names the column Columns reads.
			s, _, _ = strings.Cut(s, "GROUP BY")
			return strings.Contains(s, "g.cover_art_url")
		}) {
			t.Errorf("%s selects g.cover_art_url; use customcover.Columns", l.Pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}
