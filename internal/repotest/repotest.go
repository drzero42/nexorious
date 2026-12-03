// Package repotest holds helpers for the guard tests that check a rule across
// the repository: finding the go toolchain and the module root, and reading
// the SPA's English translation catalogs. Only tests import it.
package repotest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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
	return goFiles(t, `{{range .GoFiles}}{{"\t"}}{{.}}{{end}}{{range .CgoFiles}}{{"\t"}}{{.}}{{end}}{{range .IgnoredGoFiles}}{{"\t"}}{{.}}{{end}}`, false)
}

// SourceAndTestFiles is SourceFiles with every package's test files as well,
// for a rule that test set-ups must follow too.
func SourceAndTestFiles(t *testing.T) []SourceFile {
	t.Helper()
	return goFiles(t, `{{range .GoFiles}}{{"\t"}}{{.}}{{end}}{{range .CgoFiles}}{{"\t"}}{{.}}{{end}}{{range .IgnoredGoFiles}}{{"\t"}}{{.}}{{end}}{{range .TestGoFiles}}{{"\t"}}{{.}}{{end}}{{range .XTestGoFiles}}{{"\t"}}{{.}}{{end}}`, true)
}

// goFiles lists, for every package in the module, the files the go list
// template fileList names.
func goFiles(t *testing.T, fileList string, withTests bool) []SourceFile {
	t.Helper()
	out := GoList(t, "-f", `{{.ImportPath}}{{"\t"}}{{.Dir}}`+fileList, "./...")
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
