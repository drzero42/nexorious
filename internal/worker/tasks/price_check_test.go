package tasks_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// shelfSeller sells one product per game, whose ID and title are the same.
type shelfSeller struct {
	name   string
	source int
	price  map[string]int64 // of a regular price of 100.00; absent: Gone
	down   bool
}

func (s *shelfSeller) Facts() seller.Facts {
	return seller.Facts{
		Name: s.name, Storefront: s.name, Platforms: []string{"pc-windows"}, IGDBSource: s.source,
		BatchSize: 10, Rate: seller.Rate{PerHour: 1, Burst: 1},
	}
}

func (s *shelfSeller) Search(context.Context, *seller.Client, string, string) ([]seller.Product, error) {
	return nil, nil
}

func (s *shelfSeller) Prices(_ context.Context, _ *seller.Client, ids []string, _ string) ([]seller.Product, error) {
	if s.down {
		return nil, errors.New("HTTP 503")
	}
	var out []seller.Product
	for _, id := range ids {
		p := seller.Product{ID: id, Title: id, URL: "https://" + s.name + ".example/" + id, Platforms: []string{"pc-windows"}, State: enum.ListingGone}
		if price, ok := s.price[id]; ok {
			p.State, p.Price = enum.ListingPriced, &seller.Price{Current: price, Regular: 10000, Currency: "EUR"}
		}
		out = append(out, p)
	}
	return out, nil
}

// storeIDs names one product per IGDB source for the game being tracked.
type storeIDs map[int][]string

func (s storeIDs) GameStoreIDs(context.Context, int, []int) (map[int][]string, error) { return s, nil }

// priceCheckRig runs Price checks of one user, who tracks Hades on Steam and
// Celeste on GOG, both at full price, for the default discount.
type priceCheckRig struct {
	t          *testing.T
	lc         *joblifecycle.Module
	user       string
	steam, gog *shelfSeller
	worker     *tasks.PriceCheckItemWorker
}

