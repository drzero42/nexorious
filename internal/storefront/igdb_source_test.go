package storefront

import "testing"

// The source is the number IGDB gives the storefront's store records, so a
// wrong one looks every game up among another store's IDs and finds none.
func TestIGDBSource(t *testing.T) {
	for _, tc := range []struct {
		storefront string
		source     int
	}{
		{"steam", 1},
		{"gog", 5},
		{"microsoft-store", 11},
		{"epic-games-store", 26},
		{"itch-io", 30},
		{"playstation-store", 36},
		{"humble-bundle", 0},
		// IGDB's Amazon records are not known to hold a library's product IDs
		// (docs/research/amazon-games-library-sync.md).
		{"amazon-games", 0},
		{"nintendo-eshop", 0},
	} {
		source, ok := IGDBSource(tc.storefront)
		if source != tc.source || ok != (tc.source != 0) {
			t.Errorf("IGDBSource(%q) = %d, %t, want %d, %t", tc.storefront, source, ok, tc.source, tc.source != 0)
		}
	}
	// Only the PlayStation Store's Store IDs name products loosely.
	for _, slug := range Slugs() {
		if got, want := LooseStoreIDs(slug), slug == "playstation-store"; got != want {
			t.Errorf("LooseStoreIDs(%q) = %t, want %t", slug, got, want)
		}
	}
}
