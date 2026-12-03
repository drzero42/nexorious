package migrations

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

const bunMigrateImportPath = "github.com/uptrace/bun/migrate"

// newMigratorCalls returns the position of each call to Bun's
// migrate.NewMigrator in the Go file at path, under whatever name the file
// imports the package.
func newMigratorCalls(t *testing.T, fset *token.FileSet, path string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	local := ""
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == bunMigrateImportPath {
			local = "migrate"
			if imp.Name != nil {
				local = imp.Name.Name
			}
		}
	}
	if local == "" {
		return nil
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "NewMigrator" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
			found = append(found, fset.Position(sel.Pos()).String())
		}
		return true
	})
	return found
}

// TestOnlyNewMigratorBuildsABunMigrator guards that every Bun migrator, the
// application's and every test set-up's, is built by NewMigrator: one built
// with Bun's defaults records a migration before running it, with no hook and
// no unique index, and nothing else would fail. Test files are scanned too.
func TestOnlyNewMigratorBuildsABunMigrator(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceAndTestFiles(t) {
		if file.ImportPath == "github.com/drzero42/nexorious/internal/db/migrations" && filepath.Base(file.Path) == "migrator.go" {
			continue
		}
		scanned++
		for _, pos := range newMigratorCalls(t, fset, file.Path, nil) {
			t.Errorf("%s: calls Bun's migrate.NewMigrator; build the migrator with migrations.NewMigrator", pos)
		}
	}
	if scanned == 0 {
		t.Fatal("no Go files scanned")
	}
}

// TestNewMigratorCallsFindsAliasedImports checks the guard against the forms
// a call can take.
func TestNewMigratorCallsFindsAliasedImports(t *testing.T) {
	cases := map[string]int{
		"package p\nimport bunmigrate \"github.com/uptrace/bun/migrate\"\nvar _ = bunmigrate.NewMigrator(nil, nil)\n": 1,
		"package p\nimport \"github.com/uptrace/bun/migrate\"\nvar _ = migrate.NewMigrator(nil, nil)\n":               1,
		"package p\nimport m \"github.com/uptrace/bun/migrate\"\nvar f = m.NewMigrator\n":                             1,
		"package p\nimport \"example.com/migrate\"\nvar _ = migrate.NewMigrator(nil)\n":                               0,
	}
	for src, want := range cases {
		if got := len(newMigratorCalls(t, token.NewFileSet(), "x.go", src)); got != want {
			t.Errorf("%q: %d calls found, want %d", src, got, want)
		}
	}
}
