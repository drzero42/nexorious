package storefront

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeLibrary sends its batches as a storefront library would.
type fakeLibrary struct {
	batches [][]storefrontadapter.ExternalGameEntry
	extras  []storefrontadapter.OwnedExtra
}

func (f *fakeLibrary) GetLibrary(_ context.Context, _ int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	for _, b := range f.batches {
		if err := onBatch(b); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeLibrary) GetOwnedExtras(context.Context) ([]storefrontadapter.OwnedExtra, error) {
	return f.extras, nil
}

// fakeConcepts answers each title ID from concepts, or with err, and counts
// the calls per title ID.
type fakeConcepts struct {
	concepts map[string]string
	err      map[string]error
	calls    map[string]int
}

func (f *fakeConcepts) Resolve(_ context.Context, titleID string, _ map[string]string) (string, error) {
	f.calls[titleID]++
	if err := f.err[titleID]; err != nil {
		return "", err
	}
	return f.concepts[titleID], nil
}

// A PlayStation Store game's Store ID is its concept (#2122): a game whose
// Store link already holds one reuses it without a catalog call; a game
// without one costs exactly one call, which sets its Store ID and its Store
// link. A failed or empty resolution leaves the game without either, so the
// stored Store link is kept and the game goes to the title search.
func TestPlayStationStoreLibrary_Concepts(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	other := seedUser(t)
	stored := "111"
	egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "playstation-store", ExternalID: "CUSA1", StoreLink: &stored})
	egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "playstation-store", ExternalID: "CUSA2"})
	// Another user's Store link for the same title ID is not this user's.
	elsewhere := "999"
	egtest.Insert(t, testDB, egtest.Game{UserID: other, Storefront: "playstation-store", ExternalID: "CUSA3", StoreLink: &elsewhere})

	concepts := &fakeConcepts{
		concepts: map[string]string{"CUSA1": "should-not-be-asked", "CUSA2": "222", "CUSA3": "333"},
		err:      map[string]error{"CUSA4": errors.New("catalog down")},
		calls:    map[string]int{},
	}
	inner := &fakeLibrary{
		batches: [][]storefrontadapter.ExternalGameEntry{
			{{ExternalID: "CUSA1"}, {ExternalID: "CUSA2"}},
			{{ExternalID: "CUSA3"}, {ExternalID: "CUSA4"}, {ExternalID: "CUSA5"}},
		},
		extras: []storefrontadapter.OwnedExtra{{ExternalID: "EXTRA"}},
	}
	lib := &playStationStoreLibrary{inner: inner, db: testDB, userID: userID, concepts: concepts}

	got := map[string]storefrontadapter.ExternalGameEntry{}
	if err := lib.GetLibrary(ctx, 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e
		}
		return nil
	}); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}

	for titleID, want := range map[string]struct {
		storeID, storeLink string
		calls              int
	}{
		"CUSA1": {"111", "", 0},    // stored concept reused; Seen keeps the stored link
		"CUSA2": {"222", "222", 1}, // stored game without one
		"CUSA3": {"333", "333", 1}, // new to this user
		"CUSA4": {"", "", 1},       // catalog error
		"CUSA5": {"", "", 1},       // no concept for the title
	} {
		e := got[titleID]
		if e.IGDBStoreID != want.storeID || e.StoreLink != want.storeLink || concepts.calls[titleID] != want.calls {
			t.Errorf("%s: Store ID %q, Store link %q, %d calls; want %q, %q, %d",
				titleID, e.IGDBStoreID, e.StoreLink, concepts.calls[titleID], want.storeID, want.storeLink, want.calls)
		}
	}

	extras, err := lib.GetOwnedExtras(ctx)
	if err != nil || len(extras) != 1 || extras[0].ExternalID != "EXTRA" {
		t.Errorf("GetOwnedExtras = %+v, %v; want the library's extras", extras, err)
	}
}
