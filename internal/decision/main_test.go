package decision_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/decision"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/testdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	}, testdb.WithRiver())
}

const store = "playstation-store"

// fixture is one user's External games, sync Jobs and items, and a decision
// module on the shared test database.
type fixture struct {
	t      *testing.T
	userID string
	seq    int // games inserted later are younger
	d      *decision.Module
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	// The tables referencing these are emptied too: External games, items,
	// Diff rows and user games.
	if err := testdb.Empty(context.Background(), testDB, "users", "games", "jobs", "river_job"); err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}

// newFixture seeds a user and builds the module. Each test calls
// truncateAllTables first.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	userID := uuid.NewString()
	if _, err := testDB.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		 VALUES (?, ?, 'x', false, now(), now())`, userID, "u_"+userID[:8]); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	rc, err := river.NewClient(riverdatabasesql.New(testDB.DB), &river.Config{})
	if err != nil {
		t.Fatalf("insert-only river client: %v", err)
	}
	lc := joblifecycle.New(testDB, rc)
	tasks.RegisterLifecycleKinds(lc)
	return &fixture{t: t, userID: userID, d: decision.New(testDB, lc, nil)}
}

func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := testDB.ExecContext(context.Background(), q, args...); err != nil {
		f.t.Fatalf("exec %q: %v", q, err)
	}
}

func (f *fixture) str(q string, args ...any) string {
	f.t.Helper()
	var s string
	if err := testDB.NewRaw(q, args...).Scan(context.Background(), &s); err != nil {
		f.t.Fatalf("query %q: %v", q, err)
	}
	return s
}

// game inserts an External game titled Spider-Man, so the games a test
// inserts with the same match are editions of each other. platform "" means
// no platform rows. Each game is younger than the one before.
func (f *fixture) game(id string, platform string) {
	f.t.Helper()
	f.seq++
	g := egtest.Game{
		ID: id, UserID: f.userID, Storefront: store, ExternalID: id, Title: "Spider-Man",
		CreatedAt: time.Now().Add(-24*time.Hour + time.Duration(f.seq)*time.Second),
	}
	if platform != "" {
		g.Platforms = []string{platform}
	}
	egtest.Insert(f.t, testDB, g)
}

// job inserts a sync Job with its dispatch done, created age ago.
func (f *fixture) job(id, status string, age time.Duration) {
	f.exec(`INSERT INTO jobs (id, user_id, job_type, source, status, priority, total_items, dispatch_complete, created_at)
		VALUES (?, ?, 'sync', ?, ?, 'low', 0, true, ?)`, id, f.userID, store, status, time.Now().Add(-age))
}

// item inserts a job item of External game egID.
func (f *fixture) item(id, jobID, egID, status string) {
	f.exec(`INSERT INTO job_items (id, job_id, user_id, item_key, source_title, external_game_id, source_metadata, status, result, igdb_candidates, created_at)
		VALUES (?, ?, ?, ?, 'Spider-Man', ?, '{}', ?, '{}', '[]', now())`,
		id, jobID, f.userID, id, egID, status)
}

func (f *fixture) itemStatus(id string) string {
	return f.str(`SELECT status FROM job_items WHERE id = ?`, id)
}
