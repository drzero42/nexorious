package tasks_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
	"github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// TestDispatchSync_SteamPartialOwnedGames_FailsWithoutRemovingGames runs a
// Steam reply whose game_count is higher than the number of games it lists
// through the real Steam adapter and the sync worker. Read as the full library,
// that reply would let the removal sweep mark the unlisted game removed; the
// empty-fetch guard (#1324) does not catch it because the fetch is not empty.
// The job must fail with a hint about the Game details setting, both games must
// stay available with no "removed" change recorded, and the credentials flag
// must stay clear (#1310).
func TestDispatchSync_SteamPartialOwnedGames_FailsWithoutRemovingGames(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := uuid.NewString()
	jobID := uuid.NewString()
	insertTestUser(t, testDB, userID)

	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'steam', 'pending', 'low', 0)`,
		jobID, userID,
	); err != nil {
		t.Fatalf("insert job: %v", err)
	}
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (?, ?, 'steam', 'daily')`,
		uuid.NewString(), userID,
	); err != nil {
		t.Fatalf("insert sync config: %v", err)
	}
	listedID := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "steam", ExternalID: "730", Title: "Counter-Strike 2", Platforms: []string{"pc-windows"}})
	unlistedID := egtest.Insert(t, testDB, egtest.Game{UserID: userID, Storefront: "steam", ExternalID: "570", Title: "Dota 2", Platforms: []string{"pc-windows"}})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "appdetails") {
			_, _ = w.Write([]byte(`{"730":{"success":true,"data":{"platforms":{"windows":true,"mac":false,"linux":false}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"game_count":2,"games":[{"appid":730,"name":"Counter-Strike 2","playtime_forever":60}]}}`))
	}))
	defer srv.Close()
	client := newSteamTestClient(srv.Client(), srv.URL, srv.URL)
	factory := func(_ context.Context, _ string, _ models.UserSyncConfig) (tasks.StorefrontAdapter, error) {
		return client.Adapter("key", "76561198000000001", ""), nil
	}

	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: factory, LC: newTestLC(t)}
	job := syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "steam"})
	if err := w.Work(ctx, job); err != nil {
		t.Fatalf("Work: %v", err)
	}

	var jobRow struct {
		Status       string  `bun:"status"`
		ErrorMessage *string `bun:"error_message"`
	}
	if err := testDB.NewRaw(`SELECT status, error_message FROM jobs WHERE id = ?`, jobID).Scan(ctx, &jobRow); err != nil {
		t.Fatalf("read job: %v", err)
	}
	if jobRow.Status != "failed" {
		t.Errorf("job status = %q, want failed", jobRow.Status)
	}
	if jobRow.ErrorMessage == nil || !strings.Contains(*jobRow.ErrorMessage, "Game details") {
		t.Errorf("job error_message = %v, want a hint about the Game details setting", jobRow.ErrorMessage)
	}

	for name, egID := range map[string]string{"listed": listedID, "unlisted": unlistedID} {
		var available bool
		if err := testDB.NewRaw(`SELECT is_available FROM external_games WHERE id = ?`, egID).Scan(ctx, &available); err != nil {
			t.Fatalf("read %s game availability: %v", name, err)
		}
		if !available {
			t.Errorf("%s game marked unavailable, want it left available", name)
		}
	}

	if removed := len(jdtest.Lines(t, testDB, jobID, enum.ChangeRemoved)); removed != 0 {
		t.Errorf("removed lines = %d, want 0", removed)
	}

	var credErr bool
	if err := testDB.NewRaw(
		`SELECT credentials_error FROM user_sync_configs WHERE user_id = ? AND storefront = 'steam'`, userID,
	).Scan(ctx, &credErr); err != nil {
		t.Fatalf("read credentials_error: %v", err)
	}
	if credErr {
		t.Error("credentials_error = true, want false (the key works; game details are private)")
	}
}

