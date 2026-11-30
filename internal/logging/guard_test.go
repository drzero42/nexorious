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

// correlationKeys are the Key constants the ContextHandler injects from ctx
// (KeyRequestID has no other writer to guard against). Code outside this
// package seeds them on ctx and never passes them as log attributes.
var correlationKeys = map[string]string{
	"KeyUserID":     "logging.WithUserID",
	"KeyJobID":      "logging.WithJobID",
	"KeyRiverJobID": "logging.WorkerMiddleware",
}

// correlationKeyUses returns, for each use of a correlationKeys constant in
// the Go source src, its position and the constant's name, under whatever
// name the file imports the package.
func correlationKeyUses(t *testing.T, fset *token.FileSet, name string, src any) [][2]string {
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
	var found [][2]string
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if _, guarded := correlationKeys[sel.Sel.Name]; !guarded {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
			found = append(found, [2]string{fset.Position(sel.Pos()).String(), sel.Sel.Name})
		}
		return true
	})
	return found
}

// TestNoCodeAddsCorrelationIDsByHand guards the correlation-id rule for
// user_id, job_id and river_job_id: the ContextHandler injects them from ctx,
// so no non-test Go file outside this package names logging.KeyUserID,
// KeyJobID or KeyRiverJobID. Code seeds the id on ctx instead, and a line
// about a different entity uses a distinct key (target_user_id,
// target_river_job_id). The one exception, WorkerErrorHandler's HandlePanic,
// lives in this package. The files come from go list, not a directory walk,
// so other branches' sources under .worktrees/ are not scanned.
func TestNoCodeAddsCorrelationIDsByHand(t *testing.T) {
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
			for _, use := range correlationKeyUses(t, fset, filepath.Join(fields[1], name), nil) {
				t.Errorf("%s: names logging.%s; the id comes from ctx via %s, and another entity's id needs a distinct key (docs/logging-conventions.md)",
					use[0], use[1], correlationKeys[use[1]])
			}
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong:\n%s", scanned, out)
	}
}

// TestCorrelationKeyScan pins what the guard catches, so a scan that never
// fires cannot pass silently.
func TestCorrelationKeyScan(t *testing.T) {
	const imp = `import "` + loggingImportPath + `"`
	for _, tc := range []struct {
		name string
		src  string
		want int
	}{
		{"log attribute", imp + "\nfunc f() { slog.Info(\"x\", logging.KeyUserID, id) }", 1},
		{"aliased import", `import lg "` + loggingImportPath + "\"\nfunc f() { slog.Info(\"x\", lg.KeyUserID, id) }", 1},
		{"package level", imp + "\nvar k = logging.KeyUserID", 1},
		{"job_id attribute", imp + "\nfunc f() { slog.Info(\"x\", logging.KeyJobID, id) }", 1},
		{"river_job_id attribute", imp + "\nfunc f() { slog.Info(\"x\", logging.KeyRiverJobID, id) }", 1},
		{"seeded on ctx", imp + "\nfunc f() { ctx = logging.WithUserID(ctx, id) }", 0},
		{"job seeded on ctx", imp + "\nfunc f() { ctx = logging.WithJobID(ctx, id) }", 0},
		{"distinct key", imp + "\nfunc f() { slog.Info(\"x\", \"target_river_job_id\", id) }", 0},
		{"other package's KeyUserID", "func f() { slog.Info(\"x\", other.KeyUserID, id) }", 0},
		{"other key", imp + "\nfunc f() { slog.Info(\"x\", logging.KeySource, s) }", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := correlationKeyUses(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n")
			if len(got) != tc.want {
				t.Errorf("found %d uses %v, want %d", len(got), got, tc.want)
			}
		})
	}
}
