package librarysmells

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// storeSays is a storefront entry of userID matched to matchedID whose stored
// Store ID lookup named one game, storeID titled storeTitle.
func storeSays(t *testing.T, userID, storefront string, matchedID, storeID int32, storeTitle string) string {
	t.Helper()
	return egtest.Insert(t, testDB, egtest.Game{
		UserID: userID, Storefront: storefront, Title: "Store title",
		ResolvedIGDBID: matchedID, IGDBStoreID: storefront + "-store-id",
		StoreIDResult: "one", StoreIDIGDBID: storeID, StoreIDIGDBTitle: storeTitle, StoreIDIGDBYear: 2008,
	})
}

func flaggedEntries(t *testing.T, userID string) map[string]FlaggedItem {
	t.Helper()
	items, err := detectStoreDisagreesWithMatch(context.Background(), testDB, userID)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	out := make(map[string]FlaggedItem, len(items))
	for _, it := range items {
		if it.ExternalGameID == nil {
			t.Fatalf("flagged item %+v has no external game id", it)
		}
		out[*it.ExternalGameID] = it
	}
	return out
}

func TestDetectStoreDisagreesWithMatch(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	grid := seedUserGame(t, userID, 1) // matched game, "Game 1"
	if _, err := testDB.NewRaw(`UPDATE games SET release_date = '2019-10-11' WHERE id = 1`).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	seedGame(t, 2, "GRID (2008)")

	steam := storeSays(t, userID, "steam", 1, 2, "GRID (2008)")
	gog := storeSays(t, userID, "gog", 1, 2, "GRID (2008)")
	agrees := storeSays(t, userID, "epic-games-store", 1, 1, "Game 1")
	none := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ResolvedIGDBID: 1, StoreIDResult: "none"})
	several := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ResolvedIGDBID: 1, StoreIDResult: "several"})
	noLookup := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ResolvedIGDBID: 1})
	skipped := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ResolvedIGDBID: 1, Skipped: true,
		StoreIDResult: "one", StoreIDIGDBID: 2, StoreIDIGDBTitle: "GRID (2008)"})
	unmatched := egtest.Insert(t, testDB, egtest.Game{UserID: userID,
		StoreIDResult: "one", StoreIDIGDBID: 2, StoreIDIGDBTitle: "GRID (2008)"})
	failed := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ResolvedIGDBID: 1, Failed: true,
		StoreIDResult: "one", StoreIDIGDBID: 2, StoreIDIGDBTitle: "GRID (2008)"})
	other := seedUser(t)
	storeSays(t, other, "steam", 1, 2, "GRID (2008)")

	got := flaggedEntries(t, userID)
	if len(got) != 2 {
		t.Errorf("flagged %d entries, want 2 (steam and gog): %+v", len(got), got)
	}
	for _, id := range []string{steam, gog} {
		it, ok := got[id]
		if !ok {
			t.Errorf("entry %s should be flagged", id)
			continue
		}
		if it.UserGameID != grid || it.GameID != 1 || it.Title != "Game 1" {
			t.Errorf("entry %s: user game %s game %d %q, want the matched user game %s", id, it.UserGameID, it.GameID, it.Title, grid)
		}
		if it.StoreIGDBID == nil || *it.StoreIGDBID != 2 || it.StoreIGDBTitle == nil || *it.StoreIGDBTitle != "GRID (2008)" {
			t.Errorf("entry %s: store's game %v %v, want 2 GRID (2008)", id, it.StoreIGDBID, it.StoreIGDBTitle)
		}
		if it.Storefront == nil || it.StorefrontName == nil || *it.StorefrontName == "" {
			t.Errorf("entry %s: storefront %v %v, want slug and display name", id, it.Storefront, it.StorefrontName)
		}
		if it.MatchedYear == nil || *it.MatchedYear != 2019 || it.StoreIGDBYear == nil || *it.StoreIGDBYear != 2008 {
			t.Errorf("entry %s: years %v and %v, want the matched game's 2019 and the store's game's 2008", id, it.MatchedYear, it.StoreIGDBYear)
		}
		if it.ExternalTitle == nil || *it.ExternalTitle != "Store title" {
			t.Errorf("entry %s: external title %v, want the store's title", id, it.ExternalTitle)
		}
	}
	for name, id := range map[string]string{"agrees": agrees, "none": none, "several": several, "no lookup": noLookup,
		"skipped": skipped, "unmatched": unmatched, "failed": failed} {
		if _, ok := got[id]; ok {
			t.Errorf("%s entry must not be flagged", name)
		}
	}
}

