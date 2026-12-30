// Package repotest holds helpers for the guard tests that check a rule across
// the repository: finding the go toolchain and the module root, checking that
// only tests import a package (OnlyTestsImport) and that a package does not
// link others (DoesNotLink), scanning Go source for writes to a table
// (WriteScanner), for string literals (StringLiterals) and for calls that take
// a file by its path (FileCallsNaming), and reading the SPA's English
// translation catalogs. Only tests import it.
package repotest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goTool returns the path of the go toolchain, and skips the test when it is
// not on PATH.
func goTool(t *testing.T) string {
	t.Helper()
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	return gobin
}

// Root returns the module's root directory, and skips the test when the go
// toolchain is not on PATH.
func Root(t *testing.T) string {
	t.Helper()
	out, err := exec.Command(goTool(t), "list", "-m", "-f", "{{.Dir}}").Output() //nolint:gosec // the go toolchain from PATH, constant arguments
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// GoList runs go list with args from the module root and returns its output.
// It skips the test when the go toolchain is not on PATH.
func GoList(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command(goTool(t), append([]string{"list"}, args...)...) //nolint:gosec // the go toolchain from PATH, arguments from the calling test
	cmd.Dir = Root(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// OnlyTestsImport fails the test for every package in the module whose
// non-test files import importPath, so a test-only helper stays out of the
// binaries.
func OnlyTestsImport(t *testing.T, importPath string) {
	t.Helper()
	out := GoList(t, "-f", `{{.ImportPath}}{{range .Imports}}{{"\t"}}{{.}}{{end}}`, "./...")
	listed := 0
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		listed++
		for _, imp := range fields[1:] {
			if imp == importPath {
				t.Errorf("%s imports %s; only _test.go files may", fields[0], importPath)
			}
		}
	}
	if listed < 20 {
		t.Fatalf("listed only %d packages; go list output looks wrong:\n%s", listed, out)
	}
}

// DoesNotLink fails the test for each package pkg links, directly or through
// another package, that is one of banned or below one of them. pkg and banned
// are paths inside the module, such as "internal/api".
func DoesNotLink(t *testing.T, pkg string, banned ...string) {
	t.Helper()
	module := strings.TrimSpace(GoList(t, "-m"))
	deps := strings.Fields(GoList(t, "-deps", "-f", "{{.ImportPath}}", module+"/"+pkg))
	if !slices.Contains(deps, module+"/"+pkg) {
		t.Fatalf("go list -deps lacks %s itself; its output looks wrong:\n%s", pkg, strings.Join(deps, "\n"))
	}
	for _, dep := range deps {
		for _, b := range banned {
			if full := module + "/" + b; dep == full || strings.HasPrefix(dep, full+"/") {
				t.Errorf("%s links %s", pkg, dep)
			}
		}
	}
}

// SourceFile is one Go file of a package in the module.
type SourceFile struct {
	ImportPath string // the package's import path
	Path       string // the file's absolute path
}

// SourceFiles lists every non-test Go file of every package in the module,
// cgo files and files excluded by build constraints included. The files come
// from go list, not a directory walk, so other branches' sources under
// .worktrees/ are not listed.
func SourceFiles(t *testing.T) []SourceFile {
	t.Helper()
	return goFiles(t, false)
}

// SourceAndTestFiles is SourceFiles with every package's test files as well,
// for a rule that test set-ups must follow too.
func SourceAndTestFiles(t *testing.T) []SourceFile {
	t.Helper()
	return goFiles(t, true)
}

// goFiles lists the Go files of every package in the module, its test files
// too when withTests is set.
func goFiles(t *testing.T, withTests bool) []SourceFile {
	t.Helper()
	lists := []string{"GoFiles", "CgoFiles", "IgnoredGoFiles"}
	if withTests {
		lists = append(lists, "TestGoFiles", "XTestGoFiles")
	}
	format := `{{.ImportPath}}{{"\t"}}{{.Dir}}`
	for _, l := range lists {
		format += `{{range .` + l + `}}{{"\t"}}{{.}}{{end}}`
	}
	out := GoList(t, "-f", format, "./...")
	var files []SourceFile
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(fields) < 2 {
			continue
		}
		for _, name := range fields[2:] {
			if !withTests && strings.HasSuffix(name, "_test.go") {
				continue
			}
			files = append(files, SourceFile{ImportPath: fields[0], Path: filepath.Join(fields[1], name)})
		}
	}
	return files
}

// CatalogPath is the repository path of the SPA's English catalog for a
// namespace, for naming it in a failure message.
func CatalogPath(ns string) string {
	return "ui/frontend/src/i18n/locales/en/" + ns + ".json"
}

// EnglishCatalog parses the SPA's English catalog for a namespace (errors,
// sync, ...) into v.
func EnglishCatalog(t *testing.T, ns string, v any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(Root(t), filepath.FromSlash(CatalogPath(ns))))
	if err != nil {
		t.Fatalf("read English %s catalog: %v", ns, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("parse English %s catalog: %v", ns, err)
	}
}
