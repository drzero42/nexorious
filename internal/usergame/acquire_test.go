package usergame

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
)

func i32ptr(i int32) *int32 { return &i }

func strptr(s string) *string { return &s }

func psptr(s enum.PlayStatus) *enum.PlayStatus { return &s }
func fptr(f float64) *float64                  { return &f }

// fetchStatus / fetchWishlist / countPlatforms small helpers
func fetchUG(t *testing.T, id string) models.UserGame {
	t.Helper()
	var ug models.UserGame
	if err := testDB.NewSelect().Model(&ug).Where("id = ?", id).Scan(context.Background()); err != nil {
		t.Fatalf("fetch ug: %v", err)
	}
	return ug
}

// Acquiring a platform promotes the game: new playtime moves a not-started
// game to in progress, a status the user set is never overwritten, and a
// wishlisted game becomes owned. Sync and import both acquire through here.
// Only playtime that went up promotes: a re-sync with unchanged hours keeps a
// Not Started the user chose (#2051). Not Interested is promoted the same way:
// playtime that rises means the user started playing it after all (#2020).
func TestAcquire_PromotionRules(t *testing.T) {
	type existing struct {
		playStatus string
		wishlisted bool
		steamHours *float64 // non-nil: the game already has a steam Copy with these hours
	}
	cases := []struct {
		name         string
		existing     *existing // nil: the user does not have the game yet
		hours        *float64
		wantStatus   string
		wantWishlist bool
	}{
		{name: "new game with hours", hours: fptr(10), wantStatus: "in_progress"},
		{name: "new game without hours", wantStatus: "not_started"},
		{name: "existing not started, promoted by hours", existing: &existing{playStatus: "not_started"}, hours: fptr(5), wantStatus: "in_progress"},
		{name: "user-set status never overwritten", existing: &existing{playStatus: "completed"}, hours: fptr(50), wantStatus: "completed"},
		{name: "re-sync with unchanged hours keeps not started", existing: &existing{playStatus: "not_started", steamHours: fptr(5)}, hours: fptr(5), wantStatus: "not_started"},
		{name: "re-sync with lower hours keeps not started", existing: &existing{playStatus: "not_started", steamHours: fptr(5)}, hours: fptr(3), wantStatus: "not_started"},
		{name: "re-sync with more hours promotes", existing: &existing{playStatus: "not_started", steamHours: fptr(5)}, hours: fptr(6), wantStatus: "in_progress"},
		{name: "re-sync with more hours promotes not interested", existing: &existing{playStatus: "not_interested", steamHours: fptr(5)}, hours: fptr(6), wantStatus: "in_progress"},
		{name: "re-sync with unchanged hours keeps not interested", existing: &existing{playStatus: "not_interested", steamHours: fptr(5)}, hours: fptr(5), wantStatus: "not_interested"},
		{name: "wishlisted game promoted to owned", existing: &existing{playStatus: "not_started", wishlisted: true}, wantStatus: "not_started"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			u := seedUser(t)
			seedGame(t, 100, "Celeste")
			if tc.existing != nil {
				var ugID string
				if err := testDB.NewRaw(`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, play_status, created_at, updated_at)
					VALUES (gen_random_uuid(), ?, 100, ?, ?, now(), now()) RETURNING id`, u, tc.existing.wishlisted, tc.existing.playStatus).Scan(ctx, &ugID); err != nil {
					t.Fatal(err)
				}
				if tc.existing.steamHours != nil {
					if _, err := testDB.NewRaw(`INSERT INTO user_game_platforms (id, user_game_id, platform, storefront, hours_played)
						VALUES (gen_random_uuid(), ?, 'pc-windows', 'steam', ?)`, ugID, *tc.existing.steamHours).Exec(ctx); err != nil {
						t.Fatal(err)
					}
				}
			}

			res, err := Acquire(ctx, testDB, AcquireParams{
				UserID: u, GameID: 100, Mode: ModeUpsert,
				Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: tc.hours}},
			})
			if err != nil {
				t.Fatalf("acquire: %v", err)
			}
			ug := fetchUG(t, res.UserGameID)
			if ug.PlayStatus == nil || string(*ug.PlayStatus) != tc.wantStatus {
				t.Errorf("play_status = %v, want %s", ug.PlayStatus, tc.wantStatus)
			}
			if ug.IsWishlisted != tc.wantWishlist {
				t.Errorf("is_wishlisted = %v, want %v", ug.IsWishlisted, tc.wantWishlist)
			}
		})
	}
}

