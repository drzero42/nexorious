package storefront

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

// The guards of ADR 0010: this package is the only non-test Go code that
// names the stored sign-in's column, and it links none of the HTTP layer or
// the Job process.

const modulePath = "github.com/drzero42/nexorious"

// credentialsColumn matches the column name, not longer names that start
// with it.
var credentialsColumn = regexp.MustCompile(`\bstorefront_credentials\b`)

// columnExceptions are the functions outside this package allowed to name
// the column, keyed by package import path and function name. There are none;
// a new one needs a reason the write cannot be the module's.
var columnExceptions = map[[2]string]bool{}

// healthColumn matches the health columns this package owns (health.go):
// last_fetched_at anywhere, and credentials_error. A literal that is exactly
// "credentials_error" is a JSON key (the connection routes), not the column,
// and healthLiteral lets it through.
var healthColumn = regexp.MustCompile(`\b(last_fetched_at|credentials_error)\b`)

// healthLiteral reports whether the string s names a health column.
func healthLiteral(s string) bool {
	return s != "credentials_error" && healthColumn.MatchString(s)
}

// columnLiterals returns each string literal in the Go source src that names
// the stored sign-in's column, with the function it is in ("" at package
// level). Struct tags are skipped: they name the model field, which is not
// guarded.
func columnLiterals(t *testing.T, fset *token.FileSet, name string, src any) []columnUse {
	t.Helper()
	return matchingLiterals(t, fset, name, src, credentialsColumn.MatchString)
}

// matchingLiterals returns each string literal in the Go source src for which
// match is true, with the function it is in ("" at package level), skipping
// struct tags.
func matchingLiterals(t *testing.T, fset *token.FileSet, name string, src any, match func(string) bool) []columnUse {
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
	var found []columnUse
	scan := func(fn string, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || tags[lit] {
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err == nil && match(s) {
				found = append(found, columnUse{pos: fset.Position(lit.Pos()).String(), fn: fn})
			}
			return true
		})
	}
	for _, decl := range f.Decls {
		fn := ""
		if d, ok := decl.(*ast.FuncDecl); ok {
			fn = d.Name.Name
		}
		scan(fn, decl)
	}
	return found
}

type columnUse struct {
	pos string
	fn  string
}

// TestOnlyThisPackageNamesTheCredentialsColumn is the ownership guard: no
// non-test Go file outside this package has a string literal naming
// user_sync_configs.storefront_credentials, apart from the functions in
// columnExceptions. It does not cover reads of the model field
// StorefrontCredentials, test fixtures, migrations, or deletes of whole
// user_sync_configs rows. The files come from go list, not a directory walk,
// so other branches' sources under .worktrees/ are not scanned.
func TestOnlyThisPackageNamesTheCredentialsColumn(t *testing.T) {
	self := modulePath + "/internal/storefront"
	fset := token.NewFileSet()
	scanned := 0
	usedExceptions := map[[2]string]bool{}
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, use := range columnLiterals(t, fset, file.Path, nil) {
			key := [2]string{file.ImportPath, use.fn}
			if columnExceptions[key] {
				usedExceptions[key] = true
				continue
			}
			t.Errorf("%s: names storefront_credentials; read and write the stored sign-in through internal/storefront (ADR 0010)", use.pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
	for key := range columnExceptions {
		if !usedExceptions[key] {
			t.Errorf("exception %s.%s no longer names the column; remove it from columnExceptions", key[0], key[1])
		}
	}
}

// TestOnlyThisPackageWritesHealth is the health guard: no non-test Go file
// outside this package has a string literal naming last_fetched_at, or naming
// credentials_error other than as the bare JSON key. Reads of the model fields
// (LastFetchedAt, CredentialsError) are not covered.
func TestOnlyThisPackageWritesHealth(t *testing.T) {
	self := modulePath + "/internal/storefront"
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, use := range matchingLiterals(t, fset, file.Path, nil, healthLiteral) {
			t.Errorf("%s: names a Connection health column; record health through internal/storefront (health.go)", use.pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// epicCacheTable matches the Epic metadata cache's table (epic_metadata_cache.go).
var epicCacheTable = regexp.MustCompile(`\bepic_metadata_cache\b`)

// TestOnlyThisPackageNamesTheEpicMetadataCache is the cache guard: no non-test
// Go file outside this package has a string literal naming
// epic_metadata_cache, so this package stays its only writer (#1722).
func TestOnlyThisPackageNamesTheEpicMetadataCache(t *testing.T) {
	self := modulePath + "/internal/storefront"
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, use := range matchingLiterals(t, fset, file.Path, nil, epicCacheTable.MatchString) {
			t.Errorf("%s: names epic_metadata_cache; read and write the Epic metadata cache through internal/storefront", use.pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// TestHealthScan pins what the health guard catches.
func TestHealthScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []string
	}{
		{"flag write", `func f() { q.Exec("UPDATE user_sync_configs SET credentials_error = true") }`, []string{"f"}},
		{"fetch boundary", `func g() { q.Where("completed_at > cfg.last_fetched_at") }`, []string{"g"}},
		{"bare fetch column", `func g() { q.Column("last_fetched_at") }`, []string{"g"}},
		{"json key", `func h() { m := map[string]any{"credentials_error": true}; _ = m }`, nil},
		{"struct tag", "type M struct { C bool `bun:\"credentials_error\"` }", nil},
		{"comment", "// last_fetched_at\nfunc f() {}", nil},
		{"longer name", `func f() { q.Where("last_fetched_at_x") }`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, use := range matchingLiterals(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n", healthLiteral) {
				got = append(got, use.fn)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("uses in %v, want %v", got, tc.want)
			}
		})
	}
}

// TestColumnScan pins what the ownership guard catches, so a scan that never
// fires cannot pass silently.
func TestColumnScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want []string // the functions of the uses found
	}{
		{"raw select", "func f() { db.NewRaw(`SELECT storefront_credentials FROM user_sync_configs`) }", []string{"f"}},
		{"where clause", `func g() { q.Where("storefront_credentials IS NULL") }`, []string{"g"}},
		{"package level", `const q = "UPDATE user_sync_configs SET storefront_credentials = ?"`, []string{""}},
		{"struct tag", "type M struct { C *string `bun:\"storefront_credentials\"` }", nil},
		{"comment", "// storefront_credentials\nfunc f() {}", nil},
		{"longer name", `func f() { q.Where("storefront_credentials_error") }`, nil},
		{"other column", `func f() { q.Where("credentials_error = true") }`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, use := range columnLiterals(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n") {
				got = append(got, use.fn)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("uses in %v, want %v", got, tc.want)
			}
		})
	}
}

// TestImportsNeitherHTTPNorJobs keeps the package below the layers that call
// it: it links neither internal/api, internal/worker/tasks nor
// internal/joblifecycle.
func TestImportsNeitherHTTPNorJobs(t *testing.T) {
	out := repotest.GoList(t, "-deps", "-f", "{{.ImportPath}}", modulePath+"/internal/storefront")
	deps := strings.Fields(out)
	if !slices.Contains(deps, modulePath+"/internal/crypto") {
		t.Fatalf("deps lack internal/crypto; go list output looks wrong:\n%s", out)
	}
	for _, banned := range []string{"/internal/api", "/internal/worker/tasks", "/internal/joblifecycle"} {
		if slices.Contains(deps, modulePath+banned) {
			t.Errorf("internal/storefront links %s%s", modulePath, banned)
		}
	}
}
