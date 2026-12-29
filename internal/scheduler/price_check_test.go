package scheduler_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/scheduler"
)

// Only a user who has something to check and whose frequency is due gets a
// Price check. A user who saved no defaults is checked daily.
func TestCheckPendingPriceChecks(t *testing.T) {
	cases := []struct {
		name      string
		frequency string // empty: no saved defaults
		last      string // age of the latest check; empty: none
		source    string // of the latest check
		state     string // of the Listing; empty: no Listing
		inactive  bool
		off       bool // the admin switched price tracking off
		want      bool
	}{
		{name: "never checked", state: "priced", want: true},
		{name: "daily, checked 23 hours ago", last: "23 hours", state: "priced"},
		{name: "daily, checked a day ago, seconds after the tick", last: "23 hours 59 minutes 50 seconds", state: "priced", want: true},
		{name: "hourly", frequency: "hourly", last: "1 hour", state: "priced", want: true},
		{name: "weekly", frequency: "weekly", last: "6 days", state: "priced"},
		{name: "check now counts", last: "1 hour", source: "manual", state: "priced"},
		{name: "manual", frequency: "manual", state: "priced"},
		{name: "nothing tracked"},
		{name: "only a Gone listing", state: "gone"},
		{name: "disabled user", state: "priced", inactive: true},
		{name: "switched off", state: "priced", off: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			ctx := context.Background()
			user := insertUser(t, ctx, nil)
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := testDB.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				if err := pricetracking.SetEnabled(ctx, testDB, true); err != nil {
					t.Error(err)
				}
			})
			if err := pricetracking.SetEnabled(ctx, testDB, !tc.off); err != nil {
				t.Fatal(err)
			}
			if tc.inactive {
				exec(`UPDATE users SET is_active = false WHERE id = ?`, user)
			}
			if tc.frequency != "" {
				exec(`INSERT INTO price_tracking_defaults (user_id, storefronts, min_discount, frequency) VALUES (?, '{steam}', 50, ?)`, user, tc.frequency)
			}
			if tc.state != "" {
				ug := uuid.NewString()
				exec(`INSERT INTO games (id, title, last_updated, created_at) VALUES (1, 'Hades', now(), now())`)
				exec(`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at) VALUES (?, ?, 1, true, now(), now())`, ug, user)
				exec(`INSERT INTO price_targets (user_game_id, min_discount) VALUES (?, 50)`, ug)
				exec(`INSERT INTO price_listings (id, user_game_id, seller, product_id, title, url, state) VALUES (?, ?, 'steam', '1', 'Hades', '', ?)`, uuid.NewString(), ug, tc.state)
			}
			if tc.last != "" {
				source := tc.source
				if source == "" {
					source = "system"
				}
				exec(`INSERT INTO jobs (id, user_id, job_type, source, status, priority, created_at, completed_at)
					VALUES ('last', ?, 'price_check', ?, 'completed', 'low', now() - ?::interval, now())`, user, source, tc.last)
			}

			w := &scheduler.CheckPendingPriceChecksWorker{DB: testDB, LC: newTestLC(t)}
			for range 2 { // the second tick finds the check active
				if err := w.Work(ctx, nil); err != nil {
					t.Fatalf("Work: %v", err)
				}
			}
			var started int
			if err := testDB.NewRaw(`SELECT count(*) FROM jobs WHERE job_type = 'price_check' AND source = 'system' AND id <> 'last' AND user_id = ?`, user).Scan(ctx, &started); err != nil {
				t.Fatal(err)
			}
			if want := map[bool]int{true: 1}[tc.want]; started != want {
				t.Errorf("started %d checks, want %d", started, want)
			}
		})
	}
}
