package jobfailure

import (
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// TestEnglishCatalogHasEveryCode fails when a failure code has no entry in
// the SPA's English errors catalog, so the SPA would show the English message
// in every language. A code whose text has plural forms counts when its
// _other form is there.
func TestEnglishCatalogHasEveryCode(t *testing.T) {
	var catalog map[string]any
	repotest.EnglishCatalog(t, "errors", &catalog)
	if len(Codes()) == 0 {
		t.Fatal("no failure codes declared")
	}
	for _, id := range Codes() {
		_, plain := catalog[id].(string)
		_, plural := catalog[id+"_other"].(string)
		if !plain && !plural {
			t.Errorf("failure code %q has no entry in %s", id, repotest.CatalogPath("errors"))
		}
	}
}