func TestStoreDisagreesIgnoreLapsesWhenStoreNamesAnotherGame(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	seedUserGame(t, userID, 1)
	seedGame(t, 2, "GRID (2008)")
	seedGame(t, 3, "GRID Autosport")
	steam := storeSays(t, userID, "steam", 1, 2, "GRID (2008)")
	gog := storeSays(t, userID, "gog", 1, 2, "GRID (2008)")
	check := storeDisagreesWithMatchCheck

	n, err := Ignore(ctx, testDB, userID, check, Targets{ExternalGameIDs: []string{steam}})
	if err != nil || n != 1 {
		t.Fatalf("ignore steam: %d, %v; want 1", n, err)
	}
	got := flaggedEntries(t, userID)
	if _, ok := got[steam]; ok {
		t.Error("ignored steam entry is still flagged")
	}
	if _, ok := got[gog]; !ok {
		t.Error("gog entry was not ignored and must stay flagged")
	}
	ignored, err := ListIgnored(ctx, testDB, userID, check)
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored) != 1 || ignored[0].ExternalGameID == nil || *ignored[0].ExternalGameID != steam ||
		ignored[0].StoreIGDBTitle == nil || *ignored[0].StoreIGDBTitle != "GRID (2008)" || ignored[0].Title != "Game 1" {
		t.Fatalf("ignored list = %+v, want the steam entry with both games", ignored)
	}

	// A later sync stores another game for the Store ID: the Ignore lapses.
	if err := externalgame.RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{"steam-store-id"},
		map[string][]externalgame.StoreIDGame{"steam-store-id": {{IGDBID: 3, Title: "GRID Autosport"}}}, false); err != nil {
		t.Fatal(err)
	}
	if it, ok := flaggedEntries(t, userID)[steam]; !ok || *it.StoreIGDBID != 3 {
		t.Fatal("steam entry should be flagged again once its store names another game")
	}
	if ignored, _ := ListIgnored(ctx, testDB, userID, check); len(ignored) != 0 {
		t.Errorf("a lapsed Ignore must not be listed: %+v", ignored)
	}

	// Ignoring it again covers the new game.
	if n, err := Ignore(ctx, testDB, userID, check, Targets{ExternalGameIDs: []string{steam}}); err != nil || n != 1 {
		t.Fatalf("re-ignore steam: %d, %v; want 1", n, err)
	}
	if _, ok := flaggedEntries(t, userID)[steam]; ok {
		t.Error("re-ignored steam entry is still flagged")
	}
	if n, err := Restore(ctx, testDB, userID, check, Targets{ExternalGameIDs: []string{steam}}); err != nil || n != 1 {
		t.Fatalf("restore steam: %d, %v; want 1", n, err)
	}
	if _, ok := flaggedEntries(t, userID)[steam]; !ok {
		t.Error("restored steam entry should be flagged")
	}
}

func TestStoreDisagreesIgnoreByUserGameCoversItsEntries(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	grid := seedUserGame(t, userID, 1)
	seedGame(t, 2, "GRID (2008)")
	storeSays(t, userID, "steam", 1, 2, "GRID (2008)")
	storeSays(t, userID, "gog", 1, 2, "GRID (2008)")
	check := storeDisagreesWithMatchCheck

	if n, err := Ignore(ctx, testDB, userID, check, Targets{UserGameIDs: []string{grid}}); err != nil || n != 2 {
		t.Fatalf("ignore by user game: %d, %v; want 2", n, err)
	}
	if got := flaggedEntries(t, userID); len(got) != 0 {
		t.Errorf("entries still flagged after ignoring their game: %+v", got)
	}
	if n, err := Restore(ctx, testDB, userID, check, Targets{UserGameIDs: []string{grid}}); err != nil || n != 2 {
		t.Fatalf("restore by user game: %d, %v; want 2", n, err)
	}
	if got := flaggedEntries(t, userID); len(got) != 2 {
		t.Errorf("flagged %d entries after restore, want 2", len(got))
	}
}

func TestIgnoreOfAGameCheckRefusesStorefrontEntries(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	_, err := Ignore(context.Background(), testDB, userID, orphanGameCheck, Targets{ExternalGameIDs: []string{"x"}})
	if !errors.Is(err, ErrNotPerStorefrontEntry) {
		t.Fatalf("err = %v, want ErrNotPerStorefrontEntry", err)
	}
}

