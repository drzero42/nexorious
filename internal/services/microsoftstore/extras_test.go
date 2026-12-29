package microsoftstore_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/microsoftstore"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// addOn is the catalog entry of an add-on of parent, of the catalog's kind.
func addOn(id, kind, title, parent string, gens []string, deps ...string) string {
	var p map[string]any
	_ = json.Unmarshal([]byte(catalogProduct(id, title, gens, deps...)), &p)
	p["ProductKind"] = kind
	p["MarketProperties"] = []map[string]any{{"RelatedProducts": []map[string]string{
		{"RelatedProductId": parent, "RelationshipType": "addOnParent"},
		{"RelatedProductId": parent, "RelationshipType": "SellableBy"},
		{"RelatedProductId": "SOMEBUNDLE01", "RelationshipType": "Bundle"},
	}}}
	raw, _ := json.Marshal(p)
	return string(raw)
}

// bundleOf is the catalog entry of a Game-kind product with no packages of
// its own, made of parts.
func bundleOf(id, title string, parts ...string) string {
	var skus []map[string]string
	for _, part := range parts {
		skus = append(skus, map[string]string{"BigId": part})
	}
	raw, _ := json.Marshal(map[string]any{
		"ProductId":           id,
		"ProductKind":         "Game",
		"LocalizedProperties": []map[string]any{{"ProductTitle": title}},
		"Properties":          map[string]any{"IsDemo": false},
		"DisplaySkuAvailabilities": []map[string]any{{"Sku": map[string]any{"Properties": map[string]any{
			"Packages": []any{}, "BundledSkus": skus,
		}}}},
	})
	return string(raw)
}

// collectionsItem is one Collections item.
func collectionsItem(id, kind string, extra string) string {
	return `{"productId":"` + id + `","productKind":"` + kind + `","status":"Active","skuType":"Full"` + extra + `}`
}

func byExternalID(extras []storefrontadapter.OwnedExtra) map[string]storefrontadapter.OwnedExtra {
	out := make(map[string]storefrontadapter.OwnedExtra, len(extras))
	for _, e := range extras {
		out[e.ExternalID] = e
	}
	return out
}

