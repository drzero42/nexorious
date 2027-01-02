package externalgame

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

// copyOwnership is the Ownership status of the user's Copy of game 900 on
// platform from the PlayStation Store.
func copyOwnership(t *testing.T, userID, platform string) string {
	t.Helper()
	var got string
	if err := testDB.NewRaw(`SELECT ugp.ownership_status FROM user_game_platforms ugp
		JOIN user_games ug ON ug.id = ugp.user_game_id
		WHERE ug.user_id = ? AND ug.game_id = 900 AND ugp.platform = ? AND ugp.storefront = 'playstation-store'`,
		userID, platform).Scan(context.Background(), &got); err != nil {
		t.Fatalf("read copy on %s: %v", platform, err)
	}
	return got
}

// setCopyOwnership stores status on the user's Copies of game 900, as the
// user does by hand.
func setCopyOwnership(t *testing.T, userID, status string) {
	t.Helper()
	if _, err := testDB.NewRaw(`UPDATE user_game_platforms SET ownership_status = ?
		WHERE user_game_id IN (SELECT id FROM user_games WHERE user_id = ? AND game_id = 900)`,
		status, userID).Exec(context.Background()); err != nil {
		t.Fatalf("set copy ownership: %v", err)
	}
}

// A game the storefront stops listing takes its subscription Copies to no
// longer owned: the account cannot play them any more. A Copy the user owns,
// borrowed or rented stays (#2272).
func TestMarkUnavailable_LowersASubscriptionCopy(t *testing.T) {
	cases := []struct {
		stored string // the Copy's ownership when the game leaves
		want   string
	}{
		{"subscription", "no_longer_owned"},
		{"owned", "owned"},
		{"borrowed", "borrowed"},
		{"rented", "rented"},
	}
	for _, tc := range cases {
		t.Run(tc.stored, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			userID := seedUser(t)
			seedGame(t, 900, "Ghost of Tsushima")
			id := egtest.Insert(t, testDB, egtest.Game{
				UserID: userID, Storefront: "playstation-store", ExternalID: "PPSA05031_00", Title: "Ghost of Tsushima",
				ResolvedIGDBID: 900, OwnershipStatus: "subscription", Platforms: []string{"playstation-4", "playstation-5"},
			})
			if _, err := WriteToLibrary(ctx, testDB, userID, id); err != nil {
				t.Fatalf("WriteToLibrary: %v", err)
			}
			setCopyOwnership(t, userID, tc.stored)

			changed, err := MarkUnavailable(ctx, testDB, id)
			if err != nil || !changed {
				t.Fatalf("MarkUnavailable = %v, %v, want true", changed, err)
			}
			for _, platform := range []string{"playstation-4", "playstation-5"} {
				if got := copyOwnership(t, userID, platform); got != tc.want {
					t.Errorf("copy on %s = %q, want %q", platform, got, tc.want)
				}
			}
		})
	}
}

// A Copy two games write to is lowered only when the last of them leaves,
// whichever leaves first: while the storefront still lists one, the account
// still has the game (#2272).
func TestMarkUnavailable_CopyIsLoweredWhenItsLastGameLeaves(t *testing.T) {
	for _, firstGoesFirst := range []bool{true, false} {
		name := "second leaves first"
		if firstGoesFirst {
			name = "first leaves first"
		}
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			userID := seedUser(t)
			seedGame(t, 900, "Ghost of Tsushima")
			var ids []string
			for _, externalID := range []string{"PPSA03208_00", "PPSA05031_00"} {
				id := egtest.Insert(t, testDB, egtest.Game{
					UserID: userID, Storefront: "playstation-store", ExternalID: externalID, Title: "Ghost of Tsushima",
					ResolvedIGDBID: 900, OwnershipStatus: "subscription", Platforms: []string{"playstation-5"},
				})
				if _, err := WriteToLibrary(ctx, testDB, userID, id); err != nil {
					t.Fatalf("WriteToLibrary: %v", err)
				}
				ids = append(ids, id)
			}
			if !firstGoesFirst {
				ids[0], ids[1] = ids[1], ids[0]
			}

			if _, err := MarkUnavailable(ctx, testDB, ids[0]); err != nil {
				t.Fatalf("MarkUnavailable: %v", err)
			}
			if got := copyOwnership(t, userID, "playstation-5"); got != "subscription" {
				t.Errorf("copy with one game still listed = %q, want subscription", got)
			}
			if _, err := MarkUnavailable(ctx, testDB, ids[1]); err != nil {
				t.Fatalf("MarkUnavailable: %v", err)
			}
			if got := copyOwnership(t, userID, "playstation-5"); got != "no_longer_owned" {
				t.Errorf("copy with no game listed = %q, want no_longer_owned", got)
			}
		})
	}
}

// A game the storefront lists again as a subscription, as after a renewed
// membership, brings its Copy back to subscription (#2272).
func TestMarkUnavailable_AGameListedAgainIsASubscriptionAgain(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	seedGame(t, 900, "Ghost of Tsushima")
	sighting := Sighting{
		UserID: userID, Storefront: "playstation-store", ExternalID: "PPSA05031_00", Title: "Ghost of Tsushima",
		OwnershipStatus: "subscription", Platforms: []string{"playstation-5"},
	}
	id, _, err := Seen(ctx, testDB, sighting)
	if err != nil {
		t.Fatalf("Seen: %v", err)
	}
	if _, err := testDB.NewRaw(`UPDATE external_games SET resolved_igdb_id = 900 WHERE id = ?`, id).Exec(ctx); err != nil {
		t.Fatalf("match: %v", err)
	}
	if _, err := WriteToLibrary(ctx, testDB, userID, id); err != nil {
		t.Fatalf("WriteToLibrary: %v", err)
	}
	if _, err := MarkUnavailable(ctx, testDB, id); err != nil {
		t.Fatalf("MarkUnavailable: %v", err)
	}

	if _, _, err := Seen(ctx, testDB, sighting); err != nil {
		t.Fatalf("Seen again: %v", err)
	}
	if _, err := WriteToLibrary(ctx, testDB, userID, id); err != nil {
		t.Fatalf("WriteToLibrary again: %v", err)
	}
	if got := copyOwnership(t, userID, "playstation-5"); got != "subscription" {
		t.Errorf("copy of a game listed again = %q, want subscription", got)
	}
}

// A lapsed subscription title the storefront still lists does not keep the
// Copy a subscription when the active title leaves: no game gives it that
// status any more (#2272).
func TestMarkUnavailable_ALapsedTitleDoesNotKeepTheCopyASubscription(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)
	seedGame(t, 900, "Ghost of Tsushima")
	title := func(externalID, ownership string) string {
		return egtest.Insert(t, testDB, egtest.Game{
			UserID: userID, Storefront: "playstation-store", ExternalID: externalID, Title: "Ghost of Tsushima",
			ResolvedIGDBID: 900, OwnershipStatus: ownership, Platforms: []string{"playstation-5"},
		})
	}
	active := title("PPSA05031_00", "subscription")
	title("PPSA03208_00", "no_longer_owned")
	if _, err := WriteToLibrary(ctx, testDB, userID, active); err != nil {
		t.Fatalf("WriteToLibrary: %v", err)
	}

	if _, err := MarkUnavailable(ctx, testDB, active); err != nil {
		t.Fatalf("MarkUnavailable: %v", err)
	}
	if got := copyOwnership(t, userID, "playstation-5"); got != "no_longer_owned" {
		t.Errorf("copy = %q, want no_longer_owned", got)
	}
}
