package tasks_test

// Tests for store-ID matching (#2121): the dispatch looks up every fetched
// game's IGDB store ID in IGDB's store records, and the match worker matches
// an undecided game to the game its ID names before precedent and the title
// search.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// sidIGDB is a fake IGDB: its store records answer each looked-up uid with
// the games in records (absent: none), and its title search answers with
// search. failStore makes the store records answer 500.
type sidIGDB struct {
	records      map[string][]int // uid -> IGDB game ids
	search       []map[string]any
	failStore    bool
	storeQueries atomic.Int32
}

var sidUIDs = regexp.MustCompile(`"([^"]*)"`)

func (f *sidIGDB) client(t *testing.T) *igdb.Client {
	t.Helper()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600, "token_type": "bearer"})
	}))
	t.Cleanup(tokenSrv.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/external_games" {
			_ = json.NewEncoder(w).Encode(f.search)
			return
		}
		f.storeQueries.Add(1)
		if f.failStore {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var out []map[string]any
		for _, m := range sidUIDs.FindAllStringSubmatch(string(body), -1) {
			for _, id := range f.records[m[1]] {
				out = append(out, map[string]any{"uid": m[1], "game": map[string]any{"id": id, "name": "IGDB Game"}})
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return newIGDBClientForTests(t, tokenSrv.URL, srv.URL)
}

// sidEntry is a Steam game titled Horizon whose IGDB store ID is its ID.
func sidEntry(extID string) tasks.ExternalGameEntry {
	e := edEntry(extID)
	e.IGDBStoreID = extID
	return e
}

// sidSync dispatches a sync of the batches with IGDB client c (nil: none)
// and runs its pipeline. It returns the Job.
func sidSync(t *testing.T, userID string, c *igdb.Client, batches ...[]tasks.ExternalGameEntry) string {
	t.Helper()
	lc := newTestLC(t)
	jobID := edInsertJob(t, userID, "pending", true)
	w := &tasks.DispatchSyncWorker{DB: testDB, LC: lc, IGDBClient: c, Adapter: adapterFactory(&fakeStorefrontAdapter{batches: batches})}
	if err := w.Work(context.Background(), syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: edStore})); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	drainSync(t, &tasks.IGDBMatchWorker{DB: testDB, LC: lc, IGDBClient: c}, &tasks.UserGameWorker{DB: testDB, LC: lc})
	return jobID
}

type sidResult struct {
	Result *string `bun:"store_id_result"`
	IGDBID *int32  `bun:"store_id_igdb_id"`
}

func sidStored(t *testing.T, userID, extID string) sidResult {
	t.Helper()
	var r sidResult
	if err := testDB.NewRaw(
		`SELECT store_id_result, store_id_igdb_id FROM external_games WHERE user_id = ? AND external_id = ?`, userID, extID,
	).Scan(context.Background(), &r); err != nil {
		t.Fatalf("load stored result of %s: %v", extID, err)
	}
	return r
}

func (r sidResult) is(result string, igdbID int32) bool {
	if result == "" {
		return r.Result == nil
	}
	return r.Result != nil && *r.Result == result && sameInt32(r.IGDBID, igdbID)
}

