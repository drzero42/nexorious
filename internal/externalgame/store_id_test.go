package externalgame

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

func loadGame(t *testing.T, id string) models.ExternalGame {
	t.Helper()
	var eg models.ExternalGame
	if err := testDB.NewSelect().Model(&eg).Where("id = ?", id).Scan(context.Background()); err != nil {
		t.Fatalf("load external game %s: %v", id, err)
	}
	return eg
}

func storeIDResult(eg models.ExternalGame) models.StoreIDResult {
	if eg.StoreIDResult == nil {
		return ""
	}
	return *eg.StoreIDResult
}

func TestRecordStoreIDLookup(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	one := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ExternalID: "220", IGDBStoreID: "220"})
	none := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ExternalID: "70", IGDBStoreID: "70"})
	several := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ExternalID: "400", IGDBStoreID: "400"})
	notLooked := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ExternalID: "10", IGDBStoreID: "10"})
	otherStore := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "gog", ExternalID: "220", IGDBStoreID: "220"})

	err := RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{"220", "70", "400"}, map[string][]StoreIDGame{
		"220": {{IGDBID: 233, Title: "Half-Life 2", ReleaseYear: 2004}},
		"400": {{IGDBID: 71, Title: "Portal"}, {IGDBID: 9000, Title: "Portal: Still Alive"}},
	}, false)
	if err != nil {
		t.Fatalf("RecordStoreIDLookup: %v", err)
	}

	g := loadGame(t, one)
	if storeIDResult(g) != models.StoreIDOne || g.StoreIDIGDBID == nil || *g.StoreIDIGDBID != 233 ||
		g.StoreIDIGDBTitle == nil || *g.StoreIDIGDBTitle != "Half-Life 2" {
		t.Errorf("one: result %q id %v title %v, want one 233 Half-Life 2", storeIDResult(g), g.StoreIDIGDBID, g.StoreIDIGDBTitle)
	}
	if g.StoreIDIGDBYear == nil || *g.StoreIDIGDBYear != 2004 {
		t.Errorf("one: year %v, want 2004", g.StoreIDIGDBYear)
	}
	if g := loadGame(t, none); storeIDResult(g) != models.StoreIDNone || g.StoreIDIGDBID != nil {
		t.Errorf("none: result %q id %v, want none", storeIDResult(g), g.StoreIDIGDBID)
	}
	if g := loadGame(t, several); storeIDResult(g) != models.StoreIDSeveral || g.StoreIDIGDBID != nil {
		t.Errorf("several: result %q id %v, want several", storeIDResult(g), g.StoreIDIGDBID)
	}
	if g := loadGame(t, notLooked); g.StoreIDResult != nil {
		t.Errorf("an ID not looked up got result %q", storeIDResult(g))
	}
	if g := loadGame(t, otherStore); g.StoreIDResult != nil {
		t.Errorf("another storefront's game got result %q", storeIDResult(g))
	}

	// A later lookup replaces the result: the one game becomes none.
	if err := RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{"220"}, nil, false); err != nil {
		t.Fatalf("RecordStoreIDLookup again: %v", err)
	}
	if g := loadGame(t, one); storeIDResult(g) != models.StoreIDNone || g.StoreIDIGDBID != nil || g.StoreIDIGDBTitle != nil || g.StoreIDIGDBYear != nil {
		t.Errorf("after a second lookup: result %q id %v, want none", storeIDResult(g), g.StoreIDIGDBID)
	}
}

