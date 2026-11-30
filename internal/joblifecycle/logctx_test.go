package joblifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
)

// logLine is one captured log line's correlation fields.
type logLine struct {
	Msg       string `json:"msg"`
	JobID     string `json:"job_id"`
	UserID    string `json:"user_id"`
	JobItemID string `json:"item_id"`
}

// captureLogs sends the default logger through the ContextHandler into a
// buffer until the test ends, and returns a func that reads the lines so far.
func captureLogs(t *testing.T) func() []logLine {
	t.Helper()
	var mu sync.Mutex
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextHandler(slog.NewJSONHandler(lockedWriter{&mu, &buf}, nil))))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() []logLine {
		mu.Lock()
		defer mu.Unlock()
		var out []logLine
		for _, raw := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if raw == "" {
				continue
			}
			var l logLine
			if err := json.Unmarshal([]byte(raw), &l); err != nil {
				t.Fatalf("parse log line %q: %v", raw, err)
			}
			out = append(out, l)
		}
		return out
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

// ctxUserID reads the user_id a line logged with ctx would carry.
func ctxUserID(t *testing.T, ctx context.Context) string {
	t.Helper()
	var buf bytes.Buffer
	slog.New(logging.NewContextHandler(slog.NewJSONHandler(&buf, nil))).InfoContext(ctx, "probe")
	var l logLine
	if err := json.Unmarshal(buf.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l.UserID
}

// Recovery and ending effects name a user per the kind's UserScope (#1548):
// Job lines the Job's owner only for UserScopeJob, item lines the item's user
// unless UserScopeNone. The Job's owner and its item's user differ, as for an
// all-users refresh owned by an admin, so the wrong one shows.
func TestRecoveryAndEffectsLogUserPerScope(t *testing.T) {
	cases := []struct {
		name     string
		scope    UserScope
		jobUser  bool // Job lines name the owner
		itemUser bool // item lines name the item's user
	}{
		{"none", UserScopeNone, false, false},
		{"items", UserScopeItems, false, true},
		{"job", UserScopeJob, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			var effectsCtx context.Context
			m := New(testDB, testRC)
			m.Register(&Kind{
				JobType:            "scoped",
				UserScope:          tc.scope,
				DispatchRiverKinds: []string{fakeDispatchArgs{}.Kind()},
				ItemRiverKinds:     []string{fakeItemArgs{}.Kind()},
				ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
					return fakeItemArgs{JobItemID: it.ID}, nil
				},
				DispatchArgs: func(j *models.Job) (river.JobArgs, error) { return fakeDispatchArgs{JobID: j.ID}, nil },
				DuplicateKey: func(*models.Job) (DupKey, bool) { return DupKey{}, false },
				HasEffects:   func(Outcome) bool { return true },
				Effects: func(ctx context.Context, _ *bun.DB, _ Effect) error {
					effectsCtx = ctx
					return nil
				},
			})
			owner, itemUser := insertUser(t), insertUser(t)
			want := func(named bool, user string) string {
				if named {
					return user
				}
				return ""
			}
			logs := captureLogs(t)
			nj := NewJob{UserID: owner, JobType: "scoped", Source: "src", Priority: models.JobPriorityLow}

			// An item whose worker returned without a result: recovery logs
			// two item lines and fails it, which completes the Job.
			c, err := m.CreateWithItems(ctx, nj, []NewItem{{UserID: itemUser, ItemKey: "k", SourceTitle: "t"}}, nil)
			if err != nil || !c.Created {
				t.Fatalf("create with items: %+v %v", c, err)
			}
			it := loadItems(t, c.JobID)[0]
			setRiverState(t, *it.RiverJobID, riverCompleted)
			// A Job whose dispatch River gave up on: recovery logs a Job line
			// and fails it.
			d, err := m.CreateWithDispatch(ctx, nj)
			if err != nil || !d.Created {
				t.Fatalf("create with dispatch: %+v %v", d, err)
			}
			setRiverState(t, *loadJob(t, d.JobID).RiverJobID, riverDiscarded)

			if _, err := m.Recover(ctx); err != nil {
				t.Fatal(err)
			}
			var itemLines, jobLines int
			for _, l := range logs() {
				switch {
				case l.JobItemID == it.ID:
					itemLines++
					if l.JobID != c.JobID || l.UserID != want(tc.itemUser, itemUser) {
						t.Errorf("recovery item line %q: job_id=%q user_id=%q, want %q %q", l.Msg, l.JobID, l.UserID, c.JobID, want(tc.itemUser, itemUser))
					}
				case l.Msg == "job recovery: failed interrupted work" && l.JobID == d.JobID:
					jobLines++
					if l.UserID != want(tc.jobUser, owner) {
						t.Errorf("recovery Job line: user_id=%q, want %q", l.UserID, want(tc.jobUser, owner))
					}
				}
			}
			if itemLines != 2 || jobLines != 1 {
				t.Fatalf("recovery logged %d item lines and %d Job lines, want 2 and 1", itemLines, jobLines)
			}

			w := &EffectsWorker{Module: m}
			rj := &river.Job[EffectsArgs]{
				JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
				Args:   EffectsArgs{JobID: c.JobID, Outcome: OutcomeFailed, FirstEnd: true},
			}
			if err := w.Work(ctx, rj); err != nil {
				t.Fatal(err)
			}
			if effectsCtx == nil {
				t.Fatal("effects did not run")
			}
			if u := ctxUserID(t, effectsCtx); u != want(tc.jobUser, owner) {
				t.Errorf("effects ctx user_id=%q, want %q", u, want(tc.jobUser, owner))
			}
		})
	}
}
