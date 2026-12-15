package decision_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// The guards of a Decision's ownership: this package is the only non-test Go
// code that locks a set of editions for a Decision or skips a sync's items,
// and it links neither the HTTP layer nor the workers.

const (
	modulePath       = "github.com/drzero42/nexorious"
	selfPath         = modulePath + "/internal/decision"
	externalGamePath = modulePath + "/internal/externalgame"
)

// decisionCalls returns the positions in a Go file that make a Decision
// outside this module: a use of externalgame.LockEditions (under whatever name
// the file imports the package), and of a SkipItems method on any value, the
// lifecycle's Skip of a sync's items. A use is a call or the function taken as
// a value, which this module itself does. A method's name is all the source
// shows of its receiver, so any SkipItems counts. CompleteItems is left open:
// Settle in the match worker completes items with it.
func decisionCalls(t *testing.T, fset *token.FileSet, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	egName := ""
	for _, imp := range f.Imports {
		if path, _ := strconv.Unquote(imp.Path.Value); path == externalGamePath {
			egName = "externalgame"
			if imp.Name != nil {
				egName = imp.Name.Name
			}
		}
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "SkipItems":
			found = append(found, fset.Position(sel.Pos()).String()+": SkipItems")
		case "LockEditions":
			if x, ok := sel.X.(*ast.Ident); ok && egName != "" && x.Name == egName {
				found = append(found, fset.Position(sel.Pos()).String()+": externalgame.LockEditions")
			}
		}
		return true
	})
	return found
}

// TestOnlyThisModuleMakesDecisions is the ownership guard: no non-test Go
// file outside this package and internal/externalgame calls
// externalgame.LockEditions or the lifecycle's SkipItems. Make a Match, Skip
// or Unskip through decision.Module instead. The files come from go list, so
// other branches' sources under .worktrees/ are not scanned.
func TestOnlyThisModuleMakesDecisions(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == selfPath || file.ImportPath == externalGamePath {
			continue
		}
		scanned++
		for _, pos := range decisionCalls(t, fset, file.Path, nil) {
			t.Errorf("%s; make a Decision through internal/decision", pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// TestDecisionCallScan pins what the ownership guard catches, so a matcher
// that never fires cannot pass silently.
func TestDecisionCallScan(t *testing.T) {
	const eg = `import "` + externalGamePath + `"` + "\n"
	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{
		{"lock editions", eg + `func f() { externalgame.LockEditions(ctx, tx, u, id) }`, true},
		{"lock editions, renamed import", `import ext "` + externalGamePath + `"` + "\n" + `func f() { ext.LockEditions(ctx, tx, u, id) }`, true},
		{"skip items", `func f() { h.lc.SkipItems(ctx, jobID, sel) }`, true},
		{"skip items as a value", `func f() { run(ctx, lc.SkipItems) }`, true},
		{"lock editions as a value", eg + `func f() { g := externalgame.LockEditions; _ = g }`, true},

		{"complete items", `func f() { w.LC.CompleteItems(ctx, jobID, sel) }`, false},
		{"another package's lock", `func f() { other.LockEditions(ctx) }`, false},
		{"comment", eg + "// externalgame.LockEditions(ctx, tx, u, id)\nfunc f() { _ = externalgame.ErrNotFound }", false},
		{"string", `func f() { log("SkipItems") }`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := decisionCalls(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n")
			if (len(got) > 0) != tc.want {
				t.Errorf("found %v, want a call: %v", got, tc.want)
			}
		})
	}
}

// TestDoesNotLinkTheHTTPLayerOrTheWorkers is the import guard: the handlers
// and the workers call this module, so it links neither.
func TestDoesNotLinkTheHTTPLayerOrTheWorkers(t *testing.T) {
	repotest.DoesNotLink(t, "internal/decision", "internal/api", "internal/worker/tasks")
}
