package storefront

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/migrations"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// seedFailedSync inserts a sync Job of the user's store that failed ago, with
// the failure's message and code ("" for none), and returns its id.
func seedFailedSync(t *testing.T, userID, storefront, message, code string, ago time.Duration) string {
	t.Helper()
	id := uuid.NewString()
	at := time.Now().UTC().Add(-ago)
	var codeArg any
	if code != "" {
		codeArg = code
	}
	if _, err := testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, error_message, error_code, created_at, completed_at)
		 VALUES (?, ?, 'sync', ?, 'failed', 'low', ?, ?, ?, ?)`,
		id, userID, storefront, message, codeArg, at.Add(-time.Minute), at,
	).Exec(context.Background()); err != nil {
		t.Fatalf("seed failed sync: %v", err)
	}
	return id
}

// seedSyncConfig inserts the user's store, last fetched ago (never when ago
// is 0).
func seedSyncConfig(t *testing.T, userID, storefront string, fetchedAgo time.Duration) {
	t.Helper()
	var fetched *time.Time
	if fetchedAgo > 0 {
		at := time.Now().UTC().Add(-fetchedAgo)
		fetched = &at
	}
	if _, err := testDB.NewRaw(
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency, last_synced_at, last_fetched_at)
		 VALUES (gen_random_uuid(), ?, ?, 'daily', ?, ?)`,
		userID, storefront, fetched, fetched,
	).Exec(context.Background()); err != nil {
		t.Fatalf("seed sync config: %v", err)
	}
}

const (
	credentialsCode    = "storefront_credentials_rejected"
	credentialsMessage = "credentials error"
)

// A sync failed for its credentials counts toward back-off, but not toward
// the outage rule: it sent its own notice, so neither the next failure's
// sync.failed nor the next success's sync.recovered treats it as an outage.
func TestHealth_CredentialsFailureBacksOffButIsNoOutage(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", credentialsMessage, credentialsCode, 10*time.Minute)

	if _, backingOff := Backoff(ctx, testDB, syncConfig(t, userID, "steam"), 24*time.Hour, time.Now().UTC()); !backingOff {
		t.Error("Backoff: no wait after a credentials failure, want one")
	}

	later := seedFailedSync(t, userID, "steam", "storefront unavailable", "", 5*time.Minute)
	if notified, err := OutageAlreadyNotified(ctx, testDB, later); err != nil || notified {
		t.Errorf("OutageAlreadyNotified = %v, %v; want false: a credentials failure is no outage", notified, err)
	}

	truncateAllTables(t)
	userID = seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", credentialsMessage, credentialsCode, 10*time.Minute)
	if ended, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), time.Now().UTC()); err != nil || ended {
		t.Errorf("RecordFetch ended outage = %v, %v; want false", ended, err)
	}
}

// A sync failed for anything else is an outage: the next failure in it is a
// repeat, the next success ends it, and only once.
func TestHealth_OutageEndsOnce(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", "storefront unavailable", "", 20*time.Minute)
	second := seedFailedSync(t, userID, "steam", "bad gateway", "", 10*time.Minute)

	if notified, err := OutageAlreadyNotified(ctx, testDB, second); err != nil || !notified {
		t.Errorf("OutageAlreadyNotified = %v, %v; want true for the second failure", notified, err)
	}
	if ended, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), time.Now().UTC()); err != nil || !ended {
		t.Fatalf("first RecordFetch ended outage = %v, %v; want true", ended, err)
	}
	if ended, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), time.Now().UTC()); err != nil || ended {
		t.Errorf("second RecordFetch ended outage = %v, %v; want false", ended, err)
	}
}

// A sync failed for its credentials before the error codes existed has the
// message and no code. After the migration that gives it the code, it is no
// outage either, so the store's next success sends no sync.recovered.
func TestHealth_PreCodesCredentialsFailureIsNoOutageAfterMigration(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", credentialsMessage, "", 10*time.Minute)
	// A failure of another kind with the same text keeps its missing code.
	other := uuid.NewString()
	if _, err := testDB.NewRaw(
		`INSERT INTO jobs (id, user_id, job_type, source, status, priority, error_message, created_at, completed_at)
		 VALUES (?, ?, 'import', 'steam', 'failed', 'low', ?, now(), now())`,
		other, userID, credentialsMessage,
	).Exec(ctx); err != nil {
		t.Fatalf("seed import job: %v", err)
	}

	up, err := migrations.FS.ReadFile("20261204000001_sync_credentials_error_code.tx.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.ExecContext(ctx, string(up)); err != nil {
		t.Fatalf("run migration: %v", err)
	}

	if ended, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), time.Now().UTC()); err != nil || ended {
		t.Errorf("RecordFetch ended outage = %v, %v; want false", ended, err)
	}
	var code *string
	if err := testDB.NewRaw(`SELECT error_code FROM jobs WHERE id = ?`, other).Scan(ctx, &code); err != nil {
		t.Fatal(err)
	}
	if code != nil {
		t.Errorf("import job got code %q, want none", *code)
	}
}

// A failed back-off lookup never holds a sync back.
func TestHealth_FailedBackoffLookupReportsNoWait(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", "storefront unavailable", "", time.Minute)
	cfg := syncConfig(t, userID, "steam")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if wait, backingOff := Backoff(ctx, testDB, cfg, 24*time.Hour, time.Now().UTC()); backingOff || wait != 0 {
		t.Errorf("Backoff on a failed lookup = %v, %v; want no wait", wait, backingOff)
	}
}

