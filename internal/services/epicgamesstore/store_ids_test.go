package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// syncStoreIDs runs GetLibrary over library with offers answering
// NamespaceOffers, and returns each emitted game's IGDBStoreID by external ID.
func syncStoreIDs(t *testing.T, fake *fakeEpicClient) map[string]string {
	t.Helper()
	fake.configured = true
	fake.captureSnapshot = refreshed()
	a := NewAdapter(fake, "user1", MetadataCache{}, signedIn(), nil)
	got := map[string]string{}
	if err := a.GetLibrary(context.Background(), 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e.IGDBStoreID
		}
		return nil
	}); err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	return got
}

func baseGame(id, title string) catalogOffer {
	return catalogOffer{ID: id, Title: title, OfferType: "BASE_GAME", Status: "ACTIVE"}
}

func TestEpicAdapter_SoleGameOfNamespaceTakesItsBaseGameOffer(t *testing.T) {
	fake := &fakeEpicClient{
		library: []ExternalGameEntry{{ExternalID: "app1", Title: "1000xRESIST", Namespace: "ns1"}},
		offers: func(ns string) ([]catalogOffer, error) {
			// The offer's title need not match the game's.
			return []catalogOffer{baseGame("offer1", "1000xRESIST Deluxe")}, nil
		},
	}
	got := syncStoreIDs(t, fake)
	if got["app1"] != "offer1" {
		t.Errorf("IGDBStoreID = %q, want offer1", got["app1"])
	}
}

// A namespace an owned game shares with others (a soundtrack, a beta, another
// season), or that holds several base-game offers, gives a game the offer
// whose title is its own, ignoring case, and gives no offer to a game no
// offer's title names.
func TestEpicAdapter_SharedNamespaceGivesTheOfferByTitle(t *testing.T) {
	offers := map[string][]catalogOffer{
		"qube":   {baseGame("qube-offer", "Q.U.B.E. 2")},
		"batman": {baseGame("batman-offer", "The Telltale Batman Shadows Edition")},
		"ark":    {baseGame("ark-offer", "ARK: Survival Evolved"), baseGame("ark-ult", "ARK: Ultimate Survivor Edition")},
		"tow":    {baseGame("tow-retail", "The Outer Worlds Retail"), baseGame("tow-pre", "The Outer Worlds Pre-Purchase")},
	}
	fake := &fakeEpicClient{
		library: []ExternalGameEntry{
			{ExternalID: "qube-st", Title: "Q.U.B.E. 2 Soundtrack", Namespace: "qube"},
			{ExternalID: "qube", Title: "Q.U.B.E. 2", Namespace: "qube"},
			{ExternalID: "bat1", Title: "Telltale Batman Season 1", Namespace: "batman"},
			{ExternalID: "bat2", Title: "Telltale Batman Season 2", Namespace: "batman"},
			{ExternalID: "ark", Title: "ARK: survival evolved", Namespace: "ark"},
			{ExternalID: "tow", Title: "The Outer Worlds", Namespace: "tow"},
		},
		offers: func(ns string) ([]catalogOffer, error) { return offers[ns], nil },
	}
	got := syncStoreIDs(t, fake)
	want := map[string]string{
		"qube-st": "", "qube": "qube-offer",
		"bat1": "", "bat2": "",
		"ark": "ark-offer",
		"tow": "",
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: IGDBStoreID = %q, want %q", id, got[id], w)
		}
	}
}

// A namespace's add-ons and offers no longer sold are not the game's offer,
// so they neither are taken nor make the game's offer ambiguous.
func TestEpicAdapter_OnlyActiveBaseGameOffersCount(t *testing.T) {
	fake := &fakeEpicClient{
		library: []ExternalGameEntry{{ExternalID: "app1", Title: "Maneater", Namespace: "ns1"}},
		offers: func(string) ([]catalogOffer, error) {
			return []catalogOffer{
				{ID: "dlc", Title: "Maneater: Truth Quest", OfferType: "DLC", Status: "ACTIVE"},
				{ID: "old", Title: "Maneater", OfferType: "BASE_GAME", Status: "INACTIVE"},
				baseGame("offer1", "Maneater Apex Edition"),
			}, nil
		},
	}
	got := syncStoreIDs(t, fake)
	if got["app1"] != "offer1" {
		t.Errorf("IGDBStoreID = %q, want offer1", got["app1"])
	}
}

// A namespace whose offers Epic does not answer leaves its games without a
// store ID, and the lookups go on; a rate limit or a refused token ends them,
// leaving the namespaces not yet asked without one too. Neither fails the
// sync.
func TestEpicAdapter_StoreIDLookupFailuresDoNotFailTheSync(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop error
	}{
		{"rate-limited", fmt.Errorf("epic catalog: %w", storefrontadapter.ErrRateLimited)},
		{"token refused", errCatalogRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeEpicClient{
				library: []ExternalGameEntry{
					{ExternalID: "a", Title: "A", Namespace: "ns1"},
					{ExternalID: "b", Title: "B", Namespace: "ns2"},
					{ExternalID: "c", Title: "C", Namespace: "ns3"},
					{ExternalID: "d", Title: "D", Namespace: "ns4"},
				},
				offers: func(ns string) ([]catalogOffer, error) {
					switch ns {
					case "ns1":
						return nil, errors.New("epic catalog returned status 500")
					case "ns3":
						return nil, tc.stop
					}
					return []catalogOffer{baseGame(ns+"-offer", "x")}, nil
				},
			}
			got := syncStoreIDs(t, fake)
			want := map[string]string{"a": "", "b": "ns2-offer", "c": "", "d": ""}
			if !maps.Equal(got, want) {
				t.Errorf("store IDs = %v, want %v", got, want)
			}
			if !slices.Equal(fake.offerCalls, []string{"ns1", "ns2", "ns3"}) {
				t.Errorf("asked for %v, want ns1, ns2, ns3 and no more", fake.offerCalls)
			}
		})
	}
}
