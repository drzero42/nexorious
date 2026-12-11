package repotest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

// Literal is a string literal in Go source: its position and the function it
// is in ("" at package level).
type Literal struct{ Pos, Func string }

// StringLiterals returns each string literal in the Go file name, read from
// src when it is not nil (as go/parser.ParseFile does), whose unquoted value
// match accepts. Struct tags are skipped: they name model fields, not SQL. It
// sees each literal alone, so a name split across a + concatenation is missed.
func StringLiterals(t *testing.T, fset *token.FileSet, name string, src any, match func(string) bool) []Literal {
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
	var found []Literal
	for _, decl := range f.Decls {
		fn := ""
		if d, ok := decl.(*ast.FuncDecl); ok {
			fn = d.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING || tags[lit] {
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err == nil && match(s) {
				found = append(found, Literal{Pos: fset.Position(lit.Pos()).String(), Func: fn})
			}
			return true
		})
	}
	return found
}
