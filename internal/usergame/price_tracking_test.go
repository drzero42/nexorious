package usergame

import (
	"context"
	"testing"

	"github.com/uptrace/bun"
)

// TestLeavingTheWishlistEndsPriceTracking: acquiring or removing a game drops
// its Price target, Listings and what the user chose for it, whichever way
// it leaves, and the choices also when it is not tracked.
func TestLeavingTheWishlistEndsPriceTracking(t *testing.T) {
	ctx := context.Background()
	pc, steam := "pc-windows", "steam"
	platform := PlatformInput{Platform: &pc, Storefront: &steam}
	ways := map[string]func(userID, ugID string) error{
		"synced or added": func(userID, _ string) error {
			_, err := Acquire(ctx, testDB, AcquireParams{UserID: userID, GameID: 1, Mode: ModeUpsert, Platforms: []PlatformInput{platform}})
			return err
		},
		"platform added": func(userID, ugID string) error {
			_, err := AddPlatform(ctx, testDB, AddPlatformParams{UserID: userID, UserGameID: ugID, Platform: platform})
			return err
		},
		"moved to the library": func(userID, ugID string) error {
			_, err := MoveToLibrary(ctx, testDB, MoveParams{UserID: userID, UserGameID: ugID, Platforms: []PlatformInput{platform}})
			return err
		},
		"library health fix": func(userID, ugID string) error {
			addPlatformRow(t, ugID, pc, steam)
			_, err := ClearWishlist(ctx, testDB, userID, []string{ugID})
			return err
		},
		"removed": func(userID, ugID string) error {
			return Delete(ctx, testDB, DeleteParams{UserID: userID, UserGameID: ugID})
		},
	}
	for name, leave := range ways {
		t.Run(name+", untracked", func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			ugID, stays := seedUserGame(t, userID, 1), seedUserGame(t, userID, 2)
			for _, id := range []string{ugID, stays} {
				setWishlisted(t, id, true)
				choose(t, id)
			}
			if err := leave(userID, ugID); err != nil {
				t.Fatalf("leave: %v", err)
			}
			for _, table := range []string{"price_wanted_platforms", "price_wanted_storefronts"} {
				var chosen []string
				if err := testDB.NewRaw(`SELECT user_game_id FROM ?`, bun.Ident(table)).Scan(ctx, &chosen); err != nil {
					t.Fatalf("read %s: %v", table, err)
				}
				if len(chosen) != 1 || chosen[0] != stays {
					t.Errorf("%s of %v, want only the game that stays (%s)", table, chosen, stays)
				}
			}
		})
		t.Run(name, func(t *testing.T) {
			truncateAllTables(t)
			userID, other := seedUser(t), seedUser(t)
			ugID, stays := seedUserGame(t, userID, 1), seedUserGame(t, userID, 2)
			theirs := seedUserGame(t, other, 1)
			for _, id := range []string{ugID, stays, theirs} {
				setWishlisted(t, id, true)
				track(t, id)
			}
			if err := leave(userID, ugID); err != nil {
				t.Fatalf("leave: %v", err)
			}
			var tracked, listed []string
			for query, out := range map[string]*[]string{
				`SELECT user_game_id FROM price_targets WHERE user_game_id IN (?)`:  &tracked,
				`SELECT user_game_id FROM price_listings WHERE user_game_id IN (?)`: &listed,
			} {
				if err := testDB.NewRaw(query, bun.List([]string{ugID, stays, theirs})).Scan(ctx, out); err != nil {
					t.Fatalf("read tracking: %v", err)
				}
			}
			if len(tracked) != 2 || len(listed) != 2 {
				t.Errorf("tracked %v, listed %v, want only the two games that stay (%s, %s)", tracked, listed, stays, theirs)
			}
		})
	}
}

// choose chooses the Platform a user game is wanted on and the Storefront it is
// wanted from.
func choose(t *testing.T, ugID string) {
	t.Helper()
	for _, query := range []string{
		`INSERT INTO price_wanted_platforms (user_game_id, platform) VALUES (?, 'nintendo-switch')`,
		`INSERT INTO price_wanted_storefronts (user_game_id, storefront) VALUES (?, 'steam')`,
	} {
		if _, err := testDB.NewRaw(query, ugID).Exec(context.Background()); err != nil {
			t.Fatalf("choose: %v", err)
		}
	}
}

// track gives a user game a Price target and a Listing.
func track(t *testing.T, ugID string) {
	t.Helper()
	for _, query := range []string{
		`INSERT INTO price_targets (user_game_id, min_discount) VALUES (?, 50)`,
		`INSERT INTO price_listings (id, user_game_id, seller, product_id, title, url)
		 VALUES (gen_random_uuid()::text, ?, 'steam', '1', 'G', 'https://store.example/1')`,
	} {
		if _, err := testDB.NewRaw(query, ugID).Exec(context.Background()); err != nil {
			t.Fatalf("track: %v", err)
		}
	}
}