// #1696: Acquire validates the play status itself, so no caller can store one
// outside enum.PlayStatus (an empty play status used to be stored as an empty string).
func TestAcquire_RejectsInvalidPlayStatus(t *testing.T) {
	for _, ps := range []enum.PlayStatus{"", "playing"} {
		truncateAllTables(t)
		u := seedUser(t)
		seedGame(t, 100, "Celeste")
		_, err := Acquire(context.Background(), testDB, AcquireParams{
			UserID: u, GameID: 100, Mode: ModeCreate, PlayStatus: psptr(ps),
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("play_status %q: expected ErrValidation, got %v", ps, err)
		}
		var n int
		if err := testDB.NewSelect().Table("user_games").ColumnExpr("count(*)").Where("user_id = ?", u).Scan(context.Background(), &n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("play_status %q: expected no user_games row, got %d", ps, n)
		}
	}
}

func TestAcquire_ModeCreateConflictsOnExisting(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedUserGame(t, u, 200)
	_, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 200, Mode: ModeCreate})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestAcquire_UpsertIsIdempotent(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 300, "Hades")
	p := AcquireParams{UserID: u, GameID: 300, Mode: ModeUpsert,
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: fptr(5)}}}
	r1, err := Acquire(context.Background(), testDB, p)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := Acquire(context.Background(), testDB, p)
	if err != nil {
		t.Fatal(err)
	}
	if r1.UserGameID != r2.UserGameID {
		t.Error("upsert should return the same user_game")
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM user_game_platforms WHERE user_game_id = ?`, r1.UserGameID).Scan(context.Background(), &n); err != nil {
		t.Fatalf("count platforms: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1 platform after idempotent re-acquire, got %d", n)
	}
}

func TestAcquire_SyncFromSourcePersistedCorrectly(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 500, "Hollow Knight")
	seedGame(t, 501, "Disco Elysium")

	// Platform acquired with SyncFromSource=true (sync path) should persist true.
	resSync, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 500, Mode: ModeUpsert,
		Platforms: []PlatformInput{{
			Platform: strptr("pc-windows"), Storefront: strptr("steam"),
			HoursPlayed: fptr(2), SyncFromSource: true,
		}},
	})
	if err != nil {
		t.Fatalf("sync acquire: %v", err)
	}
	var syncFlag bool
	if err := testDB.NewRaw(
		`SELECT sync_from_source FROM user_game_platforms WHERE user_game_id = ?`,
		resSync.UserGameID,
	).Scan(context.Background(), &syncFlag); err != nil {
		t.Fatalf("fetch sync_from_source: %v", err)
	}
	if !syncFlag {
		t.Error("sync_from_source should be true for sync-acquired platform")
	}

	// Platform acquired without SyncFromSource (REST/import path) should persist false.
	resREST, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 501, Mode: ModeCreate,
		Platforms: []PlatformInput{{
			Platform: strptr("pc-windows"), Storefront: strptr("steam"),
			HoursPlayed: fptr(1),
		}},
	})
	if err != nil {
		t.Fatalf("rest acquire: %v", err)
	}
	var restFlag bool
	if err := testDB.NewRaw(
		`SELECT sync_from_source FROM user_game_platforms WHERE user_game_id = ?`,
		resREST.UserGameID,
	).Scan(context.Background(), &restFlag); err != nil {
		t.Fatalf("fetch sync_from_source (rest): %v", err)
	}
	if restFlag {
		t.Error("sync_from_source should be false for REST/import-acquired platform")
	}
}

func TestAcquire_NilHoursPlayedPersistsNull(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 600, "Celeste")
	res, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 600, Mode: ModeUpsert,
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: nil}},
	})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	var hp sql.NullFloat64
	if err := testDB.NewRaw(
		`SELECT hours_played FROM user_game_platforms WHERE user_game_id = ?`, res.UserGameID,
	).Scan(context.Background(), &hp); err != nil {
		t.Fatalf("scan hours_played: %v", err)
	}
	if hp.Valid {
		t.Errorf("expected NULL hours_played, got %v", hp.Float64)
	}
}

func TestAddPlatform_ConflictOnDuplicate(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	ugID := seedUserGame(t, u, 500)
	in := PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("steam")}
	if _, err := AddPlatform(context.Background(), testDB, AddPlatformParams{UserID: u, UserGameID: ugID, Platform: in}); err != nil {
		t.Fatal(err)
	}
	_, err := AddPlatform(context.Background(), testDB, AddPlatformParams{UserID: u, UserGameID: ugID, Platform: in})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestAddPlatform_NotFoundForOtherUser(t *testing.T) {
	truncateAllTables(t)
	owner := seedUser(t)
	other := seedUser(t)
	ugID := seedUserGame(t, owner, 501)
	_, err := AddPlatform(context.Background(), testDB, AddPlatformParams{UserID: other, UserGameID: ugID, Platform: PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("gog")}})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestMoveToLibrary_RequiresWishlisted(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	ugID := seedUserGame(t, u, 502) // not wishlisted
	_, err := MoveToLibrary(context.Background(), testDB, MoveParams{UserID: u, UserGameID: ugID, Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam")}}})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation, got %v", err)
	}
}

func TestAcquire_MergeKeepsMaxHoursAndUpgradesOwnership(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 400, "Tunic")
	_, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 400, Mode: ModeUpsert,
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: fptr(10), OwnershipStatus: new(enum.OwnershipSubscription)}}})
	if err != nil {
		t.Fatal(err)
	}
	// Re-acquire with lower hours, higher ownership.
	res, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 400, Mode: ModeUpsert,
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: fptr(2), OwnershipStatus: new(enum.OwnershipOwned)}}})
	if err != nil {
		t.Fatal(err)
	}
	var hours float64
	var owner string
	if err := testDB.NewRaw(`SELECT hours_played, ownership_status FROM user_game_platforms WHERE user_game_id = ?`, res.UserGameID).Scan(context.Background(), &hours, &owner); err != nil {
		t.Fatalf("fetch platform: %v", err)
	}
	if hours != 10 {
		t.Errorf("expected max hours 10, got %v", hours)
	}
	if owner != "owned" {
		t.Errorf("expected ownership upgraded to owned, got %v", owner)
	}
	if len(res.PlatformChanges) != 1 || !res.PlatformChanges[0].OwnershipChanged {
		t.Errorf("expected OwnershipChanged change, got %+v", res.PlatformChanges)
	}
}

// A sync is believed when it reports a subscription over a stored owned:
// a storefront cannot add a subscription copy of a paid-for game (#2099,
// ADR 0018). It is believed when it reports no_longer_owned over a stored
// owned or subscription: a lapsed subscription title (#2103, ADR 0020). A
// borrowed or rented is never lowered, and an import never lowers.
func TestAcquire_SyncLowers(t *testing.T) {
	cases := []struct {
		name   string
		stored enum.OwnershipStatus
		in     enum.OwnershipStatus
		sync   bool
		want   enum.OwnershipStatus
		change bool
	}{
		{"sync lowers owned to subscription", enum.OwnershipOwned, enum.OwnershipSubscription, true, enum.OwnershipSubscription, true},
		{"sync keeps borrowed", enum.OwnershipBorrowed, enum.OwnershipSubscription, true, enum.OwnershipBorrowed, false},
		{"sync keeps rented", enum.OwnershipRented, enum.OwnershipSubscription, true, enum.OwnershipRented, false},
		{"sync raises no longer owned to subscription", enum.OwnershipNoLongerOwned, enum.OwnershipSubscription, true, enum.OwnershipSubscription, true},
		{"sync raises subscription to owned", enum.OwnershipSubscription, enum.OwnershipOwned, true, enum.OwnershipOwned, true},
		{"import keeps owned", enum.OwnershipOwned, enum.OwnershipSubscription, false, enum.OwnershipOwned, false},
		{"sync lowers subscription to no longer owned", enum.OwnershipSubscription, enum.OwnershipNoLongerOwned, true, enum.OwnershipNoLongerOwned, true},
		{"sync lowers owned to no longer owned", enum.OwnershipOwned, enum.OwnershipNoLongerOwned, true, enum.OwnershipNoLongerOwned, true},
		{"sync keeps borrowed over no longer owned", enum.OwnershipBorrowed, enum.OwnershipNoLongerOwned, true, enum.OwnershipBorrowed, false},
		{"sync keeps rented over no longer owned", enum.OwnershipRented, enum.OwnershipNoLongerOwned, true, enum.OwnershipRented, false},
		{"import keeps owned over no longer owned", enum.OwnershipOwned, enum.OwnershipNoLongerOwned, false, enum.OwnershipOwned, false},
		{"import keeps subscription over no longer owned", enum.OwnershipSubscription, enum.OwnershipNoLongerOwned, false, enum.OwnershipSubscription, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			u := seedUser(t)
			seedGame(t, 402, "Returnal")
			plat := PlatformInput{Platform: strptr("playstation-5"), Storefront: strptr("playstation-store"), OwnershipStatus: new(tc.stored)}
			res, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 402, Mode: ModeUpsert, Platforms: []PlatformInput{plat}})
			if err != nil {
				t.Fatal(err)
			}

			plat.OwnershipStatus = new(tc.in)
			plat.SyncFromSource = tc.sync
			res, err = Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 402, Mode: ModeUpsert, Platforms: []PlatformInput{plat}})
			if err != nil {
				t.Fatal(err)
			}
			var owner string
			if err := testDB.NewRaw(`SELECT ownership_status FROM user_game_platforms WHERE user_game_id = ?`, res.UserGameID).Scan(context.Background(), &owner); err != nil {
				t.Fatalf("fetch platform: %v", err)
			}
			if owner != string(tc.want) {
				t.Errorf("ownership = %q, want %q", owner, tc.want)
			}
			if len(res.PlatformChanges) != 1 {
				t.Fatalf("expected 1 platform change, got %+v", res.PlatformChanges)
			}
			ch := res.PlatformChanges[0]
			if ch.OwnershipChanged != tc.change {
				t.Errorf("OwnershipChanged = %v, want %v", ch.OwnershipChanged, tc.change)
			}
			if tc.change && (ch.OldOwnership == nil || *ch.OldOwnership != tc.stored || ch.NewOwnership == nil || *ch.NewOwnership != tc.want) {
				t.Errorf("change = %+v, want %s → %s", ch, tc.stored, tc.want)
			}
		})
	}
}

// A NULL ownership_status (the column is nullable) ranks below every status,
// so merging any status over it is an upgrade with no old status.
func TestAcquire_MergeUpgradesNullOwnership(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 401, "Outer Wilds")
	plat := PlatformInput{Platform: strptr("pc-windows"), Storefront: strptr("steam")}
	res, err := Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 401, Mode: ModeUpsert, Platforms: []PlatformInput{plat}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.NewRaw(`UPDATE user_game_platforms SET ownership_status = NULL WHERE user_game_id = ?`, res.UserGameID).Exec(context.Background()); err != nil {
		t.Fatalf("null ownership: %v", err)
	}

	plat.OwnershipStatus = new(enum.OwnershipSubscription)
	res, err = Acquire(context.Background(), testDB, AcquireParams{UserID: u, GameID: 401, Mode: ModeUpsert, Platforms: []PlatformInput{plat}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.PlatformChanges) != 1 {
		t.Fatalf("expected 1 platform change, got %+v", res.PlatformChanges)
	}
	ch := res.PlatformChanges[0]
	if !ch.OwnershipChanged || ch.OldOwnership != nil || ch.NewOwnership == nil || *ch.NewOwnership != enum.OwnershipSubscription {
		t.Errorf("expected upgrade from NULL to subscription, got %+v", ch)
	}
	var owner string
	if err := testDB.NewRaw(`SELECT ownership_status FROM user_game_platforms WHERE user_game_id = ?`, res.UserGameID).Scan(context.Background(), &owner); err != nil {
		t.Fatalf("fetch platform: %v", err)
	}
	if owner != string(enum.OwnershipSubscription) {
		t.Errorf("expected ownership subscription, got %q", owner)
	}
}

func TestAcquire_PersistsAndRefreshesAchievements(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 700, "Hades II")

	two, one := 2, 1
	res, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 700, Mode: ModeUpsert,
		Platforms: []PlatformInput{{
			Platform: strptr("pc-windows"), Storefront: strptr("steam"),
			HoursPlayed: fptr(3), SyncFromSource: true,
			AchievementsUnlocked: &one, AchievementsTotal: &two,
		}},
	})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}

	var gotUnlocked, gotTotal *int
	if err := testDB.NewRaw(
		`SELECT achievements_unlocked, achievements_total FROM user_game_platforms WHERE user_game_id = ?`,
		res.UserGameID,
	).Scan(context.Background(), &gotUnlocked, &gotTotal); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if gotUnlocked == nil || *gotUnlocked != 1 || gotTotal == nil || *gotTotal != 2 {
		t.Fatalf("after insert: got %v/%v, want 1/2", gotUnlocked, gotTotal)
	}

	// Re-sync with nil achievements (success=false this round) must preserve counts.
	if _, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 700, Mode: ModeUpsert,
		Platforms: []PlatformInput{{
			Platform: strptr("pc-windows"), Storefront: strptr("steam"),
			HoursPlayed: fptr(4), SyncFromSource: true,
			AchievementsUnlocked: nil, AchievementsTotal: nil,
		}},
	}); err != nil {
		t.Fatalf("re-acquire: %v", err)
	}
	if err := testDB.NewRaw(
		`SELECT achievements_unlocked, achievements_total FROM user_game_platforms WHERE user_game_id = ?`,
		res.UserGameID,
	).Scan(context.Background(), &gotUnlocked, &gotTotal); err != nil {
		t.Fatalf("scan after re-acquire: %v", err)
	}
	if gotUnlocked == nil || *gotUnlocked != 1 || gotTotal == nil || *gotTotal != 2 {
		t.Fatalf("after nil re-sync: got %v/%v, want preserved 1/2", gotUnlocked, gotTotal)
	}
}

// ModeImport persists the caller-supplied meta and timestamps on a fresh insert,
// then on a re-acquire (conflict) leaves the existing row — meta AND updated_at —
// fully intact while still merging the new platform. This is the invariant the
// import workers rely on now that row-creation routes through Acquire (#1068).
func TestAcquire_ModeImportPersistsMetaAndPreservesOnConflict(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 500, "Outer Wilds")

	created := time.Date(2023, 1, 15, 10, 0, 0, 0, time.UTC)
	updated := time.Date(2023, 6, 20, 12, 0, 0, 0, time.UTC)

	// Fresh insert: meta + timestamps land on the new row.
	r1, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 500, Mode: ModeImport,
		PlayStatus: psptr(enum.PlayStatusCompleted), PersonalRating: i32ptr(5),
		IsLoved: true, PersonalNotes: strptr("masterpiece"),
		CreatedAt: &created, UpdatedAt: &updated,
	})
	if err != nil {
		t.Fatalf("import create: %v", err)
	}
	if !r1.Created {
		t.Fatal("expected Created=true on fresh insert")
	}
	ug := fetchUG(t, r1.UserGameID)
	if ug.PlayStatus == nil || *ug.PlayStatus != "completed" {
		t.Errorf("play_status = %v, want completed", ug.PlayStatus)
	}
	if ug.PersonalRating == nil || *ug.PersonalRating != 5 || !ug.IsLoved ||
		ug.PersonalNotes == nil || *ug.PersonalNotes != "masterpiece" {
		t.Errorf("meta not persisted: %+v", ug)
	}
	if !ug.CreatedAt.Equal(created) || !ug.UpdatedAt.Equal(updated) {
		t.Errorf("timestamps = (%v, %v), want (%v, %v)", ug.CreatedAt, ug.UpdatedAt, created, updated)
	}

	// Re-acquire (conflict): existing meta + updated_at preserved; platform merged.
	r2, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 500, Mode: ModeImport,
		PlayStatus: psptr(enum.PlayStatusNotStarted), PersonalRating: i32ptr(1),
		IsLoved: false, PersonalNotes: strptr("changed"),
		CreatedAt: &created, UpdatedAt: &created, // different updated_at; must be ignored
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam")}},
	})
	if err != nil {
		t.Fatalf("import merge: %v", err)
	}
	if r2.Created {
		t.Error("expected Created=false on conflict")
	}
	if r2.UserGameID != r1.UserGameID {
		t.Error("conflict should return the existing user_game id")
	}
	ug = fetchUG(t, r1.UserGameID)
	if ug.PlayStatus == nil || *ug.PlayStatus != "completed" {
		t.Errorf("play_status clobbered on merge: %v", ug.PlayStatus)
	}
	if ug.PersonalRating == nil || *ug.PersonalRating != 5 || !ug.IsLoved ||
		ug.PersonalNotes == nil || *ug.PersonalNotes != "masterpiece" {
		t.Errorf("meta clobbered on merge: %+v", ug)
	}
	if !ug.UpdatedAt.Equal(updated) {
		t.Errorf("updated_at clobbered on merge: %v, want %v", ug.UpdatedAt, updated)
	}
	var n int
	if err := testDB.NewRaw(`SELECT count(*) FROM user_game_platforms WHERE user_game_id = ?`, r1.UserGameID).Scan(context.Background(), &n); err != nil {
		t.Fatalf("count platforms: %v", err)
	}
	if n != 1 {
		t.Errorf("expected platform merged, got %d platforms", n)
	}
}

// A CSV import always names a play status (Not Started when the file has no
// status column), so a new game it imports with playtime must still be
// promoted like any first write with hours (#2051).
func TestAcquire_ImportWithHoursPromotesNewGame(t *testing.T) {
	truncateAllTables(t)
	u := seedUser(t)
	seedGame(t, 100, "Celeste")
	res, err := Acquire(context.Background(), testDB, AcquireParams{
		UserID: u, GameID: 100, Mode: ModeImport, PlayStatus: psptr(enum.PlayStatusNotStarted),
		Platforms: []PlatformInput{{Platform: strptr("pc-windows"), Storefront: strptr("steam"), HoursPlayed: fptr(10)}},
	})
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if ug := fetchUG(t, res.UserGameID); ug.PlayStatus == nil || *ug.PlayStatus != enum.PlayStatusInProgress {
		t.Errorf("play_status = %v, want in_progress", ug.PlayStatus)
	}
}
