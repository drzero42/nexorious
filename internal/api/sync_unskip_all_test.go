package api_test

// Unskip all (#1980): one request unskips every game the Skipped list showed,
// each as its own Unskip.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

type notUnskipped struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

func (f *rmFixture) unskipAll(ids ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	return sessionRequest(f.t, f.e, http.MethodDelete, "/api/sync/ignored", f.token, map[string]any{"ids": ids})
}

func decodeNotUnskipped(t *testing.T, rec *httptest.ResponseRecorder) []notUnskipped {
	t.Helper()
	wantCode(t, rec, http.StatusOK)
	var resp struct {
		NotUnskipped []notUnskipped `json:"not_unskipped"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.NotUnskipped == nil {
		t.Fatal("not_unskipped missing or null, want a list")
	}
	return resp.NotUnskipped
}

// A matched set is written to the library, an unmatched set shows as
// Unmatched, and an edition skipped alone is unskipped while its sibling
// stays as it was; a repeated id changes nothing.
func TestUnskipAll_UnskipsEachGameAsASingleUnskip(t *testing.T) {
	f := newRM(t, "unskip-all")
	// A matched set of two editions, skipped whole.
	f.titled("m1", "Matched", 200, true, "playstation-4")
	f.titled("m2", "Matched", 200, true, "playstation-5")
	// An unmatched set, skipped whole.
	f.titled("u", "Unmatched", 0, true, "playstation-4")
	// A matched set with one edition skipped alone.
	f.titled("s1", "Split", 300, false, "playstation-4")
	f.titled("s2", "Split", 300, false, "playstation-5")
	wantCode(t, f.skipOne("s2"), http.StatusNoContent)
	// A skipped set the list did not show.
	f.titled("later", "Later", 0, true, "playstation-4")

	if got := decodeNotUnskipped(t, f.unskipAll("m1", "u", "s2", "m1")); len(got) != 0 {
		t.Errorf("not_unskipped = %v, want none", got)
	}

	for _, id := range []string{"m1", "m2", "u", "s2"} {
		if f.skipped(id) {
			t.Errorf("%s still skipped", id)
		}
	}
	if !f.skipped("later") {
		t.Error("a game not in the list was unskipped")
	}
	if n := f.onGame("m1", 200) + f.onGame("m2", 200); n != 2 {
		t.Errorf("matched set's links: want 2, got %d", n)
	}
	if g, ok := f.list()["u"]; !ok || g.SyncStatus != "unmatched" {
		t.Errorf("unmatched set: want listed as unmatched, got %+v", g)
	}
	if f.skipped("s1") || f.onGame("s2", 300) != 1 {
		t.Errorf("edition skipped alone: s1 skipped %v, s2 links %d; want s1 untouched and s2 written", f.skipped("s1"), f.onGame("s2", 300))
	}
}

// A game that is gone, or another user's, is reported as not found; the
// others are still unskipped.
func TestUnskipAll_ReportsTheGamesItCouldNotUnskip(t *testing.T) {
	f := newRM(t, "unskip-all-report")
	f.game("eg", 0, true, "playstation-4")
	f.titled("b", "Other", 0, true, "playstation-4")
	other, _ := loginNewUser(t, f.e, "unskip-all-other", false)
	egtest.Insert(t, testDB, egtest.Game{ID: "theirs", UserID: other, Storefront: rmStore, ExternalID: "theirs", Title: "Theirs", Skipped: true})

	got := decodeNotUnskipped(t, f.unskipAll("eg", "gone", "b", "theirs"))

	want := []notUnskipped{{ID: "gone", Code: "not_found"}, {ID: "theirs", Code: "not_found"}}
	if !slices.Equal(got, want) {
		t.Errorf("not_unskipped = %v, want %v", got, want)
	}
	if f.skipped("eg") || f.skipped("b") {
		t.Error("the user's games were not unskipped")
	}
	if !f.skipped("theirs") {
		t.Error("another user's game was unskipped")
	}
}

// A read-scoped API key is refused as on the single-game Unskip.
func TestUnskipAll_ReadKeyRefused(t *testing.T) {
	f := newRM(t, "unskip-all-read")
	f.game("eg", 0, true, "playstation-4")
	readKey := createAPIKeyWithScope(t, f.e, f.token, "read")

	single := bearerReq(t, f.e, http.MethodDelete, "/api/sync/ignored/eg", nil, readKey)
	bulk := bearerReq(t, f.e, http.MethodDelete, "/api/sync/ignored", map[string]any{"ids": []string{"eg"}}, readKey)

	if single.Code != http.StatusForbidden {
		t.Fatalf("single unskip: status = %d, want 403", single.Code)
	}
	if bulk.Code != single.Code || bulk.Body.String() != single.Body.String() {
		t.Errorf("bulk = %d %s, want %d %s", bulk.Code, bulk.Body, single.Code, single.Body)
	}
	if !f.skipped("eg") {
		t.Error("read key unskipped the game")
	}
}

func TestUnskipAll_RequiresIDs(t *testing.T) {
	f := newRM(t, "unskip-all-empty")
	wantCode(t, f.unskipAll(), http.StatusBadRequest)
}

// A batch over the cap is refused whole: nothing is unskipped.
func TestUnskipAll_RefusesMoreThan200IDs(t *testing.T) {
	f := newRM(t, "unskip-all-cap")
	f.game("eg", 0, true, "playstation-4")
	ids := make([]string, 201)
	for i := range ids {
		ids[i] = "eg"
	}
	rec := f.unskipAll(ids...)
	wantCode(t, rec, http.StatusBadRequest)
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil || body.Code != "too_many_games" {
		t.Errorf("code = %q (%v), want too_many_games", body.Code, err)
	}
	if !f.skipped("eg") {
		t.Error("the game was unskipped")
	}
}