// On a loose storefront (the PlayStation Store, #2122) the one game a Store ID
// names counts only for a game whose own title names it (namesGame; here no
// game has other names stored), an Episode counting as its parent game (the
// season). Each of the user's games sharing a Store ID
// is judged on its own title. The titles are real ones a probe of IGDB's
// "Playstation Store US" records found.
func TestRecordStoreIDLookup_Loose(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	psn := func(extID, title, concept string) string {
		return egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "playstation-store", ExternalID: extID, Title: title, IGDBStoreID: concept})
	}
	same := psn("CUSA1", "Mafia: Trilogy", "C1")
	sharedOther := psn("CUSA2", "Mafia III", "C1")
	subtitle := psn("CUSA3", "Galak-Z", "C2")
	numeral := psn("CUSA4", "Baldur's Gate 3", "C3")
	farOff := psn("CUSA5", "Jackal Assault", "C4")
	dlc := psn("CUSA6", "LittleBigPlanet™3 (EU)", "C5")
	episode := psn("CUSA7", "Life Is Strange™", "C6")
	twoEpisodes := psn("CUSA8", "Life is Strange", "C7")
	shortSeason := psn("CUSA9", "Batman", "C8")
	several := psn("CUSA10", "Portal", "C9")
	orphanEpisode := psn("CUSA11", "Tales Episode 1", "C10")
	capitals := psn("CUSA12", "KNACK™", "C11")

	lis := func(id int32) StoreIDGame {
		return StoreIDGame{IGDBID: id, Title: "Life Is Strange - Episode", GameType: enum.EpisodeGameType, ParentID: 7000, ParentTitle: "Life Is Strange", ParentReleaseYear: 2015}
	}
	err := RecordStoreIDLookup(ctx, testDB, userID, "playstation-store",
		[]string{"C1", "C2", "C3", "C4", "C5", "C6", "C7", "C8", "C9", "C10", "C11"}, map[string][]StoreIDGame{
			"C1":  {{IGDBID: 8000, Title: "Mafia: Trilogy", GameType: 3}},
			"C2":  {{IGDBID: 11203, Title: "Galak-Z: The Dimensional"}},
			"C3":  {{IGDBID: 119171, Title: "Baldur's Gate III"}},
			"C4":  {{IGDBID: 17000, Title: "Call of Duty: Infinite Warfare"}},
			"C5":  {{IGDBID: 9800, Title: "LittleBigPlanet 3: The Journey Home", GameType: 1, ParentID: 9700, ParentTitle: "LittleBigPlanet 3"}},
			"C6":  {lis(7001)},
			"C7":  {lis(7001), lis(7002)},
			"C8":  {{IGDBID: 20001, Title: "Batman: The Telltale Series - Episode 1: Realm of Shadows", GameType: enum.EpisodeGameType, ParentID: 20000, ParentTitle: "Batman: The Telltale Series"}},
			"C9":  {{IGDBID: 71, Title: "Portal"}, {IGDBID: 9000, Title: "Portal: Still Alive"}},
			"C10": {{IGDBID: 7100, Title: "Tales Episode 1", GameType: enum.EpisodeGameType}},
			"C11": {{IGDBID: 2957, Title: "Knack"}},
		}, true)
	if err != nil {
		t.Fatalf("RecordStoreIDLookup: %v", err)
	}

	for name, tc := range map[string]struct {
		id     string
		result models.StoreIDResult
		igdbID int32
		title  string
	}{
		"same title":                   {same, models.StoreIDOne, 8000, "Mafia: Trilogy"},
		"other title on a shared ID":   {sharedOther, models.StoreIDNone, 0, ""},
		"close title, a subtitle":      {subtitle, models.StoreIDOne, 11203, "Galak-Z: The Dimensional"},
		"close title, a numeral":       {numeral, models.StoreIDOne, 119171, "Baldur's Gate III"},
		"different game":               {farOff, models.StoreIDNone, 0, ""},
		"a DLC of the game":            {dlc, models.StoreIDNone, 0, ""},
		"episode, season's title":      {episode, models.StoreIDOne, 7000, "Life Is Strange"},
		"two episodes of one season":   {twoEpisodes, models.StoreIDOne, 7000, "Life Is Strange"},
		"episode, close to the season": {shortSeason, models.StoreIDOne, 20000, "Batman: The Telltale Series"},
		"several":                      {several, models.StoreIDSeveral, 0, ""},
		"episode without a season":     {orphanEpisode, models.StoreIDNone, 0, ""},
		"same title in capitals":       {capitals, models.StoreIDOne, 2957, "Knack"},
	} {
		g := loadGame(t, tc.id)
		if storeIDResult(g) != tc.result {
			t.Errorf("%s: result %q, want %q", name, storeIDResult(g), tc.result)
			continue
		}
		if tc.result != models.StoreIDOne {
			if g.StoreIDIGDBID != nil || g.StoreIDIGDBTitle != nil {
				t.Errorf("%s: names %v %v, want no game", name, g.StoreIDIGDBID, g.StoreIDIGDBTitle)
			}
			continue
		}
		if g.StoreIDIGDBID == nil || *g.StoreIDIGDBID != tc.igdbID || g.StoreIDIGDBTitle == nil || *g.StoreIDIGDBTitle != tc.title {
			t.Errorf("%s: names %v %v, want %d %q", name, g.StoreIDIGDBID, g.StoreIDIGDBTitle, tc.igdbID, tc.title)
		}
	}
	// An Episode counts as its season, with the season's year.
	if g := loadGame(t, episode); g.StoreIDIGDBYear == nil || *g.StoreIDIGDBYear != 2015 {
		t.Errorf("episode: year %v, want the season's 2015", g.StoreIDIGDBYear)
	}
}

