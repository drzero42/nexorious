package jobdiff

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of the Diff's ownership: this package is the only non-test Go
// code that reads or writes the changes table, and it links none of the Job
// process or the HTTP layer.

const modulePath = "github.com/drzero42/nexorious"

// changesTable matches SQL that names the changes table where a statement
// takes a table: after FROM (so DELETE FROM too), JOIN, INTO, UPDATE, MERGE
// INTO or TRUNCATE (whose list may name other tables first), allowing
// whitespace, newlines, ONLY, TABLE, an optional public. and quotes. The
// (?:"|\b) after the name keeps longer names (changes_archive) out; English
// text that says "changes" without one of those keywords before it is not
// SQL and is let through.
var changesTable = regexp.MustCompile(`(?is)\b(?:` +
	`FROM|JOIN|INTO|UPDATE|` +
	`TRUNCATE(?:\s+TABLE)?(?:\s+ONLY)?(?:\s+[\w."]+\s*,)*` +
	`)\s+(?:ONLY\s+)?(?:"?public"?\s*\.\s*)?"?changes(?:"|\b)`)

// tableArg matches a query builder's table argument naming the table
// (Table("changes"), TableExpr("changes AS c")). The name is matched in lower
// case, so a "Changes" heading is not taken for it.
var tableArg = regexp.MustCompile(`^\s*(?:"?public"?\s*\.\s*)?"?changes"?(?:\s+(?i:AS\s+)?\w+)?\s*$`)

// namesTable reports whether the string s is SQL naming the changes table.
func namesTable(s string) bool {
	return changesTable.MatchString(s) || tableArg.MatchString(s)
}

// tableLiterals returns the position of each string literal in the Go source
// src that names the changes table. Struct tags are skipped.
func tableLiterals(t *testing.T, fset *token.FileSet, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	tags := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if field, ok := n.(*ast.Field); ok && field.Tag != nil {
			tags[field.Tag] = true
		}
		return true
	})
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || tags[lit] {
			return true
		}
		if s, err := strconv.Unquote(lit.Value); err == nil && namesTable(s) {
			found = append(found, fset.Position(lit.Pos()).String())
		}
		return true
	})
	return found
}

// TestOnlyThisPackageNamesTheChangesTable is the ownership guard: no non-test
// Go file outside this package has a string literal that is SQL naming the
// changes table. It reads source, not running queries, so it misses a table
// name split across literals or built at run time. The files come from go
// list, not a directory walk, so other branches' sources under .worktrees/
// are not scanned.
func TestOnlyThisPackageNamesTheChangesTable(t *testing.T) {
	self := modulePath + "/internal/jobdiff"
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, pos := range tableLiterals(t, fset, file.Path, nil) {
			t.Errorf("%s: names the changes table; read and write a Job's Diff through internal/jobdiff", pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// TestTableScan pins what the ownership guard catches, so a matcher that
// never fires cannot pass silently.
func TestTableScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{
		{"insert", "func f() { db.NewRaw(`INSERT INTO changes (id, job_id) VALUES (?, ?)`) }", true},
		{"select", "func f() { db.NewRaw(`SELECT c.title FROM changes c WHERE c.job_id = ?`) }", true},
		{"lower case join", `func f() { q.Where("x IN (select 1 from jobs j join changes l on l.job_id = j.id)") }`, true},
		{"delete", "func f() { db.NewRaw(`DELETE FROM changes WHERE created_at < ?`) }", true},
		{"newline", "func f() { db.NewRaw(`SELECT 1\n\t\tFROM\n\t\tchanges`) }", true},
		{"update", `func f() { db.NewRaw("UPDATE ONLY changes SET title = ?") }`, true},
		{"schema and quotes", `func f() { db.NewRaw("SELECT 1 FROM public.\"changes\"") }`, true},
		{"truncate list", `func f() { db.NewRaw("TRUNCATE TABLE jobs, changes CASCADE") }`, true},
		{"package level", "const q = `DELETE FROM changes`", true},
		{"builder table", `func f() { db.NewSelect().Table("changes") }`, true},
		{"builder table expr", `func f() { db.NewSelect().TableExpr("changes AS c") }`, true},

		{"comment", "// SELECT * FROM changes\nfunc f() {}", false},
		{"struct tag", "type M struct { C string `bun:\"changes\"` }", false},
		{"heading", `func f() { g := Group{Title: "Changes"}; _ = g }`, false},
		{"log message", `func f() { log("cleanup: deleted old changes") }`, false},
		{"prose", `func f() { log("no changes from the storefront") }`, false},
		{"longer table name", `func f() { db.NewRaw("SELECT 1 FROM changes_archive") }`, false},
		{"another table", `func f() { db.NewRaw("SELECT 1 FROM job_items") }`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tableLiterals(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n")
			if (len(got) > 0) != tc.want {
				t.Errorf("found %v, want a use: %v", got, tc.want)
			}
		})
	}
}

// TestDoesNotLinkTheJobProcess is the import guard: this package sits below
// the Job process and the HTTP layer, so it links neither.
func TestDoesNotLinkTheJobProcess(t *testing.T) {
	out := repotest.GoList(t, "-deps", "-f", "{{.ImportPath}}", modulePath+"/internal/jobdiff")
	deps := strings.Fields(out)
	if !slices.Contains(deps, modulePath+"/internal/externalgame") {
		t.Fatalf("deps lack internal/externalgame; go list output looks wrong:\n%s", out)
	}
	for _, banned := range []string{"/internal/joblifecycle", "/internal/worker/tasks", "/internal/api"} {
		for _, dep := range deps {
			if dep == modulePath+banned || strings.HasPrefix(dep, modulePath+banned+"/") {
				t.Errorf("internal/jobdiff links %s", dep)
			}
		}
	}
}
