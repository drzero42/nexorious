package gamedlc

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/services/igdb"
)

const (
	notForBroadcast = 122133
	liveAndSpooky   = 235574
	bitsOfYourLife  = 240678
	timeloop        = 240693
)

func nfbIGDB() *fakeIGDB {
	return &fakeIGDB{configured: true, dlc: map[int][]igdb.GameMetadata{
		notForBroadcast: {
			{IgdbID: liveAndSpooky, Title: "Live & Spooky", GameType: ptr(int16(1)), CoverArtURL: ptr("https://images.igdb.com/spooky.jpg")},
			{IgdbID: bitsOfYourLife, Title: "Bits of Your Life", GameType: ptr(int16(1))},
			{IgdbID: timeloop, Title: "The Timeloop", GameType: ptr(int16(1))},
		},
	}}
}

// seedNFB puts Not for Broadcast in u1's library, with Live & Spooky in
// progress.
func seedNFB(t *testing.T) {
	t.Helper()
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, notForBroadcast, "Not for Broadcast", ptr(int16(0)), nil)
	insertGame(t, liveAndSpooky, "Live & Spooky", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-nfb", "u1", notForBroadcast, "completed", false)
	insertUserGame(t, "ug-spooky", "u1", liveAndSpooky, "in_progress", false)
}

func TestForUserGame_ListsIGDBDLCWithLibraryEntries(t *testing.T) {
	seedNFB(t)

	got, err := ForUserGame(context.Background(), testDB, nfbIGDB(), "u1", "ug-nfb")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	if !got.IGDBListed {
		t.Error("IGDBListed = false, want true")
	}
	if len(got.DLC) != 3 {
		t.Fatalf("DLC = %+v, want the 3 from IGDB", got.DLC)
	}
	spooky := got.DLC[0]
	if spooky.IgdbID != liveAndSpooky || spooky.Library == nil ||
		spooky.Library.UserGameID != "ug-spooky" || spooky.Library.PlayStatus != "in_progress" {
		t.Errorf("Live & Spooky = %+v, want its library entry in progress", spooky)
	}
	// A DLC in the library shows the stored cover, not IGDB's.
	if spooky.CoverArtURL == nil || *spooky.CoverArtURL != "/static/cover_art/Live & Spooky.jpg" {
		t.Errorf("Live & Spooky cover = %v, want the stored one", spooky.CoverArtURL)
	}
	if got.DLC[1].Library != nil || got.DLC[2].Library != nil {
		t.Errorf("DLC not in the library has a library entry: %+v", got.DLC[1:])
	}
	if got.Parent != nil {
		t.Errorf("Parent = %+v, want nil for a main game", got.Parent)
	}
}

func TestForUserGame_WithoutIGDBListsTheLibrarysDLC(t *testing.T) {
	seedNFB(t)
	// A pack linked to the game is not DLC; a wishlisted DLC is listed.
	insertGame(t, 999001, "Costume Pack", ptr(int16(13)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-pack", "u1", 999001, "not_started", false)
	insertGame(t, timeloop, "The Timeloop", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-timeloop", "u1", timeloop, "not_started", true)

	for name, client := range map[string]*fakeIGDB{
		"not configured": {configured: false},
		"IGDB fails":     {configured: true, err: igdb.ErrTwitchAuth},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ForUserGame(context.Background(), testDB, client, "u1", "ug-nfb")
			if err != nil {
				t.Fatalf("ForUserGame: %v", err)
			}
			if got.IGDBListed {
				t.Error("IGDBListed = true, want false")
			}
			var titles []string
			for _, d := range got.DLC {
				titles = append(titles, d.Title)
				if d.Library == nil {
					t.Errorf("%s has no library entry", d.Title)
				}
			}
			if len(titles) != 2 || titles[0] != "Live & Spooky" || titles[1] != "The Timeloop" {
				t.Errorf("DLC = %v, want Live & Spooky and The Timeloop", titles)
			}
		})
	}
}

func TestForUserGame_DLCLinksToItsParent(t *testing.T) {
	seedNFB(t)
	got, err := ForUserGame(context.Background(), testDB, &fakeIGDB{configured: false}, "u1", "ug-spooky")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	p := got.Parent
	if p == nil || p.IgdbID != notForBroadcast || p.Title == nil || *p.Title != "Not for Broadcast" {
		t.Fatalf("Parent = %+v, want Not for Broadcast", p)
	}
	if p.Library == nil || p.Library.UserGameID != "ug-nfb" {
		t.Errorf("Parent library = %+v, want ug-nfb", p.Library)
	}
}

func TestForUserGame_ParentNotInTheTableIsNamedByIGDB(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, liveAndSpooky, "Live & Spooky", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-spooky", "u1", liveAndSpooky, "not_started", false)

	client := nfbIGDB()
	client.games = map[int]igdb.GameMetadata{notForBroadcast: {IgdbID: notForBroadcast, Title: "Not for Broadcast"}}
	got, err := ForUserGame(context.Background(), testDB, client, "u1", "ug-spooky")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	p := got.Parent
	if p == nil || p.Title == nil || *p.Title != "Not for Broadcast" || p.Library != nil {
		t.Fatalf("Parent = %+v, want Not for Broadcast from IGDB, not in the library", p)
	}

	// Without IGDB the parent is still linked, unnamed.
	got, err = ForUserGame(context.Background(), testDB, &fakeIGDB{}, "u1", "ug-spooky")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	if got.Parent == nil || got.Parent.IgdbID != notForBroadcast || got.Parent.Title != nil {
		t.Fatalf("Parent = %+v, want an unnamed link to %d", got.Parent, notForBroadcast)
	}
}

// A port has a parent too, but it is not DLC: it gets no parent link.
func TestForUserGame_PortHasNoParentLink(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, notForBroadcast, "Not for Broadcast", ptr(int16(0)), nil)
	insertGame(t, 999002, "Not for Broadcast VR", ptr(int16(11)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-vr", "u1", 999002, "not_started", false)

	got, err := ForUserGame(context.Background(), testDB, &fakeIGDB{}, "u1", "ug-vr")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	if got.Parent != nil {
		t.Errorf("Parent = %+v, want nil for a port", got.Parent)
	}
}

func TestForUserGame_AnotherUsersGameIsNotFound(t *testing.T) {
	seedNFB(t)
	insertUser(t, "u2")
	_, err := ForUserGame(context.Background(), testDB, &fakeIGDB{}, "u2", "ug-nfb")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows", err)
	}
}
