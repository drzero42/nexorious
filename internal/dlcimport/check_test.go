package dlcimport

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	psn = "playstation-store"
	gog = "gog"
)

// fakeIGDB answers a parent's DLC and a parent search from fixed lists, and
// records what was asked.
type fakeIGDB struct {
	dlc map[int][]igdb.GameMetadata
	// original is the original of each game that is a version; a game not in
	// it is its own original.
	original map[int]int
	search   map[string][]igdb.GameMetadata
	searched []string
	listed   []int
	// storeIDs are the games IGDB's store records name per Store ID, and
	// storeIDErr fails the lookup; lookedUp records the IDs asked for.
	storeIDs   map[string][]igdb.StoreGame
	storeIDErr error
	lookedUp   []string
}

func (f *fakeIGDB) Configured() bool { return true }

func (f *fakeIGDB) SearchGames(_ context.Context, query string, _ int, _ []int, _ enum.IGDBSearchShow, _ igdb.SearchNames) ([]igdb.GameMetadata, error) {
	f.searched = append(f.searched, query)
	return f.search[query], nil
}

func (f *fakeIGDB) ListDLC(_ context.Context, parentID int, types []int16) ([]igdb.GameMetadata, error) {
	if len(types) != len(enum.DLCGameTypes) {
		return nil, nil // only DLC types are ever asked for
	}
	f.listed = append(f.listed, parentID)
	return f.dlc[parentID], nil
}

func (f *fakeIGDB) OriginalOf(_ context.Context, id int) (int, error) {
	if o, ok := f.original[id]; ok {
		return o, nil
	}
	return id, nil
}

func (f *fakeIGDB) LookupStoreIDs(_ context.Context, source int, uids []string) (map[string][]igdb.StoreGame, error) {
	if source != igdb.SourceGOG {
		return nil, errors.New("looked up in another storefront's store records")
	}
	f.lookedUp = append(f.lookedUp, uids...)
	return f.storeIDs, f.storeIDErr
}

func dlc(id int, title, parent string) igdb.GameMetadata {
	return igdb.GameMetadata{IgdbID: id, Title: title, ParentGameTitle: &parent}
}

func check(t *testing.T, w *CheckWorker, userID, parentExternalID string) {
	t.Helper()
	checkAt(t, w, psn, userID, parentExternalID)
}

func checkAt(t *testing.T, w *CheckWorker, storefront, userID, parentExternalID string) {
	t.Helper()
	err := w.Work(context.Background(), &river.Job[CheckArgs]{Args: CheckArgs{
		UserID: userID, Storefront: storefront, ParentExternalID: parentExternalID,
	}})
	if err != nil {
		t.Fatalf("check %s: %v", parentExternalID, err)
	}
}

func store(t *testing.T, userID string, extras ...storefrontadapter.OwnedExtra) {
	t.Helper()
	storeAt(t, psn, userID, extras...)
}

func storeAt(t *testing.T, storefront, userID string, extras ...storefrontadapter.OwnedExtra) {
	t.Helper()
	if err := Store(context.Background(), testDB, userID, storefront, extras); err != nil {
		t.Fatalf("Store: %v", err)
	}
}

// imported is what the library holds for the Owned extra externalID: the
// IGDB game its External game is matched to, and the platform, storefront and
// ownership of the copy written for it. Zero values when it was not imported.
type imported struct {
	IGDBID     int32  `bun:"igdb_id"`
	Platform   string `bun:"platform"`
	Storefront string `bun:"storefront"`
	Ownership  string `bun:"ownership"`
}