func newPriceCheckRig(t *testing.T) *priceCheckRig {
	t.Helper()
	truncateAllTables(t)
	ctx := context.Background()
	r := &priceCheckRig{
		t: t, lc: newTestLC(t), user: uuid.NewString(),
		steam: &shelfSeller{name: "steam", source: 1, price: map[string]int64{"Hades": 10000}},
		gog:   &shelfSeller{name: "gog", source: 5, price: map[string]int64{"Celeste": 10000}},
	}
	ids := storeIDs{}
	prices := pricetracking.New(testDB, ids, []seller.Seller{r.steam, r.gog},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	r.worker = &tasks.PriceCheckItemWorker{DB: testDB, LC: r.lc, Prices: prices}
	insertTestUser(t, testDB, r.user)
	for i, g := range []struct {
		title  string
		source int
	}{{"Hades", 1}, {"Celeste", 5}} {
		ug := uuid.NewString()
		if _, err := testDB.ExecContext(ctx, `INSERT INTO games (id, title, last_updated, created_at) VALUES (?, ?, now(), now())`, i+1, g.title); err != nil {
			t.Fatal(err)
		}
		if _, err := testDB.ExecContext(ctx, `INSERT INTO user_games (id, user_id, game_id, is_wishlisted, created_at, updated_at)
			VALUES (?, ?, ?, true, now(), now())`, ug, r.user, i+1); err != nil {
			t.Fatal(err)
		}
		clear(ids)
		ids[g.source] = []string{g.title}
		if _, err := prices.Track(ctx, r.user, ug); err != nil {
			t.Fatalf("Track %s: %v", g.title, err)
		}
	}
	return r
}

func (r *priceCheckRig) start(source string) joblifecycle.Created {
	r.t.Helper()
	created, err := tasks.StartPriceCheck(context.Background(), testDB, r.lc, r.user, source)
	if err != nil {
		r.t.Fatalf("StartPriceCheck: %v", err)
	}
	return created
}

type priceCheckItem struct {
	ID        string               `bun:"id"`
	Seller    string               `bun:"item_key"`
	Status    models.JobItemStatus `bun:"status"`
	ErrorCode string               `bun:"error_code"`
	Owner     int64                `bun:"river_job_id"`
	Args      json.RawMessage      `bun:"args"`
	Attempts  int                  `bun:"max_attempts"`
}

func (r *priceCheckRig) items(jobID string) []priceCheckItem {
	r.t.Helper()
	var out []priceCheckItem
	if err := testDB.NewRaw(`SELECT ji.id, ji.item_key, ji.status, COALESCE(ji.error_code, '') AS error_code,
		COALESCE(ji.river_job_id, 0) AS river_job_id, rj.args, COALESCE(rj.max_attempts, 0) AS max_attempts
		FROM job_items ji LEFT JOIN river_job rj ON rj.id = ji.river_job_id
		WHERE ji.job_id = ? ORDER BY ji.item_key DESC`, jobID).Scan(context.Background(), &out); err != nil {
		r.t.Fatal(err)
	}
	return out
}

// work runs the Job's pending items to their last attempt, then its ending
// effects.
func (r *priceCheckRig) work(jobID string) {
	r.t.Helper()
	for _, it := range r.items(jobID) {
		if it.Status != models.JobItemStatusPending {
			continue
		}
		var args tasks.PriceCheckItemArgs
		if err := json.Unmarshal(it.Args, &args); err != nil {
			r.t.Fatal(err)
		}
		rj := riverJob(it.Owner, it.Attempts, args)
		rj.MaxAttempts = it.Attempts
		if err := r.worker.Work(context.Background(), rj); err != nil {
			r.t.Fatalf("Work %s: %v", it.Seller, err)
		}
	}
	if got := jobStatus(r.t, jobID); got != models.JobStatusCompleted {
		r.t.Fatalf("job status = %s, want completed", got)
	}
	if err := runEffects(r.t, r.lc); err != nil {
		r.t.Fatalf("effects: %v", err)
	}
}

// run starts a check, works it and returns its Job and the events it sent.
func (r *priceCheckRig) run(source string) (jobID string, sent []models.Event) {
	r.t.Helper()
	before := r.events()
	created := r.start(source)
	if !created.Created {
		r.t.Fatalf("no price check was started: %+v", created)
	}
	r.work(created.JobID)
	return created.JobID, r.events()[len(before):]
}

func (r *priceCheckRig) events() []models.Event {
	r.t.Helper()
	var out []models.Event
	if err := testDB.NewSelect().Model(&out).Order("occurred_at", "type").Scan(context.Background()); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func eventTypes(events []models.Event) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func wantSent(t *testing.T, what string, sent []models.Event, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := eventTypes(sent); !slices.Equal(got, want) {
		t.Fatalf("%s: sent %v, want %v", what, got, want)
	}
}

func payloadOf[T any](t *testing.T, e models.Event) T {
	t.Helper()
	var p T
	if err := json.Unmarshal(e.Payload, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// A check looks at every Seller and sends one notification for all of them,
// once per sale.
func TestPriceCheck_OneNotificationPerCheck(t *testing.T) {
	r := newPriceCheckRig(t)
	_, sent := r.run(models.JobSourceSystem)
	wantSent(t, "at full price", sent)

	r.steam.price["Hades"], r.gog.price["Celeste"] = 2500, 4000
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "on sale at both", sent, notify.TypeWishlistTargetMet)
	if sent[0].ActorUserID == nil || *sent[0].ActorUserID != r.user {
		t.Errorf("the event is for %v, want the user", sent[0].ActorUserID)
	}
	got := payloadOf[notify.WishlistTargetMetPayload](t, sent[0])
	want := []notify.WishlistListing{
		{Game: "Celeste", Seller: "GOG", Price: new(int64(4000)), Currency: "EUR", Discount: 60, URL: "https://gog.example/Celeste"},
		{Game: "Hades", Seller: "Steam", Price: new(int64(2500)), Currency: "EUR", Discount: 75, URL: "https://steam.example/Hades"},
	}
	if g, w := mustMarshal(t, got.Listings), mustMarshal(t, want); string(g) != string(w) {
		t.Errorf("listings = %s\nwant %s", g, w)
	}

	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "the same sale", sent)
}

// "Check now" shows its result on screen: it sends nothing, and what it
// showed isn't sent later either.
func TestPriceCheck_ManualIsQuiet(t *testing.T) {
	r := newPriceCheckRig(t)
	r.steam.price["Hades"] = 2500
	r.gog.down = true
	_, sent := r.run(models.JobSourceManual)
	wantSent(t, "check now", sent)
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "the scheduled check after it", sent)
	r.gog.down = false
	_, sent = r.run(models.JobSourceManual)
	wantSent(t, "check now when the seller answers again", sent)
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "the last scheduled check", sent)
}