// TestDispatchSync_FailureNotifiesOncePerOutage checks that only the first
// non-credential failure since the last successful sync sends sync.failed,
// whatever its message (#1344). A credential failure sends its own notice and
// does not count as the first failure.
func TestDispatchSync_FailureNotifiesOncePerOutage(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (?, ?, 'steam', 'daily')`,
		uuid.NewString(), userID,
	); err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	for _, tc := range []struct {
		name        string
		reply       string
		status      int
		credentials bool // the adapter reports a credentials failure
		reset       bool // Reset sync data runs first
		events      int  // -1: not checked
	}{
		{"first incomplete reply", `{"response":{}}`, http.StatusOK, false, false, 1},
		{"different failure, same outage", `{}`, http.StatusBadGateway, false, false, 0},
		{"repeat incomplete reply", `{"response":{"games":[]}}`, http.StatusOK, false, false, 0},
		{"successful empty library", `{"response":{"game_count":0}}`, http.StatusOK, false, false, 0},
		{"credentials failure", "", 0, true, false, -1},
		{"first failure after the credentials failure", `{}`, http.StatusBadGateway, false, false, 1},
		{"repeat failure", `{"response":{}}`, http.StatusOK, false, false, 0},
		{"successful sync ends the outage", `{"response":{"game_count":0}}`, http.StatusOK, false, false, 0},
		// Reset sync data clears last_synced_at but not the store's earlier
		// failures, which belong to outages that are over (#1405).
		{"first failure after a reset", `{}`, http.StatusBadGateway, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.reset {
				resetSyncData(t, userID)
			}
			jobID := uuid.NewString()
			if _, err := testDB.ExecContext(ctx,
				`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'steam', 'pending', 'low', 0)`,
				jobID, userID,
			); err != nil {
				t.Fatalf("insert job: %v", err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.reply))
			}))
			defer srv.Close()
			client := newSteamTestClient(srv.Client(), srv.URL, srv.URL)
			w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: func(_ context.Context, _ string, _ models.UserSyncConfig) (tasks.StorefrontAdapter, error) {
				if tc.credentials {
					return nil, tasks.ErrCredentials
				}
				return client.Adapter("key", "76561198000000001", ""), nil
			}, LC: newTestLC(t)}
			job := syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "steam"})
			if err := w.Work(ctx, job); err != nil {
				t.Fatalf("work: %v", err)
			}
			if err := runEffects(t, w.LC); err != nil {
				t.Fatalf("effects: %v", err)
			}
			var status string
			if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(ctx, &status); err != nil {
				t.Fatalf("read job: %v", err)
			}
			if want := map[bool]string{true: "completed", false: "failed"}[tc.status == http.StatusOK && strings.Contains(tc.reply, "game_count")]; status != want {
				t.Errorf("job status = %q, want %q", status, want)
			}
			if got := eventCount(t, jobID+":sync.failed"); tc.events >= 0 && got != tc.events {
				t.Errorf("sync.failed events = %d, want %d", got, tc.events)
			}
		})
	}
}

// TestDispatchSync_RecoveryNotifiesOncePerOutage checks that the first
// successful sync after an outage that sent sync.failed sends sync.recovered,
// and that no other successful sync does (#1385). A store that failed only for
// its credentials sent no sync.failed, so its recovery sends nothing either.
func TestDispatchSync_RecoveryNotifiesOncePerOutage(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (?, ?, 'steam', 'daily')`,
		uuid.NewString(), userID,
	); err != nil {
		t.Fatalf("insert sync config: %v", err)
	}

	const (
		failure     = "failure"
		success     = "success"
		credentials = "credentials"
	)
	for _, tc := range []struct {
		name      string
		outcome   string
		reset     bool // Reset sync data runs first
		recovered int  // sync.recovered events for this Job
	}{
		{"first sync succeeds", success, false, 0},
		{"store starts failing", failure, false, 0},
		{"store still failing", failure, false, 0},
		{"store works again", success, false, 1},
		{"store keeps working", success, false, 0},
		{"credentials failure", credentials, false, 0},
		{"works after the credentials failure", success, false, 0},
		{"store fails again", failure, false, 0},
		{"works again after the second outage", success, false, 1},
		// Reset sync data clears last_synced_at but not the store's earlier
		// failures, which belong to outages that are over (#1405).
		{"works after a reset", success, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.reset {
				resetSyncData(t, userID)
			}
			jobID := uuid.NewString()
			if _, err := testDB.ExecContext(ctx,
				`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'steam', 'pending', 'low', 0)`,
				jobID, userID,
			); err != nil {
				t.Fatalf("insert job: %v", err)
			}
			reply, status := `{"response":{"game_count":0}}`, http.StatusOK
			if tc.outcome == failure {
				reply, status = `{}`, http.StatusBadGateway
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(reply))
			}))
			defer srv.Close()
			client := newSteamTestClient(srv.Client(), srv.URL, srv.URL)
			w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: func(_ context.Context, _ string, _ models.UserSyncConfig) (tasks.StorefrontAdapter, error) {
				if tc.outcome == credentials {
					return nil, tasks.ErrCredentials
				}
				return client.Adapter("key", "76561198000000001", ""), nil
			}, LC: newTestLC(t)}
			job := syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "steam"})
			if err := w.Work(ctx, job); err != nil {
				t.Fatalf("work: %v", err)
			}
			if err := runEffects(t, w.LC); err != nil {
				t.Fatalf("effects: %v", err)
			}
			var jobStatus string
			if err := testDB.NewRaw(`SELECT status FROM jobs WHERE id = ?`, jobID).Scan(ctx, &jobStatus); err != nil {
				t.Fatalf("read job: %v", err)
			}
			if want := map[bool]string{true: "completed", false: "failed"}[tc.outcome == success]; jobStatus != want {
				t.Fatalf("job status = %q, want %q", jobStatus, want)
			}
			if got := eventCount(t, jobID+":sync.recovered"); got != tc.recovered {
				t.Errorf("sync.recovered events = %d, want %d", got, tc.recovered)
			}
		})
	}
}

