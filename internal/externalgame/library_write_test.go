package externalgame

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

func TestWriteToLibrary_FailureRollsBackWithTheCaller(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	egID := seedExternalGame(t, userID, extGame{resolved: 100, platforms: true})
	ctx := context.Background()

	err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := WriteToLibrary(ctx, tx, userID, egID); err != nil {
			return err
		}
		return context.Canceled // the caller fails after the write
	})
	if err == nil {
		t.Fatal("expected the transaction to fail")
	}
	if n := userGameCount(t, userID, 100); n != 0 {
		t.Errorf("user games after rollback: want 0, got %d", n)
	}
}

// The refusals callers branch on: the sync worker skips or fails its item,
// a Match or Unskip leaves the game out of the library write.
func TestWriteToLibrary_Refusals(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	otherUser := seedUser(t)

	cases := []struct {
		name string
		id   string
		want error
	}{
		{"unknown id", uuid.NewString(), ErrNotFound},
		{"another user's game", seedExternalGame(t, otherUser, extGame{resolved: 100, platforms: true}), ErrNotFound},
		// Skipped is checked before the match, so a skipped game with a match
		// and platforms is still refused as skipped.
		{"skipped", seedExternalGame(t, userID, extGame{skipped: true, resolved: 101, platforms: true}), ErrSkipped},
		{"unmatched", seedExternalGame(t, userID, extGame{platforms: true}), ErrUnmatched},
		{"no platform rows", seedExternalGame(t, userID, extGame{resolved: 102}), ErrNoPlatforms},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := WriteToLibrary(context.Background(), testDB, userID, tc.id)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
	var n int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_games`).Scan(context.Background(), &n); err != nil {
		t.Fatalf("count user games: %v", err)
	}
	if n != 0 {
		t.Errorf("user games after refusals: want 0, got %d", n)
	}
}

// A Copy gets the highest-ranked ownership of the storefront's editions of the
// game on its platform, so the order the editions are written in does not
// matter: a bought edition next to a PS Plus edition of the same game keeps
// the Copy owned, and the second write does not change it (#2099). So does a
// lapsed PS Plus edition, which is no longer owned (#2103). An edition the
// storefront no longer lists does not count.
func TestWriteToLibrary_CopyGetsTheEditionsHighestOwnership(t *testing.T) {
	cases := []struct {
		name          string
		firstOwned    bool   // the owned edition is written first
		ownedGone     bool   // the owned edition is no longer listed
		plusOwnership string // the PS Plus edition's ownership
		wantOwnership string
	}{
		{"owned edition first", true, false, "subscription", "owned"},
		{"subscription edition first", false, false, "subscription", "owned"},
		{"owned edition no longer listed", true, true, "subscription", "subscription"},
		{"owned edition first, PS Plus edition lapsed", true, false, "no_longer_owned", "owned"},
		{"lapsed PS Plus edition first", false, false, "no_longer_owned", "owned"},
		{"owned edition no longer listed, PS Plus edition lapsed", true, true, "no_longer_owned", "no_longer_owned"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			userID := seedUser(t)
			seedGame(t, 900, "Ghost of Tsushima")
			edition := func(externalID, ownership string, unavailable bool) string {
				return egtest.Insert(t, testDB, egtest.Game{
					UserID: userID, Storefront: "playstation-store", ExternalID: externalID, Title: "Ghost of Tsushima",
					ResolvedIGDBID: 900, OwnershipStatus: ownership, Unavailable: unavailable, Platforms: []string{"playstation-5"},
				})
			}
			owned := edition("PPSA03208_00", "owned", tc.ownedGone)
			plus := edition("PPSA05031_00", tc.plusOwnership, false)
			order := []string{plus, owned}
			if tc.firstOwned {
				order = []string{owned, plus}
			}

			var last LibraryWrite
			for _, id := range order {
				w, err := WriteToLibrary(ctx, testDB, userID, id)
				if err != nil {
					t.Fatalf("WriteToLibrary(%s): %v", id, err)
				}
				last = w
			}
			var got string
			if err := testDB.NewRaw(`SELECT ugp.ownership_status FROM user_game_platforms ugp
				JOIN user_games ug ON ug.id = ugp.user_game_id
				WHERE ug.user_id = ? AND ug.game_id = 900 AND ugp.platform = 'playstation-5'`, userID).Scan(ctx, &got); err != nil {
				t.Fatalf("read copy: %v", err)
			}
			if got != tc.wantOwnership {
				t.Errorf("copy ownership = %q, want %q", got, tc.wantOwnership)
			}
			for _, pc := range last.Result.PlatformChanges {
				if pc.OwnershipChanged && tc.wantOwnership == "owned" {
					t.Errorf("second write changed the ownership: %+v", pc)
				}
			}
		})
	}
}
