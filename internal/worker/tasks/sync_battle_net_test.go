package tasks_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

const (
	bnetOuterWorlds = `{"gameAccounts":[{"titleId":4280907,"localizedGameName":"The Outer Worlds 2","gameAccountStatus":null}]}`
	bnetNoGames     = `{"gameAccounts":[]}`
	bnetNoClassics  = `{"classicGames":[]}`
)

// battleNetSync hands the two texts over and runs the dispatch of a Battle.net
// sync on them, as the hand-over route starts it. It returns the Job.
func battleNetSync(t *testing.T, userID, gamesAndSubs, classicGames string) string {
	t.Helper()
	ctx := context.Background()
	conns := storefront.NewConnections(testDB, testEncrypter, storefront.Clients{})
	if err := conns.HandOverBattleNet(ctx, userID, gamesAndSubs, classicGames); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	jobID := uuid.NewString()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'battle-net', 'pending', 'high', 0)`,
		jobID, userID,
	); err != nil {
		t.Fatal(err)
	}
	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: conns.AdapterFactory(), LC: newTestLC(t)}
	if err := w.Work(ctx, syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "battle-net"})); err != nil {
		t.Fatalf("Work: %v", err)
	}
	return jobID
}

func battleNetAvailable(t *testing.T, userID, externalID string) bool {
	t.Helper()
	var available bool
	if err := testDB.NewRaw(
		`SELECT is_available FROM external_games WHERE user_id = ? AND storefront = 'battle-net' AND external_id = ?`, userID, externalID,
	).Scan(context.Background(), &available); err != nil {
		t.Fatalf("read game %s: %v", externalID, err)
	}
	return available
}

// A handed-over library becomes External games on PC (Windows); a game that
// is missing when both lists were handed over is marked removed.
func TestDispatchSync_BattleNet_BothListsMarkAMissingGameRemoved(t *testing.T) {
	truncateAllTables(t)
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "battle-net", ExternalID: "17459", Title: "Diablo III", Platforms: []string{"pc-windows"}})

	jobID := battleNetSync(t, userID, bnetOuterWorlds, bnetNoClassics)

	if !battleNetAvailable(t, userID, "4280907") {
		t.Error("the handed-over game is not available")
	}
	var platform string
	if err := testDB.NewRaw(
		`SELECT egp.platform FROM external_game_platforms egp JOIN external_games eg ON eg.id = egp.external_game_id
		  WHERE eg.user_id = ? AND eg.external_id = '4280907'`, userID,
	).Scan(context.Background(), &platform); err != nil || platform != "pc-windows" {
		t.Errorf("platform = %q (%v), want pc-windows", platform, err)
	}
	if battleNetAvailable(t, userID, "17459") {
		t.Error("a game missing from both lists was not marked removed")
	}
	if removed := len(jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved)); removed != 1 {
		t.Errorf("%d removed lines, want 1", removed)
	}
	// The sync read the library, so it waits for no other sync.
	var waiting bool
	if err := testDB.NewRaw(`SELECT handed_over_library IS NOT NULL FROM user_sync_configs WHERE user_id = ? AND storefront = 'battle-net'`, userID).
		Scan(context.Background(), &waiting); err != nil || waiting {
		t.Errorf("library still waiting = %v (%v), want it cleared", waiting, err)
	}
}

// With one list missing, games are added and nothing is marked removed.
func TestDispatchSync_BattleNet_OneListMarksNothingRemoved(t *testing.T) {
	truncateAllTables(t)
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "battle-net", ExternalID: "classic:diablo ii", Title: "Diablo II", Platforms: []string{"pc-windows"}})

	jobID := battleNetSync(t, userID, bnetOuterWorlds, "")

	if !battleNetAvailable(t, userID, "4280907") {
		t.Error("the handed-over game is not available")
	}
	if !battleNetAvailable(t, userID, "classic:diablo ii") {
		t.Error("a game of the list that was not handed over was marked removed")
	}
	if removed := len(jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved)); removed != 0 {
		t.Errorf("%d removed lines, want 0", removed)
	}
}

// Empty lists handed over into a library with Battle.net games fail the sync
// and remove nothing.
func TestDispatchSync_BattleNet_EmptyListsFailAndRemoveNothing(t *testing.T) {
	truncateAllTables(t)
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "battle-net", ExternalID: "4280907", Title: "The Outer Worlds 2", Platforms: []string{"pc-windows"}})

	jobID := battleNetSync(t, userID, bnetNoGames, bnetNoClassics)

	var status string
	if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(context.Background(), &status); err != nil || status != "failed" {
		t.Errorf("job status = %q (%v), want failed", status, err)
	}
	if !battleNetAvailable(t, userID, "4280907") {
		t.Error("the game was marked removed by an empty hand-over")
	}
}
