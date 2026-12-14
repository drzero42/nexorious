package importer

import (
	"go/token"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

const self = "github.com/drzero42/nexorious/internal/importer"

// TestDoesNotLinkTheHTTPLayerOrWorkers is the import guard: the HTTP layer
// and the Job workers sit above this module, so it links neither of them.
func TestDoesNotLinkTheHTTPLayerOrWorkers(t *testing.T) {
	repotest.DoesNotLink(t, "internal/importer", "internal/api", "internal/worker/tasks")
}

// namesExportFormat reports whether the string s is the export format's name
// or its current version, written whole. A sentence that mentions them, such
// as an apierror message, is not.
func namesExportFormat(s string) bool {
	return s == ExportFormat || s == ExportVersion
}

// TestOnlyThisModuleNamesTheExportFormat is the export format guard: no
// non-test Go file outside this module has the format's name or its current
// version as a string literal, so the exporter and the upload check cannot
// drift from the one definition here. Test files are not scanned: they write
// export files as fixtures.
func TestOnlyThisModuleNamesTheExportFormat(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, lit := range repotest.StringLiterals(t, fset, file.Path, nil, namesExportFormat) {
			t.Errorf("%s: names the Nexorious export format; use internal/importer's ExportFormat, ExportVersion or ReadExport", lit.Pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// TestOnlyThisModuleNamesThePoolsItem is the pools item guard: no non-test
// Go file outside this module has the pools item's key as a string literal,
// so a reader of job_items asks GameItemsOnly which items are games instead
// of filtering the key itself. Test files are not scanned.
func TestOnlyThisModuleNamesThePoolsItem(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	for _, file := range repotest.SourceFiles(t) {
		if file.ImportPath == self {
			continue
		}
		scanned++
		for _, lit := range repotest.StringLiterals(t, fset, file.Path, nil, namesPoolsItem) {
			t.Errorf("%s: names the Import pools item; use internal/importer's GameItemsOnly or ApplyPools", lit.Pos)
		}
	}
	if scanned < 100 {
		t.Fatalf("scanned only %d files; go list output looks wrong", scanned)
	}
}

// namesPoolsItem reports whether a string literal holds the pools item's
// key, alone or inside SQL.
func namesPoolsItem(s string) bool {
	return strings.Contains(s, poolsItemKey)
}

func TestPoolsItemScan(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"key", `const k = "__pools__"`, true},
		{"in sql", "func f() { q(`SELECT 1 FROM job_items WHERE item_key <> '__pools__'`) }", true},
		{"other key", `const k = "game_0"`, false},
		{"comment", "// the __pools__ item\nfunc f() {}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := repotest.StringLiterals(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n", namesPoolsItem)
			if (len(got) > 0) != tc.want {
				t.Errorf("found %v, want found=%v", got, tc.want)
			}
		})
	}
}

// TestExportFormatScan pins what the export format guard catches, so a
// matcher that never fires cannot pass silently.
func TestExportFormatScan(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{
		{"format", `func f() { d := Doc{Format: "nexorious-library"}; _ = d }`, true},
		{"version", `func f() { d := Doc{Version: "2.1"}; _ = d }`, true},
		{"version check", `func f(v string) bool { return v != "2.0" && v != "2.1" }`, true},
		{"package level", `const v = "2.1"`, true},

		{"message", `const m = "Only Nexorious library format versions 2.0 and 2.1 are supported."`, false},
		{"json-rpc", `func f() { r := Req{JSONRPC: "2.0"}; _ = r }`, false},
		{"struct tag", "type M struct { V string `json:\"2.1\"` }", false},
		{"comment", "// version \"2.1\"\nfunc f() {}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := repotest.StringLiterals(t, token.NewFileSet(), "x.go", "package p\n\n"+tc.src+"\n", namesExportFormat)
			if (len(got) > 0) != tc.want {
				t.Errorf("found %v, want a use: %v", got, tc.want)
			}
		})
	}
}
