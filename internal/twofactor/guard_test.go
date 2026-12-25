package twofactor

import (
	"go/token"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

var writes = repotest.NewWriteScanner([]string{"user_two_factor", "recovery_codes", "pending_logins"}, nil)

// TestOnlyThisPackageWritesTwoFactorTables is the write guard: no non-test Go
// file outside this package writes the Two-factor sign-in tables.
func TestOnlyThisPackageWritesTwoFactorTables(t *testing.T) {
	const self = "github.com/drzero42/nexorious/internal/twofactor"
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
		t.Errorf("%s\n\twrites to the Two-factor sign-in tables belong in internal/twofactor", v)
	}
}

// TestWriteGuardCatchesAWriteElsewhere pins that the guard sees a raw write
// and leaves a read alone.
func TestWriteGuardCatchesAWriteElsewhere(t *testing.T) {
	src := "package x\nfunc f() {\n\tdb.NewRaw(`DELETE FROM pending_logins WHERE user_id = ?`, k)\n\tdb.NewRaw(`SELECT wrong_codes FROM user_two_factor`)\n}\n"
	got := writes.WritesInFile(t, token.NewFileSet(), "x.go", src)
	if len(got) != 1 {
		t.Errorf("found %d writes, want 1 (the DELETE): %v", len(got), got)
	}
}