// A PlayStation Store copy has three names (#2131): the library name, the
// title name and the name of the product that granted it. The one game a
// concept names counts when any of them equals its title; the product name
// is left out when the title name has every word of it and more, an extra of
// that product. Otherwise it counts
// only when IGDB lists it as an original, with no version parent and no
// parent game, and a close name has no word its title lacks: the same game
// spelt differently, never another edition. The names are real ones from a
// probe of one library.
func TestRecordStoreIDLookup_LooseNames(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	n := 0
	concepts := []string{}
	found := map[string][]StoreIDGame{}
	type want struct {
		id     string
		igdbID int32 // 0: the concept names no game
	}
	wants := map[string]want{}
	add := func(name, library, titleName, productName string, g StoreIDGame, counts bool) {
		n++
		concept := fmt.Sprintf("C%d", n)
		eg := egtest.Game{UserID: userID, Storefront: "playstation-store", ExternalID: fmt.Sprintf("CUSA%d", n), Title: library, IGDBStoreID: concept}
		if titleName != "" || productName != "" {
			eg.SourceMetadata = map[string]string{
				storefrontadapter.MetaTitleName:   titleName,
				storefrontadapter.MetaProductName: productName,
			}
		}
		w := want{id: egtest.Insert(t, testDB, eg)}
		if counts {
			w.igdbID = g.IGDBID
		}
		wants[name] = w
		concepts = append(concepts, concept)
		found[concept] = []StoreIDGame{g}
	}

	add("the title name equals it", "YAKUZA 3", "Yakuza 3 Remastered", "Yakuza 3 Remastered",
		StoreIDGame{IGDBID: 1, Title: "Yakuza 3 Remastered", GameType: 9, ParentID: 100, ParentTitle: "Yakuza 3"}, true)
	add("the product name equals it", "Control", "Control", "CONTROL Ultimate Edition",
		StoreIDGame{IGDBID: 2, Title: "Control: Ultimate Edition", GameType: 3, VersionParentID: 200}, true)
	add("the product name never rules it out", "Ghost of Tsushima", "Ghost of Tsushima", "Ghost of Tsushima: Legends",
		StoreIDGame{IGDBID: 3, Title: "Ghost of Tsushima"}, true)
	add("an original with a subtitle only IGDB has", "Galak-Z", "GALAK-Z", "GALAK-Z",
		StoreIDGame{IGDBID: 4, Title: "Galak-Z: The Dimensional"}, true)
	add("an original, Roman for Arabic", "Alan Wake 2", "Alan Wake 2", "Alan Wake 2",
		StoreIDGame{IGDBID: 5, Title: "Alan Wake II"}, true)
	add("an original, words joined", "Tony Hawk's Pro Skater 1 + 2", "Tony Hawk's™ Pro Skater™ 1 + 2", "Tony Hawk's™ Pro Skater™ 1 + 2 - Cross-Gen Deluxe Bundle",
		StoreIDGame{IGDBID: 6, Title: "Tony Hawk's Pro Skater 1+2", GameType: 3}, true)
	add("an original, punctuation only IGDB has", "Stick it to The Man", "Stick it to the Man™", "Stick it to the Man™",
		StoreIDGame{IGDBID: 7, Title: "Stick it to the Man!"}, true)
	add("an edition only IGDB names", "Farming Simulator 19", "Farming Simulator 19", "Farming Simulator 19",
		StoreIDGame{IGDBID: 8, Title: "Farming Simulator 19: Premium Edition", VersionParentID: 800}, false)
	add("a close game with a parent game", "Sonic Colours: Ultimate", "Sonic Colours: Ultimate", "Sonic Colours: Ultimate",
		StoreIDGame{IGDBID: 9, Title: "Sonic Colors: Ultimate", GameType: 9, ParentID: 900, ParentTitle: "Sonic Colors"}, false)
	add("an edition only Sony names", "Invisible, Inc. Console Edition", "INVISIBLE, INC. CONSOLE EDITION", "Invisible, Inc. Console Edition",
		StoreIDGame{IGDBID: 10, Title: "Invisible, Inc."}, false)
	add("an extra of the game", "The Art of Horizon Zero Dawn™", "Horizon Zero Dawn™ Digital Art Book", "Horizon Zero Dawn™ Complete Edition",
		StoreIDGame{IGDBID: 11, Title: "Horizon Zero Dawn"}, false)
	add("an extra the product granted: the title name has the product name and more", "WipEout™ digital art book", "WipEout™ Omega Collection Digital art book", "WipEout™ Omega Collection",
		StoreIDGame{IGDBID: 13, Title: "WipEout: Omega Collection", GameType: 3}, false)
	add("no other names stored, an edition only IGDB names", "Shadow of the Tomb Raider", "", "",
		StoreIDGame{IGDBID: 12, Title: "Shadow of the Tomb Raider: Definitive Edition", GameType: 3, VersionParentID: 1200}, false)

	if err := RecordStoreIDLookup(ctx, testDB, userID, "playstation-store", concepts, found, true); err != nil {
		t.Fatalf("RecordStoreIDLookup: %v", err)
	}
	for name, w := range wants {
		g := loadGame(t, w.id)
		var got int32
		if g.StoreIDIGDBID != nil {
			got = *g.StoreIDIGDBID
		}
		wantResult := models.StoreIDNone
		if w.igdbID != 0 {
			wantResult = models.StoreIDOne
		}
		if storeIDResult(g) != wantResult || got != w.igdbID {
			t.Errorf("%s: result %q game %d, want %q game %d", name, storeIDResult(g), got, wantResult, w.igdbID)
		}
	}
}

