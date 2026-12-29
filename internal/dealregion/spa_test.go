package dealregion

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/repotest"
)

// spaRegionsFile is the SPA's list of the deal regions its picker offers.
const spaRegionsFile = "ui/frontend/src/lib/deal-regions.ts"

// spaRegions parses the codes of DEAL_REGIONS from the SPA's source.
func spaRegions(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(repotest.Root(t), filepath.FromSlash(spaRegionsFile)))
	if err != nil {
		t.Fatalf("read %s: %v", spaRegionsFile, err)
	}
	_, block, ok := strings.Cut(string(src), "DEAL_REGIONS = [")
	if !ok {
		t.Fatalf("DEAL_REGIONS not found in %s", spaRegionsFile)
	}
	block, _, ok = strings.Cut(block, "]")
	if !ok {
		t.Fatalf("DEAL_REGIONS in %s has no closing bracket", spaRegionsFile)
	}
	var spa []string
	for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(block, -1) {
		spa = append(spa, m[1])
	}
	if len(spa) == 0 {
		t.Fatalf("no codes parsed from DEAL_REGIONS in %s", spaRegionsFile)
	}
	return spa
}

// TestSPAOffersEveryRegion fails when the SPA's deal region picker and the
// server's allowlist differ: a region missing from the picker cannot be
// chosen (#2000), and one the server lacks is refused when saved.
func TestSPAOffersEveryRegion(t *testing.T) {
	spa := spaRegions(t)
	seen := map[string]bool{}
	for _, code := range spa {
		if seen[code] {
			t.Errorf("%s lists %q twice", spaRegionsFile, code)
		}
		seen[code] = true
		if !Valid(code) {
			t.Errorf("%s lists %q, which the server refuses", spaRegionsFile, code)
		}
	}
	for _, code := range slices.Sorted(maps.Keys(codes)) {
		if !seen[code] {
			t.Errorf("%s lacks %q, so it cannot be chosen", spaRegionsFile, code)
		}
	}
}

// TestEnglishCatalogNamesEveryRegion fails when a region has no label in the
// SPA's English profile catalog. The SPA's catalog test holds every other
// language to English's keys.
func TestEnglishCatalogNamesEveryRegion(t *testing.T) {
	var catalog struct {
		DealRegions map[string]string `json:"dealRegions"`
	}
	repotest.EnglishCatalog(t, "profile", &catalog)
	for _, code := range slices.Sorted(maps.Keys(codes)) {
		if catalog.DealRegions[code] == "" {
			t.Errorf("region %q has no dealRegions entry in %s", code, repotest.CatalogPath("profile"))
		}
	}
}