// Every fetched game is looked up, decided or not, in one request per batch,
// and its decision is kept whatever the result says.
func TestSync_StoreID_LooksUpEveryGame(t *testing.T) {
	userID := edSetup(t)
	edInsertGame(t, userID, edGame{extID: "M", title: "Matched", available: true, resolved: 800, age: time.Hour})
	edInsertGame(t, userID, edGame{extID: "S", title: "Skipped", available: true, skipped: true, age: time.Hour})
	f := &sidIGDB{records: map[string][]int{"U": {500}, "M": {501}, "S": {502, 503}}, search: notConfident}

	u, m, s := sidEntry("U"), sidEntry("M"), sidEntry("S")
	m.Title, s.Title = "Matched", "Skipped"
	jobID := sidSync(t, userID, f.client(t), []tasks.ExternalGameEntry{u, m, s, sidEntry("N")})

	if n := f.storeQueries.Load(); n != 1 {
		t.Errorf("store record requests = %d, want 1 for the batch", n)
	}
	for extID, want := range map[string]struct {
		result string
		id     int32
	}{"U": {"one", 500}, "M": {"one", 501}, "S": {"several", 0}, "N": {"none", 0}} {
		if got := sidStored(t, userID, extID); !got.is(want.result, want.id) {
			t.Errorf("%s: stored %v/%v, want %s/%d", extID, got.Result, got.IGDBID, want.result, want.id)
		}
	}
	if _, eg := edGet(t, userID, "U"); !sameInt32(eg.Resolved, 500) {
		t.Errorf("undecided game matched to %v, want 500", eg.Resolved)
	}
	if _, eg := edGet(t, userID, "M"); !sameInt32(eg.Resolved, 800) {
		t.Errorf("matched game now %v, want its match 800 kept", eg.Resolved)
	}
	if _, eg := edGet(t, userID, "S"); !eg.IsSkipped || eg.Resolved != nil {
		t.Errorf("skipped game = skipped %v match %v, want its skip kept", eg.IsSkipped, eg.Resolved)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusCompleted {
		t.Errorf("job = %q, want completed", got)
	}
}

// A store-ID match comes before a same-title game's decision.
func TestSync_StoreID_MatchComesBeforePrecedent(t *testing.T) {
	userID := edSetup(t)
	edInsertGame(t, userID, edGame{extID: "OLD", available: true, resolved: 800, age: time.Hour})
	f := &sidIGDB{records: map[string][]int{"NEW": {500}}, search: confident(700)}

	sidSync(t, userID, f.client(t), []tasks.ExternalGameEntry{sidEntry("NEW")})

	if _, eg := edGet(t, userID, "NEW"); !sameInt32(eg.Resolved, 500) {
		t.Errorf("new game matched to %v, want its store ID's game 500", eg.Resolved)
	}
	if _, eg := edGet(t, userID, "OLD"); !sameInt32(eg.Resolved, 800) {
		t.Errorf("same-title game now %v, want 800", eg.Resolved)
	}
	var title string
	if err := testDB.NewRaw(`SELECT title FROM games WHERE id = 500`).Scan(context.Background(), &title); err != nil || title != "IGDB Game" {
		t.Errorf("games row 500 title = %q (%v), want the IGDB title", title, err)
	}
}

// A game whose ID names no game or several takes a same-title decision, or
// else is searched by title.
func TestSync_StoreID_NoSingleGame_AsBefore(t *testing.T) {
	cases := []struct {
		name       string
		records    []int
		precedent  bool
		wantResult int32
	}{
		{"none, precedent", nil, true, 800},
		{"several, precedent", []int{1, 2}, true, 800},
		{"none, searched", nil, false, 700},
		{"several, searched", []int{1, 2}, false, 700},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID := edSetup(t)
			if tc.precedent {
				edInsertGame(t, userID, edGame{extID: "OLD", available: true, resolved: 800, age: time.Hour})
			}
			f := &sidIGDB{records: map[string][]int{"NEW": tc.records}, search: confident(700)}
			sidSync(t, userID, f.client(t), []tasks.ExternalGameEntry{sidEntry("NEW")})

			if _, eg := edGet(t, userID, "NEW"); !sameInt32(eg.Resolved, tc.wantResult) {
				t.Errorf("matched to %v, want %d", eg.Resolved, tc.wantResult)
			}
		})
	}
}

