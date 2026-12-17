package api_test

// Skip the rest (#1956): one request skips every game the Pending review list
// showed, each as its own Decision.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame/egtest"
	"github.com/drzero42/nexorious/internal/jobdiff/jdtest"
)

type notSkipped struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

func (f *rmFixture) skipRest(ids ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	return sessionRequest(f.t, f.e, http.MethodPost, "/api/sync/ignored", f.token, map[string]any{"ids": ids})
}

func decodeNotSkipped(t *testing.T, rec *httptest.ResponseRecorder) []notSkipped {
	t.Helper()
	wantCode(t, rec, http.StatusOK)
	var resp struct {
		NotSkipped []notSkipped `json:"not_skipped"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.NotSkipped
}

// A game that is gone, or another user's, is reported with its reason; the
// others are skipped with their editions.
func TestSkipRest_ReportsTheGamesItCouldNotSkip(t *testing.T) {
	f := newRM(t, "skip-rest-report")
	f.game("eg", 0, false, "playstation-4")
	f.game("ed", 0, false, "playstation-5")
	f.titled("b", "Other", 0, false, "playstation-4")
	other, _ := loginNewUser(t, f.e, "skip-rest-other", false)
	egtest.Insert(t, testDB, egtest.Game{ID: "theirs", UserID: other, Storefront: rmStore, ExternalID: "theirs", Title: "Theirs"})

	got := decodeNotSkipped(t, f.skipRest("eg", "gone", "b", "theirs"))

	want := []notSkipped{{ID: "gone", Code: "not_found"}, {ID: "theirs", Code: "not_found"}}
	if !slices.Equal(got, want) {
		t.Errorf("not_skipped = %v, want %v", got, want)
	}
	if n := f.count(`SELECT COUNT(*) FROM external_games WHERE id IN ('eg', 'ed', 'b') AND is_skipped`); n != 3 {
		t.Errorf("skipped: want eg, its edition ed and b, got %d", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM external_games WHERE id = 'theirs' AND is_skipped`); n != 0 {
		t.Error("another user's game was skipped")
	}
}

// A batch covering every open item of a sync Job completes it, with each
// game's 'skipped' Diff row as a single Skip writes; skipping an id twice, or
// two editions of one set, is harmless.
func TestSkipRest_CompletesTheJob(t *testing.T) {
	f := newRM(t, "skip-rest-job")
	f.game("eg", 0, false, "playstation-4")
	f.game("ed", 0, false, "playstation-5")
	f.titled("b", "Other", 0, false, "playstation-4")
	lc := newTestLifecycle(t)
	job := newSyncJob(t, lc, f.userID, rmStore)
	job.add(t, f.userID, "eg", "ed", "b")
	job.done(t)

	if got := decodeNotSkipped(t, f.skipRest("eg", "b", "eg", "ed")); len(got) != 0 {
		t.Errorf("not_skipped = %v, want none", got)
	}

	if s := f.str(`SELECT status FROM jobs WHERE id = ?`, job.ID); s != "completed" {
		t.Errorf("job: want completed, got %s", s)
	}
	if n := f.count(`SELECT COUNT(*) FROM job_items WHERE job_id = ? AND status <> 'skipped'`, job.ID); n != 0 {
		t.Errorf("items not skipped: %d", n)
	}
	got := jdtest.Titles(jdtest.Lines(t, testDB, job.ID, enum.ChangeSkipped))
	slices.Sort(got)
	if want := []string{"Other", "Spider-Man"}; !slices.Equal(got, want) {
		t.Errorf("skipped lines = %v, want %v", got, want)
	}
}

// A read-scoped API key is refused as on the single-game Skip.
func TestSkipRest_ReadKeyRefused(t *testing.T) {
	f := newRM(t, "skip-rest-read")
	f.game("eg", 0, false, "playstation-4")
	readKey := createAPIKeyWithScope(t, f.e, f.token, "read")

	single := bearerReq(t, f.e, http.MethodPost, "/api/sync/ignored/eg", nil, readKey)
	bulk := bearerReq(t, f.e, http.MethodPost, "/api/sync/ignored", map[string]any{"ids": []string{"eg"}}, readKey)

	if single.Code != http.StatusForbidden {
		t.Fatalf("single skip: status = %d, want 403", single.Code)
	}
	if bulk.Code != single.Code || bulk.Body.String() != single.Body.String() {
		t.Errorf("bulk = %d %s, want %d %s", bulk.Code, bulk.Body, single.Code, single.Body)
	}
	if n := f.count(`SELECT COUNT(*) FROM external_games WHERE is_skipped`); n != 0 {
		t.Errorf("read key skipped %d games", n)
	}
}

func TestSkipRest_RequiresIDs(t *testing.T) {
	f := newRM(t, "skip-rest-empty")
	wantCode(t, f.skipRest(), http.StatusBadRequest)
}

// A batch over the cap is refused whole: nothing is skipped.
func TestSkipRest_RefusesMoreThan200IDs(t *testing.T) {
	f := newRM(t, "skip-rest-cap")
	f.game("eg", 0, false, "playstation-4")
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = "eg"
	}
	rec := f.skipRest(ids...)
	wantCode(t, rec, http.StatusBadRequest)
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body.Code != "too_many_games" {
		t.Errorf("code = %q (%v), want too_many_games", body.Code, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM external_games WHERE is_skipped`); n != 0 {
		t.Errorf("skipped %d games", n)
	}
}