func importedAs(t *testing.T, userID, externalID string) imported {
	t.Helper()
	var got []imported
	if err := testDB.NewRaw(`
		SELECT eg.resolved_igdb_id AS igdb_id, ugp.platform, ugp.storefront, ugp.ownership_status AS ownership
		FROM external_games eg
		JOIN user_game_platforms ugp ON ugp.external_game_id = eg.id
		JOIN user_games ug ON ug.id = ugp.user_game_id AND ug.game_id = eg.resolved_igdb_id
		WHERE eg.user_id = ? AND eg.external_id = ?`,
		userID, externalID).Scan(context.Background(), &got); err != nil {
		t.Fatalf("read import of %s: %v", externalID, err)
	}
	if len(got) > 1 {
		t.Fatalf("%s imported %d times: %+v", externalID, len(got), got)
	}
	if len(got) == 0 {
		return imported{}
	}
	return got[0]
}

func externalGameCount(t *testing.T, userID string) int {
	t.Helper()
	n, err := testDB.NewSelect().Table("external_games").Where("user_id = ?", userID).Count(context.Background())
	if err != nil {
		t.Fatalf("count external games: %v", err)
	}
	return int(n)
}

func TestCheck_DigitalParentImportsItsDLCOnly(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 100, "Borderlands 3")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: psn, ExternalID: "PPSA01463_00",
		Title: "Borderlands® 3", ResolvedIGDBID: 100, Platforms: []string{"playstation-5"}})
	store(t, "u1",
		storefrontadapter.OwnedExtra{ExternalID: "EP1001-PPSA01463_00-BOUNTY", Title: "Bounty of Blood",
			Platforms: []string{"playstation-5"}, OwnershipStatus: enum.OwnershipOwned,
			ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3"},
		storefrontadapter.OwnedExtra{ExternalID: "EP1001-PPSA01463_00-BUTTSTALLION", Title: "Butt Stallion Pack",
			Platforms: []string{"playstation-5"}, OwnershipStatus: enum.OwnershipOwned,
			ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3"},
	)
	ig := &fakeIGDB{dlc: map[int][]igdb.GameMetadata{100: {
		dlc(13, "Borderlands 3: Bounty of Blood", "Borderlands 3"),
		dlc(11, "Borderlands 3: Moxxi's Heist of the Handsome Jackpot", "Borderlands 3"),
	}}}

	check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "PPSA01463_00")

	want := imported{IGDBID: 13, Platform: "playstation-5", Storefront: psn, Ownership: "owned"}
	if got := importedAs(t, "u1", "EP1001-PPSA01463_00-BOUNTY"); got != want {
		t.Errorf("Bounty of Blood imported as %+v, want %+v", got, want)
	}
	// The cosmetic matches no DLC: nothing is written for it.
	if n := externalGameCount(t, "u1"); n != 2 {
		t.Errorf("external games = %d, want 2 (the parent and its one DLC)", n)
	}
	if len(ig.searched) != 0 {
		t.Errorf("searched IGDB for %v; a matched parent needs no search", ig.searched)
	}
	if !reflect.DeepEqual(ig.listed, []int{100}) {
		t.Errorf("asked IGDB for the DLC of %v, want only the parent's own (100)", ig.listed)
	}
}

// IGDB lists a game's DLC under the original, so a parent matched to a version
// is checked against its original's DLC too (#2118). The parent's games row
// holds no original here, as on a first sync. The parent is the issue's: IGDB
// has The Witcher 3: Wild Hunt Remastered as an update, which is a Version.
func TestCheck_VersionParentImportsItsOriginalsDLC(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 415005, "The Witcher 3: Wild Hunt Remastered")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: psn, ExternalID: "W3",
		Title: "The Witcher 3: Wild Hunt Remastered", ResolvedIGDBID: 415005, Platforms: []string{"playstation-5"}})
	extra := func(id, title string) storefrontadapter.OwnedExtra {
		return storefrontadapter.OwnedExtra{ExternalID: id, Title: title,
			Platforms: []string{"playstation-5"}, OwnershipStatus: enum.OwnershipOwned,
			ParentExternalID: "W3", ParentTitle: "The Witcher 3: Wild Hunt Remastered"}
	}
	store(t, "u1", extra("W3-HOS", "Hearts of Stone"), extra("W3-RT", "Ray Tracing Pack"))
	ig := &fakeIGDB{
		original: map[int]int{415005: 1942},
		dlc: map[int][]igdb.GameMetadata{
			1942:   {dlc(12503, "The Witcher 3: Wild Hunt - Hearts of Stone", "The Witcher 3: Wild Hunt")},
			415005: {dlc(77, "The Witcher 3: Wild Hunt Remastered - Ray Tracing Pack", "The Witcher 3: Wild Hunt Remastered")},
		},
	}

	check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "W3")

	if got := importedAs(t, "u1", "W3-HOS").IGDBID; got != 12503 {
		t.Errorf("Hearts of Stone imported as IGDB game %d, want 12503 from the original's DLC", got)
	}
	if got := importedAs(t, "u1", "W3-RT").IGDBID; got != 77 {
		t.Errorf("Ray Tracing Pack imported as IGDB game %d, want 77 from the version's own DLC", got)
	}
}