// A failed lookup keeps the stored result, fails nothing, and a game whose
// earlier result names one game is still matched to it.
func TestSync_StoreID_FailedLookup(t *testing.T) {
	userID := edSetup(t)
	f := &sidIGDB{records: map[string][]int{"A": {500}}, search: notConfident}
	sidSync(t, userID, f.client(t), []tasks.ExternalGameEntry{sidEntry("A")})
	// The user removes the match: A is undecided again with its stored result.
	if _, err := testDB.ExecContext(context.Background(), `UPDATE external_games SET resolved_igdb_id = NULL WHERE external_id = 'A'`); err != nil {
		t.Fatal(err)
	}

	failing := &sidIGDB{failStore: true, search: confident(700)}
	jobID := sidSync(t, userID, failing.client(t), []tasks.ExternalGameEntry{sidEntry("A"), sidEntry("B")})

	if got := sidStored(t, userID, "A"); !got.is("one", 500) {
		t.Errorf("A: stored %v/%v, want one/500 kept", got.Result, got.IGDBID)
	}
	if got := sidStored(t, userID, "B"); !got.is("", 0) {
		t.Errorf("B: stored %v, want none recorded", got.Result)
	}
	if _, eg := edGet(t, userID, "A"); !sameInt32(eg.Resolved, 500) {
		t.Errorf("A matched to %v, want 500 from its stored result", eg.Resolved)
	}
	if _, eg := edGet(t, userID, "B"); !sameInt32(eg.Resolved, 500) {
		// B is a same-title game of A (both "Horizon"): A's store-ID match
		// is B's precedent.
		t.Errorf("B matched to %v, want A's match by precedent", eg.Resolved)
	}
	if got := jobStatus(t, jobID); got != models.JobStatusCompleted {
		t.Errorf("job = %q, want completed", got)
	}
}

// A store-ID match settles a same-title game the same sync left Unmatched.
func TestSync_StoreID_Settles(t *testing.T) {
	userID := edSetup(t)
	f := &sidIGDB{records: map[string][]int{"B": {500}}, search: notConfident}
	a := edEntry("A") // no IGDB store ID: searched, not confident, left Unmatched
	sidSync(t, userID, f.client(t), []tasks.ExternalGameEntry{a, sidEntry("B")})

	if _, eg := edGet(t, userID, "B"); !sameInt32(eg.Resolved, 500) {
		t.Fatalf("B matched to %v, want 500", eg.Resolved)
	}
	if _, eg := edGet(t, userID, "A"); !sameInt32(eg.Resolved, 500) {
		t.Errorf("A matched to %v, want B's match by settle", eg.Resolved)
	}
}

// A storefront without an IGDB source, or a sync without IGDB, looks nothing
// up and matches as before.
func TestSync_StoreID_NotLookedUp(t *testing.T) {
	t.Run("no IGDB source", func(t *testing.T) {
		userID := edSetup(t)
		f := &sidIGDB{records: map[string][]int{"E": {500}}, search: confident(700)}
		lc := newTestLC(t)
		if _, err := testDB.ExecContext(context.Background(),
			`INSERT INTO user_sync_configs (id, user_id, storefront, frequency) VALUES (gen_random_uuid(), ?, 'epic-games-store', 'daily')`, userID); err != nil {
			t.Fatal(err)
		}
		jobID := edInsertJob(t, userID, "pending", true)
		c := f.client(t)
		w := &tasks.DispatchSyncWorker{DB: testDB, LC: lc, IGDBClient: c, Adapter: adapterFactory(&fakeStorefrontAdapter{batches: [][]tasks.ExternalGameEntry{{sidEntry("E")}}})}
		if err := w.Work(context.Background(), syncDispatchJob(t, tasks.DispatchSyncArgs{JobID: jobID, UserID: userID, Storefront: "epic-games-store"})); err != nil {
			t.Fatalf("dispatch: %v", err)
		}
		drainSync(t, &tasks.IGDBMatchWorker{DB: testDB, LC: lc, IGDBClient: c}, &tasks.UserGameWorker{DB: testDB, LC: lc})

		if n := f.storeQueries.Load(); n != 0 {
			t.Errorf("store record requests = %d, want none", n)
		}
		if _, eg := edGet(t, userID, "E"); !sameInt32(eg.Resolved, 700) {
			t.Errorf("matched to %v, want the title search's 700", eg.Resolved)
		}
	})

	t.Run("no IGDB client", func(t *testing.T) {
		userID := edSetup(t)
		edInsertGame(t, userID, edGame{extID: "OLD", available: true, resolved: 800, age: time.Hour})
		sidSync(t, userID, nil, []tasks.ExternalGameEntry{sidEntry("NEW")})

		if got := sidStored(t, userID, "NEW"); !got.is("", 0) {
			t.Errorf("stored %v, want nothing looked up", got.Result)
		}
		if _, eg := edGet(t, userID, "NEW"); !sameInt32(eg.Resolved, 800) {
			t.Errorf("matched to %v, want the precedent's 800", eg.Resolved)
		}
	})
}