func TestGetLibraryListsOwnedExtras(t *testing.T) {
	gen9 := []string{"ConsoleGen9"}
	f := &fakeMicrosoft{t: t}
	f.pages = []string{`{"items":[` + strings.Join([]string{
		collectionsItem("RACER0000001", "Game", ""),
		// A bought add-on, a Games with Gold one, and one for a game the
		// account does not have here.
		collectionsItem("EXPANSION001", "Durable", ""),
		collectionsItem("GOLDADDON001", "Durable", `,"licensingRequired":true`),
		collectionsItem("SEASONPASS01", "Consumable", ""),
		// In-game currency, inactive and trial add-ons, an add-on the
		// catalog names no game for, and one whose game it does not know.
		collectionsItem("COINS0000001", "UnmanagedConsumable", ""),
		`{"productId":"REVOKEDADD01","productKind":"Durable","status":"Revoked"}`,
		collectionsItem("TRIALADDON01", "Durable", `,"isTrial":true`),
		collectionsItem("NOPARENT0001", "Durable", ""),
		collectionsItem("ORPHAN000001", "Durable", ""),
		// An add-on Collections labels a game.
		collectionsItem("GAMEADDON001", "Game", ""),
		// A DLC bundle sold as a game, and a game edition with an add-on.
		collectionsItem("DLCBUNDLE001", "Game", ""),
		collectionsItem("EDITION00001", "Game", ""),
	}, ",") + `]}`}
	f.catalog = map[string]string{
		"RACER0000001": catalogProduct("RACER0000001", "Racer", gen9, "Windows.Xbox", "Windows.Desktop"),
		"EXPANSION001": addOn("EXPANSION001", "Durable", "Racer: Rally Expansion", "RACERPARENT1", gen9, "Windows.Xbox"),
		"GOLDADDON001": addOn("GOLDADDON001", "Durable", "Racer: Gold Car", "RACERPARENT1", gen9, "Windows.Xbox"),
		"SEASONPASS01": addOn("SEASONPASS01", "Consumable", "Space Game Season Pass", "SPACEGAME001", nil),
		"COINS0000001": addOn("COINS0000001", "UnmanagedConsumable", "1000 Coins", "RACERPARENT1", gen9, "Windows.Xbox"),
		"NOPARENT0001": func() string {
			p := catalogProduct("NOPARENT0001", "Loose Durable", gen9, "Windows.Xbox")
			return strings.Replace(p, `"ProductKind":"Game"`, `"ProductKind":"Durable"`, 1)
		}(),
		"ORPHAN000001": addOn("ORPHAN000001", "Durable", "Orphan Pack", "GONEPARENT01", gen9, "Windows.Xbox"),
		"GAMEADDON001": addOn("GAMEADDON001", "Game", "Racer: Track Pack", "RACERPARENT1", gen9, "Windows.Desktop"),
		"DLCBUNDLE001": bundleOf("DLCBUNDLE001", "Racer Premium Add-Ons Bundle", "EXPANSION001", "BUNDLEPART02"),
		"BUNDLEPART02": addOn("BUNDLEPART02", "Durable", "Racer: Car Pass", "RACERPARENT1", gen9, "Windows.Xbox"),
		"EDITION00001": bundleOf("EDITION00001", "Space Game Deluxe Edition", "SPACEGAME001", "SPACEDLC0001"),
		"SPACEGAME001": catalogProduct("SPACEGAME001", "Space Game", nil, "Windows.Desktop"),
		"SPACEDLC0001": addOn("SPACEDLC0001", "Durable", "Space Game: Shattered Moon", "SPACEGAME001", nil, "Windows.Desktop"),
		// The catalog's parent of the Racer add-ons is another product than
		// the edition the account owns.
		"RACERPARENT1": catalogProduct("RACERPARENT1", "Racer", gen9, "Windows.Xbox", "Windows.Desktop"),
	}

	games, extras, err := collectAll(t, f.client())
	if err != nil {
		t.Fatal(err)
	}

	var gameIDs []string
	for _, g := range games {
		gameIDs = append(gameIDs, g.ExternalID)
	}
	// The DLC bundle and the add-on labelled a game are no games; the
	// edition is, with the platforms of the game in it.
	if want := []string{"RACER0000001", "EDITION00001"}; !slices.Equal(gameIDs, want) {
		t.Errorf("games = %v, want %v", gameIDs, want)
	}
	if i := slices.Index(gameIDs, "EDITION00001"); i >= 0 && !slices.Equal(games[i].Platforms, []string{"pc-windows"}) {
		t.Errorf("edition platforms = %v, want [pc-windows]", games[i].Platforms)
	}

	racer := []string{"xbox-series"}
	want := map[string]storefrontadapter.OwnedExtra{
		// Listed on its own and in the bundle: once.
		"EXPANSION001": {ExternalID: "EXPANSION001", Title: "Racer: Rally Expansion", Platforms: racer, OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "RACERPARENT1", ParentTitle: "Racer"},
		"GOLDADDON001": {ExternalID: "GOLDADDON001", Title: "Racer: Gold Car", Platforms: racer, OwnershipStatus: enum.OwnershipSubscription, ParentExternalID: "RACERPARENT1", ParentTitle: "Racer"},
		// No platforms of its own: its game's.
		"SEASONPASS01": {ExternalID: "SEASONPASS01", Title: "Space Game Season Pass", Platforms: []string{"pc-windows"}, OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "SPACEGAME001", ParentTitle: "Space Game"},
		"GAMEADDON001": {ExternalID: "GAMEADDON001", Title: "Racer: Track Pack", Platforms: []string{"pc-windows", "xbox-series"}, OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "RACERPARENT1", ParentTitle: "Racer"},
		"BUNDLEPART02": {ExternalID: "BUNDLEPART02", Title: "Racer: Car Pass", Platforms: racer, OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "RACERPARENT1", ParentTitle: "Racer"},
		"SPACEDLC0001": {ExternalID: "SPACEDLC0001", Title: "Space Game: Shattered Moon", Platforms: []string{"pc-windows"}, OwnershipStatus: enum.OwnershipOwned, ParentExternalID: "SPACEGAME001", ParentTitle: "Space Game"},
	}
	if len(extras) != len(want) {
		t.Errorf("got %d extras, want %d: %+v", len(extras), len(want), extras)
	}
	got := byExternalID(extras)
	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("extra %s missing", id)
			continue
		}
		// Its Store ID is its product ID.
		if g.IGDBStoreID != id {
			t.Errorf("extra %s has Store ID %q, want %q", id, g.IGDBStoreID, id)
		}
		if g.Title != w.Title || g.OwnershipStatus != w.OwnershipStatus || g.ParentExternalID != w.ParentExternalID ||
			g.ParentTitle != w.ParentTitle || !slices.Equal(g.Platforms, w.Platforms) {
			t.Errorf("extra %s = %+v, want %+v", id, g, w)
		}
	}
	// Currency is never even looked up.
	for _, req := range f.catalogRequests {
		if strings.Contains(req, "COINS0000001") {
			t.Errorf("catalog asked for the in-game currency: %s", req)
		}
	}
}

