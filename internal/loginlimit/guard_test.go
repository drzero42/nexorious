package loginlimit

import (
	"go/token"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

var writes = repotest.NewWriteScanner([]string{"login_failures"}, nil)

// TestOnlyThisPackageWritesLoginFailures is the write guard: no non-test Go
// file outside this package writes login_failures.
func TestOnlyThisPackageWritesLoginFailures(t *testing.T) {
	const self = "github.com/drzero42/nexorious/internal/loginlimit"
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
		t.Errorf("%s\n\twrites to login_failures belong in internal/loginlimit", v)
	}
}

// TestWriteGuardCatchesAWriteElsewhere pins that the guard sees a raw write
// and leaves a read alone.
func TestWriteGuardCatchesAWriteElsewhere(t *testing.T) {
	src := "package x\nfunc f() {\n\tdb.NewRaw(`DELETE FROM login_failures WHERE key = ?`, k)\n\tdb.NewRaw(`SELECT failures FROM login_failures`)\n}\n"
	got := writes.WritesInFile(t, token.NewFileSet(), "x.go", src)
	if len(got) != 1 {
		t.Errorf("found %d writes, want 1 (the DELETE): %v", len(got), got)
	}
}