func TestCheck_DiscParentFoundAsAVersionImportsItsOriginalsDLC(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	store(t, "u1", storefrontadapter.OwnedExtra{
		ExternalID: "W3-BAW", Title: "Blood and Wine",
		Platforms: []string{"playstation-5"}, OwnershipStatus: enum.OwnershipOwned,
		ParentExternalID: "W3", ParentTitle: "The Witcher 3: Wild Hunt Remastered",
	})
	ig := &fakeIGDB{
		search: map[string][]igdb.GameMetadata{"The Witcher 3: Wild Hunt Remastered": {
			{IgdbID: 415005, Title: "The Witcher 3: Wild Hunt Remastered"},
		}},
		original: map[int]int{415005: 1942},
		dlc: map[int][]igdb.GameMetadata{
			1942: {dlc(13166, "The Witcher 3: Wild Hunt - Blood and Wine", "The Witcher 3: Wild Hunt")},
		},
	}

	check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "W3")

	if got := importedAs(t, "u1", "W3-BAW").IGDBID; got != 13166 {
		t.Errorf("Blood and Wine imported as IGDB game %d, want 13166", got)
	}
}

func TestCheck_DiscParentIsFoundByName(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	store(t, "u1", storefrontadapter.OwnedExtra{
		ExternalID: "EP1001-CUSA23767_00-COILED", Title: "Coiled Captors",
		Platforms: []string{"playstation-4"}, OwnershipStatus: enum.OwnershipSubscription,
		ParentExternalID: "CUSA23767_00", ParentTitle: "Tiny Tina's Wonderlands",
	})
	ig := &fakeIGDB{
		search: map[string][]igdb.GameMetadata{"Tiny Tina's Wonderlands": {
			{IgdbID: 200, Title: "Tiny Tina's Wonderlands"},
			{IgdbID: 201, Title: "Tiny Tina's Assault on Dragon Keep: A Wonderlands One-shot Adventure"},
		}},
		dlc: map[int][]igdb.GameMetadata{200: {dlc(41, "Tiny Tina's Wonderlands: Coiled Captors", "Tiny Tina's Wonderlands")}},
	}

	check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "CUSA23767_00")

	want := imported{IGDBID: 41, Platform: "playstation-4", Storefront: psn, Ownership: "subscription"}
	if got := importedAs(t, "u1", "EP1001-CUSA23767_00-COILED"); got != want {
		t.Errorf("Coiled Captors imported as %+v, want %+v", got, want)
	}
}

