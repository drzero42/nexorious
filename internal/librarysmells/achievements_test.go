package librarysmells

import (
	"context"
	"testing"
)

const achievementsCheckID = "achievements-complete-not-dominated"

// seedCopyWithAchievements gives a user game a Copy from storefront with the
// given achievement counts; nil for a count the Copy doesn't have.
func seedCopyWithAchievements(t *testing.T, ugID, storefront string, unlocked, total any) {
	t.Helper()
	id := seedPlatform(t, ugID, "pc-windows", storefront)
	if _, err := testDB.NewRaw(
		`UPDATE user_game_platforms SET achievements_unlocked = ?, achievements_total = ? WHERE id = ?`,
		unlocked, total, id).Exec(context.Background()); err != nil {
		t.Fatalf("seed achievements: %v", err)
	}
}

func achievementsCheck(t *testing.T) Check {
	t.Helper()
	check, ok := Lookup(achievementsCheckID)
	if !ok {
		t.Fatalf("%s is not in the registry", achievementsCheckID)
	}
	return check
}

func TestAchievementsCompleteFlagsByPlayStatus(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)

	want := map[string]bool{
		"not_started": true, "in_progress": true, "completed": true, "mastered": true, "shelved": true,
		"dominated": false, "dropped": false, "not_interested": false, "replay": false,
	}
	ids := make(map[string]string, len(want))
	gameID := int32(1)
	for status := range want {
		ug := seedUserGame(t, userID, gameID)
		setStatus(t, ug, status)
		seedCopyWithAchievements(t, ug, "steam", 40, 40)
		ids[status] = ug
		gameID++
	}

	items, err := achievementsCheck(t).Detect(context.Background(), testDB, userID)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	got := flaggedIDSet(items)
	for status, flagged := range want {
		if got[ids[status]] != flagged {
			t.Errorf("%s at 100%%: flagged = %v, want %v", status, got[ids[status]], flagged)
		}
	}
	for _, it := range items {
		if it.SuggestedStatus == nil || *it.SuggestedStatus != "dominated" {
			t.Errorf("suggested status = %v, want dominated", it.SuggestedStatus)
		}
	}
}

func TestAchievementsCompleteFlagsByCounts(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)

	oneMissing := seedUserGame(t, userID, 1)
	seedCopyWithAchievements(t, oneMissing, "steam", 39, 40)
	noCounts := seedUserGame(t, userID, 2)
	seedCopyWithAchievements(t, noCounts, "steam", nil, nil)
	zeroTotal := seedUserGame(t, userID, 3)
	seedCopyWithAchievements(t, zeroTotal, "steam", 0, 0)
	ignored := seedUserGame(t, userID, 4)
	seedCopyWithAchievements(t, ignored, "steam", 40, 40)
	ignore(t, userID, ignored, achievementsCheckID)
	twoCopies := seedUserGame(t, userID, 5)
	seedCopyWithAchievements(t, twoCopies, "steam", 40, 40)
	seedCopyWithAchievements(t, twoCopies, "epic-games-store", 3, 50)

	items, err := achievementsCheck(t).Detect(context.Background(), testDB, userID)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if len(items) != 1 || items[0].UserGameID != twoCopies {
		t.Errorf("flagged %+v, want only the game with one Copy at 100%% (%s), once", items, twoCopies)
	}
}

func TestApplyAchievementsComplete(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := seedUser(t)

	flagged := seedUserGame(t, userID, 1)
	seedCopyWithAchievements(t, flagged, "steam", 40, 40)
	// Requested by a stale client: the user has Dropped it since.
	dropped := seedUserGame(t, userID, 2)
	setStatus(t, dropped, "dropped")
	seedCopyWithAchievements(t, dropped, "steam", 40, 40)
	if _, err := testDB.NewRaw(
		`INSERT INTO pools (id, user_id, name, position) VALUES ('p1', ?, 'P', 0)`, userID).Exec(ctx); err != nil {
		t.Fatalf("seed pool: %v", err)
	}
	if _, err := testDB.NewRaw(
		`INSERT INTO pool_games (id, pool_id, user_game_id) VALUES ('pg1', 'p1', ?)`, flagged).Exec(ctx); err != nil {
		t.Fatalf("seed pool game: %v", err)
	}

	check := achievementsCheck(t)
	if check.Apply == nil {
		t.Fatal("the check must be auto-fixable")
	}
	applied, skipped, err := check.Apply(ctx, testDB, userID, []string{flagged, dropped})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if applied != 1 || skipped != 1 {
		t.Errorf("applied=%d skipped=%d, want 1 and 1", applied, skipped)
	}
	if got := playStatusOf(t, flagged); got != "dominated" {
		t.Errorf("flagged game's status = %q, want dominated", got)
	}
	if got := playStatusOf(t, dropped); got != "dropped" {
		t.Errorf("dropped game's status = %q, want it unchanged", got)
	}
	var inPools int
	if err := testDB.NewRaw(`SELECT count(*) FROM pool_games WHERE user_game_id = ?`, flagged).Scan(ctx, &inPools); err != nil {
		t.Fatal(err)
	}
	if inPools != 0 {
		t.Errorf("a Dominated game must leave its pools, still in %d", inPools)
	}
}