// resetSyncData does what Reset sync data does to the store's config: it
// clears last_synced_at.
func resetSyncData(t *testing.T, userID string) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`UPDATE user_sync_configs SET last_synced_at = NULL WHERE user_id = ? AND storefront = 'steam'`, userID,
	); err != nil {
		t.Fatalf("reset sync data: %v", err)
	}
}

// TestDispatchSync_RecoveredNotSentWhenFetchRollsBack checks that sync.recovered
// is sent in the transaction that records the fetch (#1410): when that
// transaction rolls back after the worker's own write, here because completing
// the Job fails, no sync.recovered is left behind and last_fetched_at has not
// moved past the outage.
func TestDispatchSync_RecoveredNotSentWhenFetchRollsBack(t *testing.T) {
	truncateAllTables(t)
	ctx := context.Background()
	userID := uuid.NewString()
	insertTestUser(t, testDB, userID)
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (?, ?, 'steam', 'daily')`,
		uuid.NewString(), userID,
	); err != nil {
		t.Fatalf("insert sync config: %v", err)
	}
	// The outage: a sync that failed for something other than its credentials.
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, error_message, created_at, completed_at)
		 VALUES (?, ?, 'sync', 'steam', 'failed', 'low', 'storefront unavailable', now() - interval '1 hour', now() - interval '1 hour')`,
		uuid.NewString(), userID,
	); err != nil {
		t.Fatalf("insert failed sync: %v", err)
	}
	jobID := uuid.NewString()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items) VALUES (?, ?, 'sync', 'steam', 'pending', 'low', 0)`,
		jobID, userID,
	); err != nil {
		t.Fatalf("insert job: %v", err)
	}

	// Completing this Job fails, which rolls back the transaction that marks
	// the dispatch done, the worker's own write included.
	if _, err := testDB.ExecContext(ctx, `
		CREATE FUNCTION test_refuse_completion() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'completion refused by test'; END $$;
		CREATE TRIGGER test_refuse_completion BEFORE UPDATE ON jobs FOR EACH ROW
		WHEN (NEW.status = 'completed' AND NEW.id = '`+jobID+`')
		EXECUTE FUNCTION test_refuse_completion();`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	t.Cleanup(func() {
		if _, err := testDB.ExecContext(context.Background(),
			`DROP TRIGGER IF EXISTS test_refuse_completion ON jobs; DROP FUNCTION IF EXISTS test_refuse_completion();`); err != nil {
			t.Errorf("drop trigger: %v", err)
		}
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"game_count":0}}`))
	}))
	defer srv.Close()
	client := newSteamTestClient(srv.Client(), srv.URL, srv.URL)
	w := &tasks.DispatchSyncWorker{DB: testDB, Adapter: func(_ context.Context, _ string, _ models.UserSyncConfig) (tasks.StorefrontAdapter, error) {
		return client.Adapter("key", "76561198000000001", ""), nil
	}, LC: newTestLC(t)}
	if err := w.Work(ctx, syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "steam"})); err == nil {
		t.Fatal("work: no error, want the refused completion")
	}

	if got := eventCount(t, jobID+":sync.recovered"); got != 0 {
		t.Errorf("sync.recovered events = %d after the rollback, want 0", got)
	}
	var lastFetched *time.Time
	if err := testDB.NewRaw(`SELECT last_fetched_at FROM user_sync_configs WHERE user_id = ? AND storefront = 'steam'`, userID).
		Scan(ctx, &lastFetched); err != nil {
		t.Fatalf("read config: %v", err)
	}
	if lastFetched != nil {
		t.Errorf("last_fetched_at = %v after the rollback, want unset", lastFetched)
	}
}

// noSteamLimit lets every Steam call through at once.
type noSteamLimit struct{}

func (noSteamLimit) Wait(context.Context) error { return nil }

// newSteamTestClient returns a Steam client on h that sends Web API calls to
// webAPI and store calls to store, without a rate limit.
func newSteamTestClient(h *http.Client, webAPI, store string) *steam.Client {
	return steam.NewClient(steam.Options{HTTPClient: h, WebAPIBase: webAPI, StoreBase: store, Limiter: noSteamLimit{}, AchievementsLimiter: noSteamLimit{}})
}
