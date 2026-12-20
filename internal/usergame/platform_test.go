package usergame

import (
	"context"
	"errors"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
)

// Editing a Copy's hours promotes a Not Started game only when the hours go
// up; lowering them or saving the same value keeps the status the user chose
// (#2051).
func TestUpdatePlatform_PromotesOnlyWhenHoursRise(t *testing.T) {
	cases := []struct {
		name       string
		stored     *float64
		newHours   float64
		wantStatus string
	}{
		{name: "from no hours to some", newHours: 4, wantStatus: "in_progress"},
		{name: "higher", stored: fptr(5), newHours: 6, wantStatus: "in_progress"},
		{name: "equal", stored: fptr(5), newHours: 5, wantStatus: "not_started"},
		{name: "lower", stored: fptr(5), newHours: 2, wantStatus: "not_started"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			u := seedUser(t)
			ugID := seedUserGame(t, u, 600) // play_status defaults not_started
			var pid string
			if err := testDB.NewRaw(`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, hours_played)
				VALUES (gen_random_uuid(), ?, 'pc-windows', 'steam', ?) RETURNING id`, ugID, tc.stored).Scan(ctx, &pid); err != nil {
				t.Fatal(err)
			}
			if err := UpdatePlatform(ctx, testDB, UpdatePlatformParams{UserID: u, UserGameID: ugID, PlatformID: pid, Fields: PlatformInput{HoursPlayed: fptr(tc.newHours)}}); err != nil {
				t.Fatal(err)
			}
			if ug := fetchUG(t, ugID); ug.PlayStatus == nil || string(*ug.PlayStatus) != tc.wantStatus {
				t.Errorf("play_status = %v, want %s", ug.PlayStatus, tc.wantStatus)
			}
		})
	}
}

// Adding a Copy promotes a Not Started game only when the new Copy brings
// playtime; a Copy without hours keeps the status the user chose even when
// another Copy has hours (#2051).
func TestAddPlatform_PromotesOnlyWithNewHours(t *testing.T) {
	cases := []struct {
		name       string
		hours      *float64
		wantStatus string
	}{
		{name: "copy with hours", hours: fptr(1), wantStatus: "in_progress"},
		{name: "copy without hours", wantStatus: "not_started"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			u := seedUser(t)
			ugID := seedUserGame(t, u, 602)
			if _, err := testDB.NewRaw(`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, hours_played)
				VALUES (gen_random_uuid(), ?, 'pc-windows', 'steam', 5)`, ugID).Exec(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := AddPlatform(ctx, testDB, AddPlatformParams{UserID: u, UserGameID: ugID,
				Platform: PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("gog"), HoursPlayed: tc.hours}}); err != nil {
				t.Fatal(err)
			}
			if ug := fetchUG(t, ugID); ug.PlayStatus == nil || string(*ug.PlayStatus) != tc.wantStatus {
				t.Errorf("play_status = %v, want %s", ug.PlayStatus, tc.wantStatus)
			}
		})
	}
}

func TestRemovePlatform_NotFound(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	ugID := seedUserGame(t, u, 601)
	if err := RemovePlatform(context.Background(), testDB, RemovePlatformParams{UserID: u, UserGameID: ugID, PlatformID: "00000000-0000-0000-0000-000000000000"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRemoveStorefrontPlatforms_ScopedToUserAndStorefront(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	other := seedUser(t)
	ugID := seedUserGame(t, u, 610)
	otherUG := seedUserGame(t, other, 611)

	insert := func(id, ug string, storefront *string) {
		t.Helper()
		if _, err := testDB.NewRaw(
			`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront) VALUES (?, ?, 'pc-windows', ?)`,
			id, ug, storefront,
		).Exec(ctx); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	insert("ugp-steam", ugID, strptr("steam"))
	insert("ugp-gog", ugID, strptr("gog"))
	insert("ugp-none", ugID, nil)
	insert("ugp-other-steam", otherUG, strptr("steam"))

	if err := RemoveStorefrontPlatforms(ctx, testDB, u, "steam"); err != nil {
		t.Fatal(err)
	}

	var left []string
	if err := testDB.NewRaw(`SELECT id FROM user_game_platforms ORDER BY id`).Scan(ctx, &left); err != nil {
		t.Fatal(err)
	}
	want := []string{"ugp-gog", "ugp-none", "ugp-other-steam"}
	if len(left) != len(want) {
		t.Fatalf("remaining rows = %v, want %v", left, want)
	}
	for i := range want {
		if left[i] != want[i] {
			t.Fatalf("remaining rows = %v, want %v", left, want)
		}
	}
}

// TestUpdatePlatform_EmptyValues pins the empty-string rules (#1501): an empty
// platform, storefront or ownership status is "not provided" and leaves the
// column unchanged; only ClearStorefront clears the storefront. Writing an
// empty string would violate the foreign keys and surface as a 500.
func TestUpdatePlatform_EmptyValues(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	u := seedUser(t)
	ugID := seedUserGame(t, u, 620)
	if _, err := AddPlatform(ctx, testDB, AddPlatformParams{UserID: u, UserGameID: ugID, Platform: PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("steam")}}); err != nil {
		t.Fatal(err)
	}
	var pid string
	if err := testDB.NewRaw(`SELECT id FROM user_game_platforms WHERE user_game_id = ?`, ugID).Scan(ctx, &pid); err != nil {
		t.Fatal(err)
	}

	type platformRow struct {
		Platform        string  `bun:"platform"`
		Storefront      *string `bun:"storefront"`
		OwnershipStatus string  `bun:"ownership_status"`
	}
	load := func() platformRow {
		t.Helper()
		var row platformRow
		if err := testDB.NewRaw(`SELECT platform, storefront, ownership_status FROM user_game_platforms WHERE id = ?`, pid).Scan(ctx, &row); err != nil {
			t.Fatal(err)
		}
		return row
	}

	empty := enum.OwnershipStatus("")
	if err := UpdatePlatform(ctx, testDB, UpdatePlatformParams{UserID: u, UserGameID: ugID, PlatformID: pid, Fields: PlatformInput{
		Platform:        strptr(""),
		Storefront:      strptr(""),
		OwnershipStatus: &empty,
	}}); err != nil {
		t.Fatalf("UpdatePlatform with empty values: %v", err)
	}
	row := load()
	if row.Platform != "pc-windows" {
		t.Errorf("platform = %q, want unchanged pc-windows", row.Platform)
	}
	if row.Storefront == nil || *row.Storefront != "steam" {
		t.Errorf("storefront = %v, want unchanged steam", row.Storefront)
	}
	if row.OwnershipStatus != string(enum.OwnershipOwned) {
		t.Errorf("ownership_status = %q, want unchanged %q", row.OwnershipStatus, enum.OwnershipOwned)
	}

	if err := UpdatePlatform(ctx, testDB, UpdatePlatformParams{UserID: u, UserGameID: ugID, PlatformID: pid, Fields: PlatformInput{
		ClearStorefront: true,
	}}); err != nil {
		t.Fatalf("UpdatePlatform with ClearStorefront: %v", err)
	}
	if row := load(); row.Storefront != nil {
		t.Errorf("storefront = %q, want NULL", *row.Storefront)
	}
}