// A Seller that doesn't answer fails its own item only, and is told of once
// when it starts and once when it answers again.
func TestPriceCheck_SellerNotAnswering(t *testing.T) {
	r := newPriceCheckRig(t)
	r.gog.down = true
	r.steam.price["Hades"] = 2500
	job, sent := r.run(models.JobSourceSystem)
	wantSent(t, "GOG down", sent, notify.TypeWishlistSellerStatus, notify.TypeWishlistTargetMet)
	if p := payloadOf[notify.WishlistSellerStatusPayload](t, sent[0]); p.Seller != "GOG" || p.Answering {
		t.Errorf("payload = %+v, want GOG not answering", p)
	}
	items := r.items(job)
	if len(items) != 2 || items[0].Status != models.JobItemStatusCompleted ||
		items[1].Status != models.JobItemStatusFailed || items[1].ErrorCode != "seller_no_answer" {
		t.Errorf("items = %+v, want steam completed and gog failed with seller_no_answer", items)
	}

	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "GOG still down", sent)

	r.gog.down = false
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "GOG back", sent, notify.TypeWishlistSellerStatus)
	if p := payloadOf[notify.WishlistSellerStatusPayload](t, sent[0]); p.Seller != "GOG" || !p.Answering {
		t.Errorf("payload = %+v, want GOG answering", p)
	}
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "GOG still back", sent)
}

