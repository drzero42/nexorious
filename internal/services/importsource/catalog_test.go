package importsource

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEnglishCatalogHasEverySource fails when a registered source has no
// description or no features in the SPA's English sync catalog
// (importExport.sources.<slug>), so the import page would show the
// registry's English text in every language.
func TestEnglishCatalogHasEverySource(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out, err := exec.Command(gobin, "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		t.Fatalf("go list -m: %v", err)
	}
	root := strings.TrimSpace(string(out))
	raw, err := os.ReadFile(filepath.Join(root, "ui", "frontend", "src", "i18n", "locales", "en", "sync.json"))
	if err != nil {
		t.Fatalf("read English sync catalog: %v", err)
	}
	var catalog struct {
		ImportExport struct {
			Sources map[string]struct {
				Description string            `json:"description"`
				Features    map[string]string `json:"features"`
			} `json:"sources"`
		} `json:"importExport"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatalf("parse English sync catalog: %v", err)
	}
	if len(All()) == 0 {
		t.Fatal("no import sources registered")
	}
	for _, src := range All() {
		entry, ok := catalog.ImportExport.Sources[src.Slug]
		switch {
		case !ok:
			t.Errorf("import source %q has no importExport.sources entry in ui/frontend/src/i18n/locales/en/sync.json", src.Slug)
		case entry.Description == "":
			t.Errorf("import source %q has no description in ui/frontend/src/i18n/locales/en/sync.json", src.Slug)
		case len(entry.Features) == 0:
			t.Errorf("import source %q has no features in ui/frontend/src/i18n/locales/en/sync.json", src.Slug)
		}
	}
}