func TestCheck_ImportsNothingWithoutAParent(t *testing.T) {
	extra := storefrontadapter.OwnedExtra{
		ExternalID: "EP1001-PPSA01463_00-BOUNTY", Title: "Bounty of Blood",
		Platforms: []string{"playstation-5"}, ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3",
	}
	tests := []struct {
		name string
		// parent is the parent's External game; nil when the game is not in
		// the library.
		parent *egtest.Game
		search []igdb.GameMetadata
	}{
		{name: "its game waits for a match", parent: &egtest.Game{Title: "Borderlands® 3"}},
		{name: "its game is skipped", parent: &egtest.Game{Title: "Borderlands® 3", Skipped: true}},
		{name: "no confident IGDB game by its name", search: []igdb.GameMetadata{
			{IgdbID: 100, Title: "Borderlands 3"}, {IgdbID: 101, Title: "Borderlands 3"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			insertUser(t, "u1")
			if tt.parent != nil {
				g := *tt.parent
				g.UserID, g.Storefront, g.ExternalID, g.Platforms = "u1", psn, "PPSA01463_00", []string{"playstation-5"}
				egtest.Insert(t, testDB, g)
			}
			store(t, "u1", extra)
			ig := &fakeIGDB{
				search: map[string][]igdb.GameMetadata{"Borderlands 3": tt.search},
				dlc:    map[int][]igdb.GameMetadata{100: {dlc(13, "Borderlands 3: Bounty of Blood", "Borderlands 3")}},
			}

			check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "PPSA01463_00")

			if got := importedAs(t, "u1", extra.ExternalID); got != (imported{}) {
				t.Errorf("imported as %+v, want nothing", got)
			}
			if len(ig.listed) != 0 {
				t.Errorf("asked IGDB for the DLC of %v, want no request", ig.listed)
			}
		})
	}
}

// gogExtra is a GOG Owned extra of The Witcher 3 (product 1207664663), with
// its product ID as its Store ID.
func gogExtra(id, title string) storefrontadapter.OwnedExtra {
	return storefrontadapter.OwnedExtra{ExternalID: id, IGDBStoreID: id, Title: title,
		Platforms: []string{"pc-windows"}, ParentExternalID: "1207664663", ParentTitle: "The Witcher 3: Wild Hunt"}
}

// An extra whose Store ID names one DLC in IGDB's store records is imported
// as that DLC, whatever its title and whatever game IGDB lists the DLC under.
func TestCheck_ImportsAnExtraByItsStoreID(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 1942, "The Witcher 3: Wild Hunt")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664663",
		Title: "The Witcher 3: Wild Hunt", ResolvedIGDBID: 1942, Platforms: []string{"pc-windows"}})
	storeAt(t, gog, "u1",
		// Its title matches nothing, and the parent's DLC list lacks it.
		gogExtra("1207664673", "Expansion Pass, part 1"),
		// IGDB lists it under another game than the parent is matched to.
		gogExtra("1207664683", "Blood and Wine"),
	)
	ig := &fakeIGDB{storeIDs: map[string][]igdb.StoreGame{
		"1207664673": {{IGDBID: 12503, Title: "The Witcher 3: Wild Hunt - Hearts of Stone", GameType: 2}},
		"1207664683": {{IGDBID: 13166, Title: "The Witcher 3: Wild Hunt - Blood and Wine", GameType: 2, ParentID: 22439}},
	}}

	checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

	want := imported{IGDBID: 12503, Platform: "pc-windows", Storefront: gog, Ownership: "owned"}
	if got := importedAs(t, "u1", "1207664673"); got != want {
		t.Errorf("Hearts of Stone imported as %+v, want %+v", got, want)
	}
	if got := importedAs(t, "u1", "1207664683").IGDBID; got != 13166 {
		t.Errorf("Blood and Wine imported as IGDB game %d, want 13166", got)
	}
	if len(ig.listed) != 0 {
		t.Errorf("asked IGDB for the DLC of %v, want no request: every extra was found by its Store ID", ig.listed)
	}
}