// A credentials failure bound to the sign-in the sync loaded flags the store
// only while that sign-in is still stored: a disconnect or reconnect during
// the sync wins (#1347). One bound to no sign-in flags it whatever is stored.
func TestHealth_RecordCredentialsFailure(t *testing.T) {
	ctx := context.Background()
	loaded := "ciphertext-loaded"
	for _, tc := range []struct {
		name      string
		during    func(t *testing.T, conns *Connections, userID string)
		bound     *storefrontadapter.CredentialsErrorFor
		wantFlag  bool
		wantStill bool
	}{
		{"still stored", nil, &storefrontadapter.CredentialsErrorFor{Credentials: &loaded}, true, true},
		{"disconnected during the sync", func(t *testing.T, conns *Connections, userID string) {
			if err := conns.Disconnect(ctx, userID, "steam"); err != nil {
				t.Fatal(err)
			}
		}, &storefrontadapter.CredentialsErrorFor{Credentials: &loaded}, false, false},
		{"reconnected during the sync", func(t *testing.T, conns *Connections, userID string) {
			if err := conns.Store(ctx, userID, "steam", SteamCredentials{WebAPIKey: "k", SteamID: "s"}); err != nil {
				t.Fatal(err)
			}
		}, &storefrontadapter.CredentialsErrorFor{Credentials: &loaded}, false, false},
		{"loaded none, connected during the sync", func(t *testing.T, conns *Connections, userID string) {
			if err := conns.Store(ctx, userID, "steam", SteamCredentials{WebAPIKey: "k", SteamID: "s"}); err != nil {
				t.Fatal(err)
			}
		}, &storefrontadapter.CredentialsErrorFor{}, false, false},
		{"bound to no sign-in", func(t *testing.T, conns *Connections, userID string) {
			if err := conns.Disconnect(ctx, userID, "steam"); err != nil {
				t.Fatal(err)
			}
		}, nil, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			seedStoredSignIn(t, userID, "steam", loaded)
			conns := NewConnections(testDB, testEncrypter(t), Clients{})
			if tc.during != nil {
				tc.during(t, conns, userID)
			}
			still, err := RecordCredentialsFailure(ctx, testDB, userID, "steam", tc.bound)
			if err != nil {
				t.Fatal(err)
			}
			if still != tc.wantStill {
				t.Errorf("stillStored = %v, want %v", still, tc.wantStill)
			}
			if got := syncConfig(t, userID, "steam").CredentialsError; got != tc.wantFlag {
				t.Errorf("credentials_error = %v, want %v", got, tc.wantFlag)
			}
		})
	}
}

// A successful fetch clears the flag.
func TestHealth_RecordFetchClearsFlag(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	seedStoredSignIn(t, userID, "steam", "ct")
	if _, err := RecordCredentialsFailure(ctx, testDB, userID, "steam", nil); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), at); err != nil {
		t.Fatal(err)
	}
	cfg := syncConfig(t, userID, "steam")
	if cfg.CredentialsError {
		t.Error("credentials_error still set after a successful fetch")
	}
	if cfg.LastFetchedAt == nil || !cfg.LastFetchedAt.Equal(at) || cfg.LastSyncedAt == nil || !cfg.LastSyncedAt.Equal(at) {
		t.Errorf("last_fetched_at = %v, last_synced_at = %v; want both %v", cfg.LastFetchedAt, cfg.LastSyncedAt, at)
	}
}

// sync.recovered is decided in the transaction that records the fetch: when
// that transaction rolls back, no sync.recovered is left behind and the
// outage is still there for the next successful fetch to end.
func TestHealth_RecoveredNotSentWhenFetchRollsBack(t *testing.T) {
	ctx := context.Background()
	truncateAllTables(t)
	userID := seedUser(t)
	seedSyncConfig(t, userID, "steam", 48*time.Hour)
	seedFailedSync(t, userID, "steam", "storefront unavailable", "", 10*time.Minute)
	jobID := uuid.NewString()
	errRollback := errors.New("roll back")

	err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ended, err := RecordFetch(ctx, tx, userID, "steam", jobID, time.Now().UTC())
		if err != nil {
			return err
		}
		if !ended {
			t.Error("RecordFetch inside the transaction: no outage ended, want one")
		}
		if err := notify.EmitTx(ctx, tx, notify.EmitParams{
			Type: notify.TypeSyncRecovered, Scope: notify.ScopeUser, ActorUserID: userID,
			Payload:  notify.SyncRecoveredPayload{Storefront: "steam", JobID: jobID},
			DedupKey: jobID + ":" + notify.TypeSyncRecovered,
		}); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("transaction: %v", err)
	}

	var events int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM events WHERE dedup_key = ?`, jobID+":"+notify.TypeSyncRecovered).Scan(ctx, &events); err != nil {
		t.Fatal(err)
	}
	if events != 0 {
		t.Errorf("sync.recovered events = %d after rollback, want 0", events)
	}
	if ended, err := RecordFetch(ctx, testDB, userID, "steam", uuid.NewString(), time.Now().UTC()); err != nil || !ended {
		t.Errorf("RecordFetch after rollback ended outage = %v, %v; want true", ended, err)
	}
}