// A key seller goes by its own name, not its Storefront's or its ID.
func TestPriceCheck_KeySellerName(t *testing.T) {
	r := newPriceCheckRig(t)
	const id, name = "humble-bundle-steam", "Humble Bundle (Steam key)"
	if err := pricetracking.SetHumbleBundleEnabled(context.Background(), testDB, true); err != nil {
		t.Fatal(err)
	}
	keys := &shelfSeller{name: id, price: map[string]int64{"Celeste": 4000}}
	r.worker.Prices = pricetracking.New(testDB, storeIDs{}, []seller.Seller{r.steam, keys},
		func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
	if _, err := testDB.ExecContext(context.Background(), `UPDATE price_listings SET seller = ? WHERE seller = 'gog'`, id); err != nil {
		t.Fatal(err)
	}
	job, sent := r.run(models.JobSourceSystem)
	wantSent(t, "a key on sale", sent, notify.TypeWishlistTargetMet)
	if l := payloadOf[notify.WishlistTargetMetPayload](t, sent[0]).Listings; len(l) != 1 || l[0].Seller != name {
		t.Errorf("listings = %+v, want one from %s", l, name)
	}
	var title string
	if err := testDB.NewRaw(`SELECT source_title FROM job_items WHERE job_id = ? AND item_key = ?`, job, id).Scan(context.Background(), &title); err != nil || title != name {
		t.Errorf("the item is titled %q, %v, want %s", title, err, name)
	}
	keys.down = true
	_, sent = r.run(models.JobSourceSystem)
	wantSent(t, "no answer", sent, notify.TypeWishlistSellerStatus)
	if p := payloadOf[notify.WishlistSellerStatusPayload](t, sent[0]); p.Seller != name {
		t.Errorf("payload = %+v, want %s", p, name)
	}
}

// An attempt that isn't the last leaves the item to be tried again.
func TestPriceCheck_TriesAgain(t *testing.T) {
	r := newPriceCheckRig(t)
	r.gog.down = true
	created := r.start(models.JobSourceSystem)
	gog := r.items(created.JobID)[1]
	if err := r.worker.Work(context.Background(), riverJob(gog.Owner, 1, tasks.PriceCheckItemArgs{JobItemID: gog.ID})); err == nil {
		t.Error("Work returned nil, want the error that makes River try again")
	}
	if s, _ := itemStatus(t, gog.ID); s != models.JobItemStatusPending {
		t.Errorf("item = %s, want pending", s)
	}
	r.gog.down = false
	r.work(created.JobID)
	wantSent(t, "a blip", r.events())
}

// Retry completes the Job a second time: what it finds is still sent.
func TestPriceCheck_RetryNotifies(t *testing.T) {
	r := newPriceCheckRig(t)
	r.steam.price["Hades"], r.gog.price["Celeste"] = 2500, 2500
	r.gog.down = true
	job, sent := r.run(models.JobSourceSystem)
	wantSent(t, "GOG down", sent, notify.TypeWishlistSellerStatus, notify.TypeWishlistTargetMet)

	r.gog.down = false
	if n, err := r.lc.Retry(context.Background(), job, nil); err != nil || n != 1 {
		t.Fatalf("Retry = %d, %v; want 1 item", n, err)
	}
	r.work(job)
	wantSent(t, "after Retry", r.events()[len(sent):], notify.TypeWishlistSellerStatus, notify.TypeWishlistTargetMet)
	last := r.events()[len(sent)+1]
	if p := payloadOf[notify.WishlistTargetMetPayload](t, last); len(p.Listings) != 1 || p.Listings[0].Game != "Celeste" {
		t.Errorf("listings = %+v, want Celeste alone", p.Listings)
	}
}

// A Listing that is Gone is told of once, and no longer checked; with nothing
// left to check there is no Job.
func TestPriceCheck_Gone(t *testing.T) {
	r := newPriceCheckRig(t)
	delete(r.steam.price, "Hades")
	_, sent := r.run(models.JobSourceSystem)
	wantSent(t, "Hades gone", sent, notify.TypeWishlistListingGone)
	if p := payloadOf[notify.WishlistListingGonePayload](t, sent[0]); len(p.Listings) != 1 || p.Listings[0].Game != "Hades" || p.Listings[0].Seller != "Steam" {
		t.Errorf("listings = %+v, want Hades on Steam", p.Listings)
	}
	delete(r.gog.price, "Celeste")
	job, sent := r.run(models.JobSourceSystem)
	wantSent(t, "Celeste gone", sent, notify.TypeWishlistListingGone)
	if items := r.items(job); len(items) != 1 || items[0].Seller != "gog" {
		t.Errorf("items = %+v, want gog alone", items)
	}
	if created := r.start(models.JobSourceSystem); created.JobID != "" {
		t.Errorf("a check with nothing to check created %+v", created)
	}
}

// "Check now" never joins a scheduled check, which would notify.
func TestPriceCheck_ManualBesideScheduled(t *testing.T) {
	r := newPriceCheckRig(t)
	scheduled, manual := r.start(models.JobSourceSystem), r.start(models.JobSourceManual)
	if !manual.Created || manual.JobID == scheduled.JobID {
		t.Errorf("manual check = %+v, want its own Job", manual)
	}
	if again := r.start(models.JobSourceManual); again.Created || again.JobID != manual.JobID {
		t.Errorf("second manual check = %+v, want the active one", again)
	}
}
