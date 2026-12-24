package librarysmells

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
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
