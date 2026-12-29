package dlcimport

import (
	"go/token"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

var writes = repotest.NewWriteScanner([]string{"owned_extras"}, nil)

// TestOnlyThisPackageWritesOwnedExtras is the write guard: no non-test Go file
// outside this package writes owned_extras.
func TestOnlyThisPackageWritesOwnedExtras(t *testing.T) {
	const self = "github.com/drzero42/nexorious/internal/dlcimport"
	fset := token.NewFileSet()
	scanned := 0
	var violations []string
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		violations = append(violations, writes.WritesInFile(t, fset, file.Path, nil)...)
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
	for _, v := range violations {
		t.Errorf("%s\n\twrites to owned_extras belong in internal/dlcimport", v)
	}
}

// TestWriteGuardCatchesAWriteElsewhere pins that the guard sees a raw write
// and leaves a read alone.
func TestWriteGuardCatchesAWriteElsewhere(t *testing.T) {
	src := "package x\nfunc f() {\n\tdb.NewRaw(`DELETE FROM owned_extras WHERE user_id = ?`, u)\n\tdb.NewRaw(`SELECT title FROM owned_extras`)\n}\n"
	got := writes.WritesInFile(t, token.NewFileSet(), "x.go", src)
	if len(got) != 1 {
		t.Errorf("found %d writes, want 1 (the DELETE): %v", len(got), got)
	}
}

// TestDoesNotLinkTheJobProcess is the import guard: the check is not Job work,
// so this package links neither the Job process nor the HTTP layer.
func TestDoesNotLinkTheJobProcess(t *testing.T) {
	repotest.DoesNotLink(t, "internal/dlcimport", "internal/joblifecycle", "internal/worker/tasks", "internal/api")
}
