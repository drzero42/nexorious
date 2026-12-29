package gamedlc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"
)

const (
	notForBroadcast = 122133
	liveAndSpooky   = 235574
	bitsOfYourLife  = 240678
	timeloop        = 240693
)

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

func TestForUserGame_ListsTheDLCTheUserAdded(t *testing.T) {
	seedNFB(t)
	// Wishlisted DLC is listed. A pack and an episode linked to the game are
	// not DLC, and DLC only another user added is not the user's.
	insertGame(t, timeloop, "The Timeloop", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-timeloop", "u1", timeloop, "not_started", true)
	insertGame(t, 999001, "Costume Pack", ptr(int16(13)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-pack", "u1", 999001, "not_started", false)
	insertGame(t, 999003, "Episode 2", ptr(int16(6)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-episode", "u1", 999003, "not_started", false)
	insertUser(t, "u2")
	insertGame(t, bitsOfYourLife, "Bits of Your Life", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-bits-u2", "u2", bitsOfYourLife, "not_started", false)

	got, err := ForUserGame(context.Background(), testDB, "u1", "ug-nfb")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	if len(got.DLC) != 2 {
		t.Fatalf("DLC = %+v, want Live & Spooky and The Timeloop", got.DLC)
	}
	spooky, tl := got.DLC[0], got.DLC[1]
	if spooky.IgdbID != liveAndSpooky || spooky.Library.UserGameID != "ug-spooky" ||
		spooky.Library.PlayStatus != "in_progress" || spooky.Library.IsWishlisted {
		t.Errorf("Live & Spooky = %+v, want its library entry in progress", spooky)
	}
	if spooky.CoverArtURL == nil || *spooky.CoverArtURL != "/static/cover_art/Live & Spooky.jpg" {
		t.Errorf("Live & Spooky cover = %v, want the stored one", spooky.CoverArtURL)
	}
	if tl.IgdbID != timeloop || !tl.Library.IsWishlisted {
		t.Errorf("The Timeloop = %+v, want it wishlisted", tl)
	}
	if got.Parent != nil {
		t.Errorf("Parent = %+v, want nil for a main game", got.Parent)
	}
}

func TestForUserGame_DLCLinksToItsParent(t *testing.T) {
	seedNFB(t)
	got, err := ForUserGame(context.Background(), testDB, "u1", "ug-spooky")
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
	if len(got.DLC) != 0 {
		t.Errorf("DLC = %+v, want none for a DLC", got.DLC)
	}
}

// A parent no one added is named by the title IGDB gave when the DLC was
// fetched.
func TestForUserGame_ParentNotInTheTableIsNamedByTheStoredTitle(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, liveAndSpooky, "Live & Spooky", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-spooky", "u1", liveAndSpooky, "not_started", false)

	got, err := ForUserGame(context.Background(), testDB, "u1", "ug-spooky")
	if err != nil {
		t.Fatalf("ForUserGame: %v", err)
	}
	p := got.Parent
	if p == nil || p.IgdbID != notForBroadcast || p.Title == nil ||
		*p.Title != "IGDB's name for Live & Spooky's parent" || p.Library != nil {
		t.Fatalf("Parent = %+v, want the stored title, not in the library", p)
	}
}

// A port has a parent too, but it is not DLC: it gets no parent link.
func TestForUserGame_PortHasNoParentLink(t *testing.T) {
	truncateAllTables(t)
	insertUser(t, "u1")
	insertGame(t, notForBroadcast, "Not for Broadcast", ptr(int16(0)), nil)
	insertGame(t, 999002, "Not for Broadcast VR", ptr(int16(11)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-vr", "u1", 999002, "not_started", false)

	got, err := ForUserGame(context.Background(), testDB, "u1", "ug-vr")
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
	_, err := ForUserGame(context.Background(), testDB, "u2", "ug-nfb")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows", err)
	}
}

// HasDLC is true only once a fetch found DLC on IGDB; a game not fetched
// since the upgrade (NULL) counts as having none (#2017).
func TestForUserGame_HasDLCOnlyWhenIGDBListsSome(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stored *bool
		want   bool
	}{
		{"listed", ptr(true), true},
		{"none listed", ptr(false), false},
		{"not fetched yet", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seedNFB(t)
			exec(t, `UPDATE games SET igdb_has_dlc = ? WHERE id = ?`, tc.stored, notForBroadcast)
			got, err := ForUserGame(context.Background(), testDB, "u1", "ug-nfb")
			if err != nil {
				t.Fatal(err)
			}
			if got.HasDLC != tc.want {
				t.Errorf("HasDLC = %v, want %v", got.HasDLC, tc.want)
			}
		})
	}
}

// Each DLC card shows the platforms the user has the DLC on, each once, as
// the library's cards do; a wishlisted DLC has none (#2017).
func TestForUserGame_DLCPlatforms(t *testing.T) {
	seedNFB(t)
	insertGame(t, timeloop, "The Timeloop", ptr(int16(1)), ptr(int32(notForBroadcast)))
	insertUserGame(t, "ug-timeloop", "u1", timeloop, "not_started", true)
	for i, c := range []struct{ platform, storefront string }{
		{"playstation-5", "playstation-store"},
		{"pc-windows", "steam"},
		{"pc-windows", "gog"},
	} {
		exec(t, `INSERT INTO user_game_platforms (id, user_game_id, platform, storefront) VALUES (?, ?, ?, ?)`,
			fmt.Sprintf("ugp-%d", i), "ug-spooky", c.platform, c.storefront)
	}

	got, err := ForUserGame(context.Background(), testDB, "u1", "ug-nfb")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.DLC) != 2 {
		t.Fatalf("DLC = %+v, want Live & Spooky and The Timeloop", got.DLC)
	}
	if p := got.DLC[0].Platforms; !slices.Equal(p, []string{"pc-windows", "playstation-5"}) {
		t.Errorf("Live & Spooky platforms = %v, want pc-windows, playstation-5", p)
	}
	if p := got.DLC[1].Platforms; p == nil || len(p) != 0 {
		t.Errorf("The Timeloop platforms = %#v, want an empty list", p)
	}
}
