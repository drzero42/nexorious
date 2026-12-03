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

// Go returns the path of the go toolchain, and skips the test when it is not
// on PATH.
func Go(t *testing.T) string {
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
	out, err := exec.Command(Go(t), "list", "-m", "-f", "{{.Dir}}").Output() //nolint:gosec // the go toolchain from PATH, constant arguments

	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// GoList runs go list with args from the module root and returns its output.
// It skips the test when the go toolchain is not on PATH.
func GoList(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command(Go(t), append([]string{"list"}, args...)...) //nolint:gosec // the go toolchain from PATH, arguments from the calling test
	cmd.Dir = Root(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list %v: %v\n%s", args, err, out)
	}
	return string(out)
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
