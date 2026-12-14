package importer

import (
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestEnglishCatalogHasEverySource fails when a registered source has no
// description or no features in the SPA's English sync catalog
// (importExport.sources.<slug>), so the import page would show the
// registry's English text in every language.
func TestEnglishCatalogHasEverySource(t *testing.T) {
	var catalog struct {
		ImportExport struct {
			Sources map[string]struct {
				Description string            `json:"description"`
				Features    map[string]string `json:"features"`
			} `json:"sources"`
		} `json:"importExport"`
	}
	repotest.EnglishCatalog(t, "sync", &catalog)
	if len(Sources()) == 0 {
		t.Fatal("no import sources registered")
	}
	path := repotest.CatalogPath("sync")
	for _, src := range Sources() {
		entry, ok := catalog.ImportExport.Sources[src.Slug]
		switch {
		case !ok:
			t.Errorf("import source %q has no importExport.sources entry in %s", src.Slug, path)
		case entry.Description == "":
			t.Errorf("import source %q has no description in %s", src.Slug, path)
		case len(entry.Features) == 0:
			t.Errorf("import source %q has no features in %s", src.Slug, path)
		}
	}
}