// A Games with Gold DLC bundle passes its subscription on to its add-ons.
func TestGetLibraryBundleOwnershipReachesItsAddOns(t *testing.T) {
	f := &fakeMicrosoft{t: t}
	f.pages = []string{`{"items":[` + collectionsItem("DLCBUNDLE001", "Game", `,"licensingRequired":true`) + `]}`}
	f.catalog = map[string]string{
		"DLCBUNDLE001": bundleOf("DLCBUNDLE001", "Racer Add-Ons Bundle", "BUNDLEPART01"),
		"BUNDLEPART01": addOn("BUNDLEPART01", "Durable", "Racer: Car Pass", "RACERPARENT1", nil, "Windows.Xbox"),
		"RACERPARENT1": catalogProduct("RACERPARENT1", "Racer", nil, "Windows.Xbox"),
	}
	games, extras, err := collectAll(t, f.client())
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 0 {
		t.Errorf("games = %+v, want none", games)
	}
	if len(extras) != 1 || extras[0].OwnershipStatus != enum.OwnershipSubscription {
		t.Errorf("extras = %+v, want BUNDLEPART01 as a subscription copy", extras)
	}
}

// A list that cannot be read to its end gives no extras: a short list would
// remove the imported DLC that is missing from it.
func TestGetLibraryListsNoExtrasFromAnUnreadableList(t *testing.T) {
	f := &fakeMicrosoft{t: t}
	f.pages = []string{`{"items":[` + collectionsItem("EXPANSION001", "Durable", "") + `],"continuationToken":"next-1"}`}
	f.pageStatus = map[int]int{1: 500}
	f.catalog = map[string]string{
		"EXPANSION001": addOn("EXPANSION001", "Durable", "Racer: Rally Expansion", "RACERPARENT1", nil, "Windows.Xbox"),
		"RACERPARENT1": catalogProduct("RACERPARENT1", "Racer", nil, "Windows.Xbox"),
	}
	_, extras, err := collectAll(t, f.client())
	if err == nil || extras != nil {
		t.Errorf("extras = %+v, err = %v; want none and an error", extras, err)
	}
}

// The adapter lists the Owned extras of its last library fetch, and refuses
// to before one completed: no list is never an empty list.
func TestAdapterListsTheExtrasOfTheLastFetch(t *testing.T) {
	extra := storefrontadapter.OwnedExtra{ExternalID: "EXPANSION001", ParentExternalID: "RACERPARENT1", ParentTitle: "Racer"}
	lib := &fakeLibrary{tokens: microsoftstore.Tokens{AccessToken: "access-1", RefreshToken: "refresh-1"}}
	a := microsoftstore.NewAdapter(lib, "refresh-1", func(string) error { return nil })
	lister, ok := a.(storefrontadapter.ExtraLister)
	if !ok {
		t.Fatal("the Microsoft Store adapter is no ExtraLister")
	}
	ctx := context.Background()

	if _, err := lister.GetOwnedExtras(ctx); err == nil {
		t.Error("listed extras before any library fetch")
	}

	lib.extras = []storefrontadapter.OwnedExtra{extra}
	if err := a.GetLibrary(ctx, 0, nil); err != nil {
		t.Fatal(err)
	}
	got, err := lister.GetOwnedExtras(ctx)
	if err != nil || len(got) != 1 || got[0].ExternalID != "EXPANSION001" {
		t.Errorf("extras = %+v, err = %v; want EXPANSION001", got, err)
	}

	lib.libraryErr = errors.New("catalog: status 500")
	if err := a.GetLibrary(ctx, 0, nil); err == nil {
		t.Fatal("want the fetch error")
	}
	if got, err := lister.GetOwnedExtras(ctx); err == nil {
		t.Errorf("listed %+v after a failed fetch", got)
	}
}
