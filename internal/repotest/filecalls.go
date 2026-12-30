package repotest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// fileMethods are the methods that serve a file by its path: Echo's
// Context.File, Attachment and Inline.
var fileMethods = map[string]bool{"File": true, "Attachment": true, "Inline": true}

// FileCallsNaming returns the position of each call in the Go file name, read
// from src when it is not nil (as go/parser.ParseFile does), that takes a file
// by its path and has one of names in an argument. Such a call is one to a
// function of package os, to http.ServeFile, or to a method named File,
// Attachment or Inline. A name is a field or method ("FilePath" matches
// job.FilePath) or a package's function ("customcover.Path").
//
// It sees each call alone: a path first put in a variable is missed.
func FileCallsNaming(t *testing.T, fset *token.FileSet, name string, src any, names ...string) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	named := func(arg ast.Expr) bool {
		found := false
		ast.Inspect(arg, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return !found
			}
			for _, want := range names {
				pkg, field, qualified := strings.Cut(want, ".")
				if !qualified {
					pkg, field = "", want
				}
				if sel.Sel.Name != field {
					continue
				}
				if x, isIdent := sel.X.(*ast.Ident); !qualified || (isIdent && x.Name == pkg) {
					found = true
				}
			}
			return !found
		})
		return found
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fun, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, _ := fun.X.(*ast.Ident)
		takesAPath := fileMethods[fun.Sel.Name] ||
			(pkg != nil && (pkg.Name == "os" || (pkg.Name == "http" && fun.Sel.Name == "ServeFile")))
		if !takesAPath {
			return true
		}
		for _, arg := range call.Args {
			if named(arg) {
				found = append(found, fset.Position(call.Pos()).String())
				break
			}
		}
		return true
	})
	return found
}