// versionEntry is a storefront entry named storeTitle, with the title name and
// product name a PlayStation Store sync stores (empty for none), matched to
// game 1, matchedTitle, whose stored original is game original (0 for none).
// Its Store ID names game 2, storeGame, which gets no games row.
func versionEntry(t *testing.T, userID, storeTitle, titleName, productName, matchedTitle string, original int32, storeGame string) string {
	t.Helper()
	if _, err := testDB.NewRaw(`UPDATE games SET title = ?, igdb_original_game_id = NULLIF(?, 0) WHERE id = 1`,
		matchedTitle, original).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	var meta map[string]string
	if titleName != "" || productName != "" {
		meta = map[string]string{
			storefrontadapter.MetaTitleName:   titleName,
			storefrontadapter.MetaProductName: productName,
		}
	}
	return egtest.Insert(t, testDB, egtest.Game{
		UserID: userID, Storefront: "playstation-store", Title: storeTitle, SourceMetadata: meta,
		ResolvedIGDBID: 1, IGDBStoreID: "concept",
		StoreIDResult: "one", StoreIDIGDBID: 2, StoreIDIGDBTitle: storeGame,
	})
}

// A Store ID often names a game's original although the product is a Version of
// it. The entry is right when the store's own names say so (#2149).
func TestDetectStoreDisagreesLeavesOutTheVersionTheStoreNames(t *testing.T) {
	tests := []struct {
		name                               string
		storeTitle, titleName, productName string
		matchedTitle                       string
		original                           int32
		storeGame                          string
		flagged                            bool
	}{
		{name: "library title names the version", storeTitle: "Borderlands GOTY",
			matchedTitle: "Borderlands: Game of the Year Edition", original: 2, storeGame: "Borderlands"},
		{name: "title name names the version", storeTitle: "Claire", titleName: "Claire: Extended Cut", productName: "Claire",
			matchedTitle: "Claire: Extended Cut", original: 2, storeGame: "Claire"},
		{name: "matched title adds no word", storeTitle: "Jamestown",
			matchedTitle: "Jamestown+", original: 2, storeGame: "Jamestown: Legend of the Lost Colony", flagged: true},
		{name: "matched title adds only edition", storeTitle: "Bastion Edition",
			matchedTitle: "Bastion Edition", original: 2, storeGame: "Bastion", flagged: true},
		{name: "no store name has the added words", storeTitle: "Control", titleName: "Control", productName: "Control",
			matchedTitle: "Control: Ultimate Edition", original: 2, storeGame: "Control", flagged: true},
		{name: "added words are spread over two names", storeTitle: "Claire Extended", titleName: "Claire Cut",
			matchedTitle: "Claire: Extended Cut", original: 2, storeGame: "Claire", flagged: true},
		{name: "matched to the original of the named version", storeTitle: "Control Ultimate Edition",
			matchedTitle: "Control", storeGame: "Control: Ultimate Edition", flagged: true},
		{name: "matched to another game", storeTitle: "Moss", titleName: "Where Moss Grows",
			matchedTitle: "Where Moss Grows", storeGame: "Moss", flagged: true},
		{name: "matched to a version of another original", storeTitle: "Nioh 2: The Complete Edition",
			matchedTitle: "Nioh 2: The Complete Edition", original: 3, storeGame: "Nioh", flagged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			seedUserGame(t, userID, 1)
			id := versionEntry(t, userID, tt.storeTitle, tt.titleName, tt.productName, tt.matchedTitle, tt.original, tt.storeGame)
			if _, flagged := flaggedEntries(t, userID)[id]; flagged != tt.flagged {
				t.Errorf("flagged = %v, want %v", flagged, tt.flagged)
			}
		})
	}
}

func TestIgnoreByUserGameSkipsTheVersionTheStoreNames(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	game := seedUserGame(t, userID, 1)
	named := versionEntry(t, userID, "Borderlands GOTY", "", "", "Borderlands: Game of the Year Edition", 2, "Borderlands")
	flagged := storeSays(t, userID, "steam", 1, 2, "Borderlands")

	n, err := Ignore(context.Background(), testDB, userID, storeDisagreesWithMatchCheck,
		Targets{UserGameIDs: []string{game}, ExternalGameIDs: []string{named}})
	if err != nil || n != 1 {
		t.Fatalf("ignore: %d, %v; want 1, the flagged entry alone", n, err)
	}
	ignored, err := ListIgnored(context.Background(), testDB, userID, storeDisagreesWithMatchCheck)
	if err != nil {
		t.Fatal(err)
	}
	if len(ignored) != 1 || *ignored[0].ExternalGameID != flagged {
		t.Errorf("ignored = %+v, want the steam entry alone", ignored)
	}
}
