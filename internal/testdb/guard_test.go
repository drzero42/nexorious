package testdb_test

import (
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestOnlyTestsLinkTestDB keeps the container helper and its dependencies out
// of every binary: no package imports it outside its tests.
func TestOnlyTestsLinkTestDB(t *testing.T) {
	out := repotest.GoList(t, "-f", `{{.ImportPath}}{{range .Imports}}{{"\t"}}{{.}}{{end}}`, "./...")
	const self = "github.com/drzero42/nexorious/internal/testdb"
	listed := 0
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		listed++
		for _, imp := range fields[1:] {
			if imp == self {
				t.Errorf("%s imports %s; only _test.go files may", fields[0], self)
			}
		}
	}
	if listed < 20 {
		t.Fatalf("listed only %d packages; go list output looks wrong:\n%s", listed, out)
	}
}
