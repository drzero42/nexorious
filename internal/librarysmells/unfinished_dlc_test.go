package librarysmells

import (
	"context"
	"testing"
)

// seedDLC links gameID to parentID as IGDB game type gameType, and sets the
// play status and wishlist state of its user game ugID.
func seedDLC(t *testing.T, ugID string, gameID, parentID int32, gameType int16, status string, wishlisted bool) {
	t.Helper()
	ctx := context.Background()
	if _, err := testDB.NewRaw(`UPDATE games SET igdb_game_type = ?, igdb_parent_game_id = ? WHERE id = ?`,
		gameType, parentID, gameID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	setEntry(t, ugID, status, wishlisted)
}

// setEntry sets the play status and wishlist state of the user game ugID.
func setEntry(t *testing.T, ugID, status string, wishlisted bool) {
	t.Helper()
	if _, err := testDB.NewRaw(`UPDATE user_games SET play_status = ?, is_wishlisted = ? WHERE id = ?`,
		status, wishlisted, ugID).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDetectUnfinishedDLC_StatusRules(t *testing.T) {
	cases := []struct {
		name       string
		parent     string
		dlcType    int16
		dlc        string
		wishlisted bool
		flags      bool
	}{
		{"completed game, in-progress DLC", "completed", 1, "in_progress", false, true},
		{"mastered game, not-started expansion", "mastered", 2, "not_started", false, true},
		{"dominated game, shelved DLC", "dominated", 1, "shelved", false, true},
		{"completed game, unfinished episode", "completed", 6, "not_started", false, false},
		{"completed game, DLC to replay", "completed", 1, "replay", false, true},
		{"completed game, completed DLC", "completed", 1, "completed", false, false},
		{"completed game, dropped DLC", "completed", 1, "dropped", false, false},
		{"completed game, DLC not interested in", "completed", 1, "not_interested", false, false},
		{"completed game, wishlisted DLC", "completed", 1, "not_started", true, false},
		{"completed game, unfinished pack", "completed", 13, "not_started", false, false},
		{"completed game, unfinished port", "completed", 11, "in_progress", false, false},
		{"in-progress game, unfinished DLC", "in_progress", 1, "not_started", false, false},
		{"dropped game, unfinished DLC", "dropped", 1, "not_started", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			game := seedUserGame(t, userID, 100)
			setStatus(t, game, tc.parent)
			dlc := seedUserGame(t, userID, 101)
			seedDLC(t, dlc, 101, 100, tc.dlcType, tc.dlc, tc.wishlisted)

			items, err := detectUnfinishedDLC(context.Background(), testDB, userID)
			if err != nil {
				t.Fatalf("detect: %v", err)
			}
			if got := flaggedIDSet(items)[game]; got != tc.flags {
				t.Errorf("flagged = %v, want %v", got, tc.flags)
			}
			if flaggedIDSet(items)[dlc] {
				t.Error("the DLC itself must not flag")
			}
		})
	}
}

// The finding is the game, once, naming each unfinished DLC; DLC not in the
// library and other users' DLC are not counted; an ignore suppresses it.
func TestDetectUnfinishedDLC_NamesEachUnfinishedDLC(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	game := seedUserGame(t, userID, 100)
	setStatus(t, game, "completed")
	b := seedUserGame(t, userID, 102)
	seedDLC(t, b, 102, 100, 1, "in_progress", false)
	a := seedUserGame(t, userID, 101)
	seedDLC(t, a, 101, 100, 2, "not_started", false)
	done := seedUserGame(t, userID, 103)
	seedDLC(t, done, 103, 100, 1, "completed", false)
	// Another user's unfinished DLC of the same game is not this user's.
	other := seedUser(t)
	otherDLC := seedUserGame(t, other, 104)
	seedDLC(t, otherDLC, 104, 100, 1, "not_started", false)

	items, err := detectUnfinishedDLC(ctx, testDB, userID)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(items) != 1 || items[0].UserGameID != game {
		t.Fatalf("items = %+v, want the game once", items)
	}
	if d := items[0].Detail; d == nil || *d != "Game 101, Game 102" {
		t.Errorf("detail = %v, want %q", d, "Game 101, Game 102")
	}

	ignore(t, userID, game, "unfinished-dlc")
	items, err = detectUnfinishedDLC(ctx, testDB, userID)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("ignored game still flags: %+v", items)
	}
}

func TestUnfinishedDLCIsRegistered(t *testing.T) {
	if _, ok := Lookup("unfinished-dlc"); !ok {
		t.Fatal("unfinished-dlc is not in the registry")
	}
}
