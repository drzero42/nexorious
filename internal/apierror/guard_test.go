package apierror

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

const self = "github.com/drzero42/nexorious/internal/apierror"

// messageLiterals returns the string literals in f equal to one of messages.
// Struct tags are skipped: they name fields, not answers.
func messageLiterals(f *ast.File, messages []string) []*ast.BasicLit {
	tags := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if field, ok := n.(*ast.Field); ok && field.Tag != nil {
			tags[field.Tag] = true
		}
		return true
	})
	var found []*ast.BasicLit
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || tags[lit] {
			return true
		}
		if s, err := strconv.Unquote(lit.Value); err == nil && slices.Contains(messages, s) {
			found = append(found, lit)
		}
		return true
	})
	return found
}

// TestGenericMessagesAreWrittenOnlyHere fails on a string literal equal to
// a declared Code's English message in non-test Go outside this package, so
// a handler cannot answer with "not found" (or any generic message) and leave
// out its code. Struct tags and comments are not literals and are not
// checked. The files come from go list, not a directory walk, so other
// branches' sources under .worktrees/ are not scanned.
func TestGenericMessagesAreWrittenOnlyHere(t *testing.T) {
	out := repotest.GoList(t, "-f",
		`{{.ImportPath}}{{"\t"}}{{.Dir}}{{range .GoFiles}}{{"\t"}}{{.}}{{end}}{{range .CgoFiles}}{{"\t"}}{{.}}{{end}}{{range .IgnoredGoFiles}}{{"\t"}}{{.}}{{end}}`,
		"./...")
	messages := Messages()
	fset := token.NewFileSet()
	scanned := 0
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 2 || fields[0] == self {
			continue
		}
		for _, name := range fields[2:] {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(fields[1], name)
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			scanned++
			for _, lit := range messageLiterals(f, messages) {
				t.Errorf("%s: %s is an API error's message; return apierror.New with its Code instead",
					fset.Position(lit.Pos()), lit.Value)
			}
		}
	}
	if scanned == 0 {
		t.Fatal("no Go files scanned")
	}
}

// TestFindsAGenericMessageLiteral keeps the guard from passing vacuously:
// the literal check it relies on must see a message in a handler-shaped file.
func TestFindsAGenericMessageLiteral(t *testing.T) {
	src := `package x
func h() error { return echo.NewHTTPError(http.StatusNotFound, "not found") }
// "unauthorized" in a comment is fine
type T struct{ A string ` + "`json:\"unauthorized\"`" + ` }`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, lit := range messageLiterals(f, Messages()) {
		found = append(found, lit.Value)
	}
	if !slices.Equal(found, []string{`"not found"`}) {
		t.Fatalf("found %q, want only the handler's \"not found\"", found)
	}
}

// TestEnglishCatalogHasEveryCode fails when a declared code has no entry in
// the SPA's English errors catalog, so the SPA would show the server's
// English message in every language. A code whose text has plural forms
// counts when its _other form is there.
func TestEnglishCatalogHasEveryCode(t *testing.T) {
	var catalog map[string]any
	repotest.EnglishCatalog(t, "errors", &catalog)
	for _, id := range Codes() {
		_, plain := catalog[id].(string)
		_, plural := catalog[id+"_other"].(string)
		if !plain && !plural {
			t.Errorf("code %q has no entry in %s", id, repotest.CatalogPath("errors"))
		}
	}
}
