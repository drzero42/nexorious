package tasks_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// byGame names a game's own product on Steam: its IGDB ID's title.
type byGame map[int]string

func (g byGame) GameStoreIDs(_ context.Context, gameID int, _ []int) (map[int][]string, error) {
	return map[int][]string{1: {g[gameID]}}, nil
}

// trackAllRig is a user with three wishlisted games, all sold on Steam: Hades,
// 75% off and tracked by hand; Braid, 60% off; and Celeste, at full price.
type trackAllRig struct {
	t      *testing.T
	lc     *joblifecycle.Module
	prices *pricetracking.Module
	user   string
	games  map[string]string // user game IDs by title
	worker *tasks.TrackAllItemWorker
}

func newTrackAllRig(t *testing.T) *trackAllRig {
	t.Helper()
	truncateAllTables(t)
	steam := &shelfSeller{name: "steam", source: 1, price: map[string]int64{"Hades": 2500, "Braid": 4000, "Celeste": 10000}}
	ids := byGame{}
	r := &trackAllRig{t: t, lc: newTestLC(t), user: uuid.NewString(), games: map[string]string{}}
	r.prices = pricetracking.New(testDB, ids, []seller.Seller{steam},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	r.worker = &tasks.TrackAllItemWorker{DB: testDB, LC: r.lc, Prices: r.prices}
	insertTestUser(t, testDB, r.user)
	for i, title := range []string{"Hades", "Braid", "Celeste"} {
		ids[i+1], r.games[title] = title, uuid.NewString()
		r.exec(`INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())`, i+1, title)
		r.exec(`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at)
			VALUES (?, ?, ?, true, now(), now())`, r.games[title], r.user, i+1)
	}
	r.track("Hades")
	return r
}

func (r *trackAllRig) exec(query string, args ...any) {
	r.t.Helper()
	if _, err := testDB.ExecContext(context.Background(), query, args...); err != nil {
		r.t.Fatal(err)
	}
}

func (r *trackAllRig) track(title string) {
	r.t.Helper()
	if _, err := r.prices.Track(context.Background(), r.user, r.games[title]); err != nil {
		r.t.Fatalf("Track %s: %v", title, err)
	}
}

func (r *trackAllRig) start() joblifecycle.Created {
	r.t.Helper()
	created, err := tasks.StartTrackAll(context.Background(), testDB, r.lc, r.user)
	if err != nil {
		r.t.Fatalf("StartTrackAll: %v", err)
	}
	return created
}

func (r *trackAllRig) items(jobID string) []models.JobItem {
	r.t.Helper()
	var out []models.JobItem
	if err := testDB.NewSelect().Model(&out).Where("job_id = ?", jobID).Order("source_title").Scan(context.Background()); err != nil {
		r.t.Fatal(err)
	}
	return out
}

// work runs the Job's items and its ending effects, and returns what was sent.
func (r *trackAllRig) work(jobID string) []models.Event {
	r.t.Helper()
	for _, it := range r.items(jobID) {
		if err := r.worker.Work(context.Background(), riverJob(itemOwner(r.t, it.ID), 1, tasks.TrackAllItemArgs{JobItemID: it.ID})); err != nil {
			r.t.Fatalf("Work %s: %v", it.SourceTitle, err)
		}
	}
	for _, it := range r.items(jobID) {
		if it.Status != models.JobItemStatusCompleted {
			r.t.Errorf("%s = %s, want completed", it.SourceTitle, it.Status)
		}
	}
	if got := jobStatus(r.t, jobID); got != models.JobStatusCompleted {
		r.t.Fatalf("job status = %s, want completed", got)
	}
	if err := runEffects(r.t, r.lc); err != nil {
		r.t.Fatalf("effects: %v", err)
	}
	var sent []models.Event
	if err := testDB.NewSelect().Model(&sent).Scan(context.Background()); err != nil {
		r.t.Fatal(err)
	}
	return sent
}

func (r *trackAllRig) tracked() []string {
	r.t.Helper()
	var out []string
	for title, id := range r.games {
		if _, err := r.prices.Get(context.Background(), r.user, id); err == nil {
			out = append(out, title)
		}
	}
	slices.Sort(out)
	return out
}

func gamesIn(t *testing.T, e models.Event) []string {
	t.Helper()
	var out []string
	for _, l := range payloadOf[notify.WishlistTargetMetPayload](t, e).Listings {
		out = append(out, l.Game)
	}
	return out
}

// One run starts tracking the rest of the Wishlist and sends one notification,
// which leaves out the game that was tracked already.
func TestTrackAll(t *testing.T) {
	r := newTrackAllRig(t)
	created := r.start()
	if items := r.items(created.JobID); len(items) != 2 || items[0].SourceTitle != "Braid" || items[1].SourceTitle != "Celeste" {
		t.Fatalf("items = %+v, want Braid and Celeste", items)
	}
	if again := r.start(); again.Created || again.JobID != created.JobID {
		t.Errorf("a second start = %+v, want the active Job", again)
	}
	sent := r.work(created.JobID)
	wantSent(t, "track all", sent, notify.TypeWishlistTargetMet)
	if got := gamesIn(t, sent[0]); !slices.Equal(got, []string{"Braid"}) {
		t.Errorf("told of %v, want Braid alone", got)
	}
	if got := r.tracked(); len(got) != 3 {
		t.Errorf("tracked = %v, want all three", got)
	}
	if created := r.start(); created.JobID != "" {
		t.Errorf("with every game tracked it created %+v", created)
	}
}

// A game that leaves the Wishlist or is tracked by hand while the Job runs is no
// failure, and with nothing new on target nothing is sent.
func TestTrackAll_GamesChangeMeanwhile(t *testing.T) {
	r := newTrackAllRig(t)
	r.exec(`INSERT INTO games (id, title, last_updated, created_at) VALUES (4, 'Tunic', now(), now())`)
	r.games["Tunic"] = uuid.NewString()
	r.exec(`INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at)
		VALUES (?, ?, 4, true, now(), now())`, r.games["Tunic"], r.user)
	created := r.start()
	r.track("Braid")
	r.exec(`UPDATE user_games SET is_wishlisted = false WHERE id = ?`, r.games["Celeste"])
	r.exec(`DELETE FROM user_games WHERE id = ?`, r.games["Tunic"])
	wantSent(t, "track all", r.work(created.JobID))
	if got := r.tracked(); !slices.Equal(got, []string{"Braid", "Hades"}) {
		t.Errorf("tracked = %v, want Braid and Hades", got)
	}
}

func TestTrackAll_SwitchedOff(t *testing.T) {
	r := newTrackAllRig(t)
	created := r.start()
	if err := tasks.SwitchPriceTracking(context.Background(), testDB, r.lc, false); err != nil {
		t.Fatal(err)
	}
	if got := jobStatus(t, created.JobID); got != models.JobStatusCancelled {
		t.Errorf("job = %s, want cancelled", got)
	}
	if again := r.start(); again.JobID != "" {
		t.Errorf("switched off it created %+v", again)
	}
	r.exec(`DELETE FROM price_tracking_switch`)
}