// Whatever the Store ID lookup doesn't settle is left to the title match,
// with the result it had before there was a lookup.
func TestCheck_StoreIDFallsBackToTheTitleMatch(t *testing.T) {
	storeGame := func(id int, gameType int16) igdb.StoreGame {
		return igdb.StoreGame{IGDBID: id, Title: "Something else", GameType: gameType}
	}
	tests := []struct {
		name     string
		storeIDs map[string][]igdb.StoreGame
		err      error
	}{
		{name: "the ID names no game"},
		{name: "the ID names several games", storeIDs: map[string][]igdb.StoreGame{"1207664673": {storeGame(7, 1), storeGame(8, 1)}}},
		{name: "the ID names a game that is no DLC", storeIDs: map[string][]igdb.StoreGame{"1207664673": {storeGame(7, 0)}}},
		{name: "the lookup fails", err: errors.New("IGDB API returned status 500")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncateAllTables(t)
			insertUser(t, "u1")
			insertGame(t, 1942, "The Witcher 3: Wild Hunt")
			egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664663",
				Title: "The Witcher 3: Wild Hunt", ResolvedIGDBID: 1942, Platforms: []string{"pc-windows"}})
			storeAt(t, gog, "u1",
				gogExtra("1207664673", "Hearts of Stone"),
				gogExtra("1207664693", "Alternative Look for Yennefer"),
			)
			ig := &fakeIGDB{storeIDs: tt.storeIDs, storeIDErr: tt.err, dlc: map[int][]igdb.GameMetadata{1942: {
				dlc(12503, "The Witcher 3: Wild Hunt - Hearts of Stone", "The Witcher 3: Wild Hunt"),
			}}}

			checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

			if got := importedAs(t, "u1", "1207664673").IGDBID; got != 12503 {
				t.Errorf("Hearts of Stone imported as IGDB game %d, want 12503 by its title", got)
			}
			if n := externalGameCount(t, "u1"); n != 2 {
				t.Errorf("external games = %d, want 2 (the parent and its one DLC)", n)
			}
		})
	}
}

// An extra without a Store ID is never looked up.
func TestCheck_ExtraWithoutAStoreIDIsNotLookedUp(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 1942, "The Witcher 3: Wild Hunt")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664663",
		Title: "The Witcher 3: Wild Hunt", ResolvedIGDBID: 1942, Platforms: []string{"pc-windows"}})
	extra := gogExtra("1207664673", "Hearts of Stone")
	extra.IGDBStoreID = ""
	storeAt(t, gog, "u1", extra)
	ig := &fakeIGDB{
		storeIDs: map[string][]igdb.StoreGame{"1207664673": {{IGDBID: 99, GameType: 2}}},
		dlc: map[int][]igdb.GameMetadata{1942: {
			dlc(12503, "The Witcher 3: Wild Hunt - Hearts of Stone", "The Witcher 3: Wild Hunt"),
		}},
	}

	checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

	if got := importedAs(t, "u1", "1207664673").IGDBID; got != 12503 {
		t.Errorf("Hearts of Stone imported as IGDB game %d, want 12503 by its title", got)
	}
	if len(ig.lookedUp) != 0 {
		t.Errorf("looked up %v, want no lookup", ig.lookedUp)
	}
}

// The extras of a game the user owns at the storefront wait for its match,
// and a skipped game's extras are not wanted, also when a Store ID names
// them.
func TestCheck_StoreIDImportsNothingOfAnUnmatchedOrSkippedParent(t *testing.T) {
	for name, parent := range map[string]egtest.Game{
		"its game waits for a match": {},
		"its game is skipped":        {Skipped: true},
	} {
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			insertUser(t, "u1")
			parent.UserID, parent.Storefront, parent.ExternalID = "u1", gog, "1207664663"
			parent.Title, parent.Platforms = "The Witcher 3: Wild Hunt", []string{"pc-windows"}
			egtest.Insert(t, testDB, parent)
			storeAt(t, gog, "u1", gogExtra("1207664673", "Hearts of Stone"))
			ig := &fakeIGDB{storeIDs: map[string][]igdb.StoreGame{"1207664673": {{IGDBID: 12503, GameType: 2}}}}

			checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

			if got := importedAs(t, "u1", "1207664673"); got != (imported{}) {
				t.Errorf("imported as %+v, want nothing", got)
			}
			if len(ig.lookedUp) != 0 {
				t.Errorf("looked up %v, want no lookup", ig.lookedUp)
			}
		})
	}
}

