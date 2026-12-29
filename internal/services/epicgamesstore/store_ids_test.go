package epicgamesstore

import (
	"errors"
	"maps"
	"slices"
	"testing"

	epicgames "github.com/drzero42/go-epicgames"
)

// syncStoreIDs runs GetLibrary over fake's library and returns each emitted
// game's IGDBStoreID by external ID.
func syncStoreIDs(t *testing.T, fake *fakeEpic) map[string]string {
	t.Helper()
	synced := sync(t, fake, storedSignIn())
	if synced.err != nil {
		t.Fatalf("GetLibrary: %v", synced.err)
	}
	got := map[string]string{}
	for id, e := range synced.games {
		got[id] = e.IGDBStoreID
	}
	return got
}

// owned is a game of the library in a namespace.
func owned(app, title, namespace string) fakeThing {
	return fakeThing{app: app, namespace: namespace, id: "c-" + app, title: title}
}

func baseGame(id, title string) epicgames.Offer {
	return epicgames.Offer{ID: id, Title: title, OfferType: "BASE_GAME", Status: "ACTIVE"}
}

func TestEpicAdapter_SoleGameOfNamespaceTakesItsBaseGameOffer(t *testing.T) {
	fake := &fakeEpic{
		things: []fakeThing{owned("app1", "1000xRESIST", "ns1")},
		offers: func(string) ([]epicgames.Offer, error) {
			// The offer's title need not match the game's.
			return []epicgames.Offer{baseGame("offer1", "1000xRESIST Deluxe")}, nil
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
	offers := map[string][]epicgames.Offer{
		"qube":   {baseGame("qube-offer", "Q.U.B.E. 2")},
		"batman": {baseGame("batman-offer", "The Telltale Batman Shadows Edition")},
		"ark":    {baseGame("ark-offer", "ARK: Survival Evolved"), baseGame("ark-ult", "ARK: Ultimate Survivor Edition")},
		"tow":    {baseGame("tow-retail", "The Outer Worlds Retail"), baseGame("tow-pre", "The Outer Worlds Pre-Purchase")},
	}
	fake := &fakeEpic{
		things: []fakeThing{
			owned("qube-st", "Q.U.B.E. 2 Soundtrack", "qube"),
			owned("qube", "Q.U.B.E. 2", "qube"),
			owned("bat1", "Telltale Batman Season 1", "batman"),
			owned("bat2", "Telltale Batman Season 2", "batman"),
			owned("ark", "ARK: survival evolved", "ark"),
			owned("tow", "The Outer Worlds", "tow"),
		},
		offers: func(ns string) ([]epicgames.Offer, error) { return offers[ns], nil },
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
	fake := &fakeEpic{
		things: []fakeThing{owned("app1", "Maneater", "ns1")},
		offers: func(string) ([]epicgames.Offer, error) {
			return []epicgames.Offer{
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
		{"rate-limited", &epicgames.RateLimitError{Service: epicgames.ServiceCatalog, Answer: &epicgames.Error{Status: 429}}},
		{"token refused", epicgames.ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []string
			fake := &fakeEpic{
				things: []fakeThing{owned("a", "A", "ns1"), owned("b", "B", "ns2"), owned("c", "C", "ns3"), owned("d", "D", "ns4")},
				offers: func(ns string) ([]epicgames.Offer, error) {
					asked = append(asked, ns)
					switch ns {
					case "ns1":
						return nil, errors.New("epic catalog returned status 500")
					case "ns3":
						return nil, tc.stop
					}
					return []epicgames.Offer{baseGame(ns+"-offer", "x")}, nil
				},
			}
			got := syncStoreIDs(t, fake)
			want := map[string]string{"a": "", "b": "ns2-offer", "c": "", "d": ""}
			if !maps.Equal(got, want) {
				t.Errorf("store IDs = %v, want %v", got, want)
			}
			if !slices.Equal(asked, []string{"ns1", "ns2", "ns3"}) {
				t.Errorf("asked for %v, want ns1, ns2, ns3 and no more", asked)
			}
		})
	}
}