func TestSeen_IGDBStoreID(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	see := func(igdbStoreID string) string {
		t.Helper()
		id, _, err := Seen(ctx, testDB, Sighting{
			UserID: userID, Storefront: "steam", ExternalID: "CUSA1", Title: "Game",
			IGDBStoreID: igdbStoreID, Platforms: []string{"pc-windows"},
		})
		if err != nil {
			t.Fatalf("Seen: %v", err)
		}
		return id
	}

	id := see("10")
	if g := loadGame(t, id); g.IGDBStoreID == nil || *g.IGDBStoreID != "10" {
		t.Fatalf("igdb_store_id = %v, want 10", g.IGDBStoreID)
	}
	if err := RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{"10"}, map[string][]StoreIDGame{"10": {{IGDBID: 5, Title: "G", ReleaseYear: 1999}}}, false); err != nil {
		t.Fatal(err)
	}

	see("10")
	if g := loadGame(t, id); storeIDResult(g) != models.StoreIDOne {
		t.Errorf("the same ID seen again: result %q, want it kept", storeIDResult(g))
	}

	// A changed ID makes the stored result stale.
	see("11")
	if g := loadGame(t, id); g.StoreIDResult != nil || g.StoreIDIGDBID != nil || g.StoreIDIGDBYear != nil || *g.IGDBStoreID != "11" {
		t.Errorf("a changed ID: igdb_store_id %v result %q, want 11 and no result", g.IGDBStoreID, storeIDResult(g))
	}

	// A sync that brings no ID (Epic's catalog did not answer for the game)
	// keeps the stored ID and its result.
	if err := RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{"11"}, map[string][]StoreIDGame{"11": {{IGDBID: 6, Title: "H"}}}, false); err != nil {
		t.Fatal(err)
	}
	see("")
	if g := loadGame(t, id); g.IGDBStoreID == nil || *g.IGDBStoreID != "11" || storeIDResult(g) != models.StoreIDOne {
		t.Errorf("no ID seen: igdb_store_id %v result %q, want 11 and its result kept", g.IGDBStoreID, storeIDResult(g))
	}
}