// An extra of a game the user doesn't own at the storefront needs no parent
// when its Store ID names it: the search for the parent runs only for the
// extras left to the title match.
func TestCheck_StoreIDNeedsNoParentSearch(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	storeAt(t, gog, "u1", gogExtra("1207664673", "Hearts of Stone"))
	ig := &fakeIGDB{storeIDs: map[string][]igdb.StoreGame{
		"1207664673": {{IGDBID: 12503, Title: "The Witcher 3: Wild Hunt - Hearts of Stone", GameType: 2}},
	}}

	checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

	if got := importedAs(t, "u1", "1207664673").IGDBID; got != 12503 {
		t.Errorf("Hearts of Stone imported as IGDB game %d, want 12503", got)
	}
	if len(ig.searched) != 0 {
		t.Errorf("searched IGDB for %v, want no search", ig.searched)
	}
}

// An extra found by its Store ID is imported also when the search for its
// parent, which the other extras need, finds no confident game.
func TestCheck_StoreIDImportsWhenTheParentSearchFindsNoGame(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	storeAt(t, gog, "u1", gogExtra("1207664673", "Hearts of Stone"), gogExtra("1207664683", "Blood and Wine"))
	ig := &fakeIGDB{
		storeIDs: map[string][]igdb.StoreGame{
			"1207664673": {{IGDBID: 12503, Title: "The Witcher 3: Wild Hunt - Hearts of Stone", GameType: 2}},
		},
		search: map[string][]igdb.GameMetadata{"The Witcher 3: Wild Hunt": {
			{IgdbID: 1942, Title: "The Witcher 3: Wild Hunt"}, {IgdbID: 1943, Title: "The Witcher 3: Wild Hunt"},
		}},
		dlc: map[int][]igdb.GameMetadata{1942: {
			dlc(13166, "The Witcher 3: Wild Hunt - Blood and Wine", "The Witcher 3: Wild Hunt"),
		}},
	}

	checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

	if got := importedAs(t, "u1", "1207664673").IGDBID; got != 12503 {
		t.Errorf("Hearts of Stone imported as IGDB game %d, want 12503", got)
	}
	if got := importedAs(t, "u1", "1207664683"); got != (imported{}) {
		t.Errorf("Blood and Wine imported as %+v, want nothing: its parent was not found", got)
	}
}

// A Store ID undoes no Decision: a skipped extra stays skipped, and one the
// user matched keeps its match.
func TestCheck_StoreIDKeepsTheUsersDecision(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 1942, "The Witcher 3: Wild Hunt")
	insertGame(t, 500, "Another DLC")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664663",
		Title: "The Witcher 3: Wild Hunt", ResolvedIGDBID: 1942, Platforms: []string{"pc-windows"}})
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664673",
		Title: "Hearts of Stone", Skipped: true, Platforms: []string{"pc-windows"}})
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: gog, ExternalID: "1207664683",
		Title: "Blood and Wine", ResolvedIGDBID: 500, Platforms: []string{"pc-windows"}})
	storeAt(t, gog, "u1", gogExtra("1207664673", "Hearts of Stone"), gogExtra("1207664683", "Blood and Wine"))
	ig := &fakeIGDB{storeIDs: map[string][]igdb.StoreGame{
		"1207664673": {{IGDBID: 12503, Title: "Hearts of Stone", GameType: 2}},
		"1207664683": {{IGDBID: 13166, Title: "Blood and Wine", GameType: 2}},
	}}

	checkAt(t, &CheckWorker{DB: testDB, IGDB: ig}, gog, "u1", "1207664663")

	resolved := func(externalID string) (id *int32, skipped bool) {
		t.Helper()
		if err := testDB.NewRaw(`SELECT resolved_igdb_id, is_skipped FROM external_games WHERE external_id = ?`, externalID).
			Scan(context.Background(), &id, &skipped); err != nil {
			t.Fatalf("read %s: %v", externalID, err)
		}
		return id, skipped
	}
	if id, skipped := resolved("1207664673"); id != nil || !skipped {
		t.Errorf("the skipped extra: resolved %v, skipped %v; want it left skipped", id, skipped)
	}
	if id, _ := resolved("1207664683"); id == nil || *id != 500 {
		t.Errorf("the matched extra: resolved %v, want its match to 500 kept", id)
	}
}

