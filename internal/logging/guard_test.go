package logging

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const loggingImportPath = "github.com/drzero42/nexorious/internal/logging"

// keyUserIDUses returns the position of each use of logging.KeyUserID in the
// Go source src, under whatever name the file imports the package.
func keyUserIDUses(t *testing.T, fset *token.FileSet, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	local := ""
	for _, imp := range f.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err == nil && path == loggingImportPath {
			local = "logging"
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
		if !ok || sel.Sel.Name != "KeyUserID" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
			found = append(found, fset.Position(sel.Pos()).String())
		}
		return true
	})
	return found
}

// TestNoCodeAddsUserIDByHand guards the correlation-id rule for user_id: the
// ContextHandler injects it from ctx, so no non-test Go file outside this
// package passes logging.KeyUserID as a log attribute. Code acting for one
// user seeds it with WithUserID instead. The files come from go list, not a
// directory walk, so other branches' sources under .worktrees/ are not
// scanned.
func TestNoCodeAddsUserIDByHand(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root, err := exec.Command(gobin, "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	cmd := exec.Command(gobin, "list", "-f",
		`{{.ImportPath}}{{"\t"}}{{.Dir}}{{range .GoFiles}}{{"\t"}}{{.}}{{end}}{{range .CgoFiles}}{{"\t"}}{{.}}{{end}}{{range .IgnoredGoFiles}}{{"\t"}}{{.}}{{end}}`,
		"./...")
	cmd.Dir = strings.TrimSpace(string(root))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	fset := token.NewFileSet()
	scanned := 0
	for line := range strings.Lines(string(out)) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(fields) < 2 || fields[0] == loggingImportPath {
			continue
		}
		for _, name := range fields[2:] {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			scanned++
			for _, pos := range keyUserIDUses(t, fset, filepath.Join(fields[1], name), nil) {
				t.Errorf("%s: adds user_id by hand; seed it with logging.WithUserID (docs/logging-conventions.md)", pos)
			}
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong:\n%s", scanned, out)
	}
}

// TestKeyUserIDScan pins what the guard catches, so a scan that never fires
// cannot pass silently.
func TestKeyUserIDScan(t *testing.T) {
	const imp = `import "` + loggingImportPath + `"`
	for _, tc := range []struct {
		name string
		src  string
		want int
	}{
		{"log attribute", imp + "\nfunc f() { slog.Info(\"x\", logging.KeyUserID, id) }", 1},
		{"aliased import", `import lg "` + loggingImportPath + "\"\nfunc f() { slog.Info(\"x\", lg.KeyUserID, id) }", 1},
		{"package level", imp + "\nvar k = logging.KeyUserID", 1},
		{"seeded on ctx", imp + "\nfunc f() { ctx = logging.WithUserID(ctx, id) }", 0},
		{"other package's KeyUserID", "func f() { slog.Info(\"x\", other.KeyUserID, id) }", 0},
		{"other key", imp + "\nfunc f() { slog.Info(\"x\", logging.KeySource, s) }", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := keyUserIDUses(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n")
			if len(got) != tc.want {
				t.Errorf("found %d uses %v, want %d", len(got), got, tc.want)
			}
		})
	}
}