func TestMatchByStoreID(t *testing.T) {
	ctx := context.Background()
	lookedUp := func(t *testing.T, userID string, g egtest.Game, found []StoreIDGame) string {
		t.Helper()
		g.UserID, g.IGDBStoreID = userID, g.ExternalID
		id := egtest.Insert(t, testDB, g)
		var m map[string][]StoreIDGame
		if found != nil {
			m = map[string][]StoreIDGame{g.ExternalID: found}
		}
		if err := RecordStoreIDLookup(ctx, testDB, userID, "steam", []string{g.ExternalID}, m, false); err != nil {
			t.Fatal(err)
		}
		return id
	}

	t.Run("matches an undecided game to its game, not a same-title decision", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		seedGame(t, 100, "Other")
		egtest.Insert(t, testDB, egtest.Game{UserID: userID, Title: "Doom", ExternalID: "1", ResolvedIGDBID: 100})
		id := lookedUp(t, userID, egtest.Game{Title: "Doom", ExternalID: "2"}, []StoreIDGame{{IGDBID: 233, Title: "DOOM (2016)"}})

		got, err := MatchByStoreID(ctx, testDB, id)
		if err != nil {
			t.Fatalf("MatchByStoreID: %v", err)
		}
		if got == nil || *got != 233 {
			t.Fatalf("matched = %v, want 233", got)
		}
		if g := loadGame(t, id); g.ResolvedIGDBID == nil || *g.ResolvedIGDBID != 233 {
			t.Errorf("resolved = %v, want 233", g.ResolvedIGDBID)
		}
		var title string
		if err := testDB.NewRaw(`SELECT title FROM games WHERE id = 233`).Scan(ctx, &title); err != nil || title != "DOOM (2016)" {
			t.Errorf("games row title = %q (%v), want the IGDB title", title, err)
		}
	})

	t.Run("a decided game keeps its decision", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		seedGame(t, 100, "Mine")
		matched := lookedUp(t, userID, egtest.Game{ExternalID: "1", ResolvedIGDBID: 100}, []StoreIDGame{{IGDBID: 233, Title: "X"}})
		skipped := lookedUp(t, userID, egtest.Game{ExternalID: "2", Skipped: true}, []StoreIDGame{{IGDBID: 233, Title: "X"}})

		for name, id := range map[string]string{"matched": matched, "skipped": skipped} {
			got, err := MatchByStoreID(ctx, testDB, id)
			if err != nil || got != nil {
				t.Errorf("%s: MatchByStoreID = %v, %v; want nothing written, no error", name, got, err)
			}
		}
		if g := loadGame(t, matched); *g.ResolvedIGDBID != 100 {
			t.Errorf("matched game now matched to %d", *g.ResolvedIGDBID)
		}
		if g := loadGame(t, skipped); !g.IsSkipped || g.ResolvedIGDBID != nil {
			t.Errorf("skipped game changed: skipped %v resolved %v", g.IsSkipped, g.ResolvedIGDBID)
		}
	})

	t.Run("no single game: nothing written", func(t *testing.T) {
		truncateAllTables(t)
		userID := seedUser(t)
		none := lookedUp(t, userID, egtest.Game{ExternalID: "1"}, nil)
		several := lookedUp(t, userID, egtest.Game{ExternalID: "2"}, []StoreIDGame{{IGDBID: 1, Title: "A"}, {IGDBID: 2, Title: "B"}})
		never := egtest.Insert(t, testDB, egtest.Game{UserID: userID, ExternalID: "3"})

		for name, id := range map[string]string{"none": none, "several": several, "never looked up": never} {
			got, err := MatchByStoreID(ctx, testDB, id)
			if !errors.Is(err, ErrNoStoreIDMatch) || got != nil {
				t.Errorf("%s: MatchByStoreID = %v, %v; want ErrNoStoreIDMatch", name, got, err)
			}
			if g := loadGame(t, id); g.ResolvedIGDBID != nil {
				t.Errorf("%s: matched to %d", name, *g.ResolvedIGDBID)
			}
		}
	})
}