// A DLC the user skipped stays skipped: the check never undoes a Decision.
func TestCheck_KeepsTheUsersSkip(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, 100, "Borderlands 3")
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: psn, ExternalID: "PPSA01463_00",
		Title: "Borderlands® 3", ResolvedIGDBID: 100, Platforms: []string{"playstation-5"}})
	egtest.Insert(t, testDB, egtest.Game{UserID: "u1", Storefront: psn, ExternalID: "EP1001-PPSA01463_00-BOUNTY",
		Title: "Bounty of Blood", Skipped: true, Platforms: []string{"playstation-5"}})
	store(t, "u1", storefrontadapter.OwnedExtra{
		ExternalID: "EP1001-PPSA01463_00-BOUNTY", Title: "Bounty of Blood",
		Platforms: []string{"playstation-5"}, ParentExternalID: "PPSA01463_00", ParentTitle: "Borderlands 3",
	})
	ig := &fakeIGDB{dlc: map[int][]igdb.GameMetadata{100: {dlc(13, "Borderlands 3: Bounty of Blood", "Borderlands 3")}}}

	check(t, &CheckWorker{DB: testDB, IGDB: ig}, "u1", "PPSA01463_00")

	if got := importedAs(t, "u1", "EP1001-PPSA01463_00-BOUNTY"); got != (imported{}) {
		t.Errorf("a skipped DLC was imported as %+v", got)
	}
	var skipped bool
	if err := testDB.NewRaw(`SELECT is_skipped FROM external_games WHERE external_id = ?`, "EP1001-PPSA01463_00-BOUNTY").
		Scan(context.Background(), &skipped); err != nil || !skipped {
		t.Errorf("is_skipped = %v (err %v), want true", skipped, err)
	}
}

// A Match of a game checks each of the user's games matched to it that has
// Owned extras: both releases of a game, and no game without extras.
func TestMatchedParents(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertUser(t, "u2")
	insertGame(t, 100, "Borderlands 3")
	for _, g := range []egtest.Game{
		{UserID: "u1", Storefront: psn, ExternalID: "PPSA01463_00", ResolvedIGDBID: 100},
		{UserID: "u1", Storefront: psn, ExternalID: "CUSA08025_00", ResolvedIGDBID: 100},
		{UserID: "u1", Storefront: psn, ExternalID: "CUSA99999_00", ResolvedIGDBID: 100}, // no extras
		{UserID: "u2", Storefront: psn, ExternalID: "PPSA01463_00", ResolvedIGDBID: 100}, // another user
	} {
		egtest.Insert(t, testDB, g)
	}
	extra := func(id, parent string) storefrontadapter.OwnedExtra {
		return storefrontadapter.OwnedExtra{ExternalID: id, Title: id, Platforms: []string{"playstation-5"},
			ParentExternalID: parent, ParentTitle: "Borderlands 3"}
	}
	store(t, "u1", extra("A", "PPSA01463_00"), extra("B", "PPSA01463_00"), extra("C", "CUSA08025_00"))
	store(t, "u2", extra("A", "PPSA01463_00"))

	got, err := matchedParents(context.Background(), testDB, "u1", 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []CheckArgs{
		{UserID: "u1", Storefront: psn, ParentExternalID: "CUSA08025_00"},
		{UserID: "u1", Storefront: psn, ParentExternalID: "PPSA01463_00"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("checks = %+v, want %+v", got, want)
	}
}
