package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/storefront"
)

const (
	bnetOuterWorlds = `{"gameAccounts":[{"titleId":4280907,"localizedGameName":"The Outer Worlds 2","gameAccountStatus":null}]}`
	bnetNoClassics  = `{"classicGames":[]}`
)

func bnetJobs(t *testing.T, userID string) int {
	t.Helper()
	var jobs int
	if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs WHERE user_id = ? AND job_type = 'sync' AND source = 'battle-net'`, userID).
		Scan(context.Background(), &jobs); err != nil {
		t.Fatal(err)
	}
	return jobs
}

// Handing a library over starts a Battle.net sync, with no sign-in stored.
func TestBattleNetHandOver_StartsASync(t *testing.T) {
	truncateAllTables(t)
	e := newSyncTestAppWithClients(t, testDB, storefront.Clients{})
	userID, token := loginNewUser(t, e, "bnet-handover", false)

	rec := sessionRequest(t, e, http.MethodPost, "/api/sync/battle-net/library", token,
		map[string]string{"games_and_subs": bnetOuterWorlds, "classic_games": bnetNoClassics})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["storefront"] != "battle-net" || resp["job_id"] == nil {
		t.Errorf("response = %v", resp)
	}
	if got := bnetJobs(t, userID); got != 1 {
		t.Errorf("jobs = %d, want 1", got)
	}
	var connected bool
	if err := testDB.NewRaw(`SELECT storefront_credentials IS NOT NULL FROM user_sync_configs WHERE user_id = ? AND storefront = 'battle-net'`, userID).
		Scan(context.Background(), &connected); err != nil || connected {
		t.Errorf("sign-in stored = %v (%v), want none", connected, err)
	}

	// While that sync runs, another hand-over starts no second one.
	rec = sessionRequest(t, e, http.MethodPost, "/api/sync/battle-net/library", token,
		map[string]string{"games_and_subs": bnetOuterWorlds, "classic_games": bnetNoClassics})
	if rec.Code != http.StatusConflict {
		t.Fatalf("second hand-over status = %d, want 409", rec.Code)
	}
	assertCode(t, rec, "sync_in_progress")
}

// A text that is not its page's list is refused with an error that names the
// box, and starts nothing.
func TestBattleNetHandOver_RefusesWhatIsNotTheList(t *testing.T) {
	for _, tc := range []struct {
		name            string
		games, classics string
		wantCode        string
	}{
		{"sign-in page in the first box", `<html>Log in</html>`, bnetNoClassics, "battle_net_games_and_subs_invalid"},
		{"cut-off text in the second box", bnetOuterWorlds, `{"classicGames":[{"loc`, "battle_net_classic_games_invalid"},
		{"the boxes swapped", bnetNoClassics, bnetOuterWorlds, "battle_net_games_and_subs_invalid"},
		{"both empty", " ", "", "battle_net_nothing_handed_over"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			e := newSyncTestAppWithClients(t, testDB, storefront.Clients{})
			userID, token := loginNewUser(t, e, "bnet-refuse", false)
			rec := sessionRequest(t, e, http.MethodPost, "/api/sync/battle-net/library", token,
				map[string]string{"games_and_subs": tc.games, "classic_games": tc.classics})
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			assertCode(t, rec, tc.wantCode)
			if got := bnetJobs(t, userID); got != 0 {
				t.Errorf("jobs = %d, want 0", got)
			}
		})
	}
}

// Battle.net has no Connection: it is listed with the other storefronts, but
// the sync route does not start it and it takes no frequency.
func TestBattleNet_HasNoConnection(t *testing.T) {
	truncateAllTables(t)
	e := newSyncTestAppWithClients(t, testDB, storefront.Clients{})
	userID, token := loginNewUser(t, e, "bnet-noconn", false)

	rec := sessionRequest(t, e, http.MethodGet, "/api/sync/config", token)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"storefront":"battle-net"`) {
		t.Fatalf("config list (%d) does not list Battle.net: %s", rec.Code, rec.Body.String())
	}

	rec = sessionRequest(t, e, http.MethodPost, "/api/sync/battle-net", token, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("trigger status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, "storefront_handed_over")

	rec = sessionRequest(t, e, http.MethodPut, "/api/sync/config/battle-net", token, map[string]string{"frequency": "daily"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("frequency status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	assertCode(t, rec, "storefront_handed_over")

	if got := bnetJobs(t, userID); got != 0 {
		t.Errorf("jobs = %d, want 0", got)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		if rec := sessionRequest(t, e, method, "/api/sync/battle-net/connection", token); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s connection status = %d, want no such route", method, rec.Code)
		}
	}
}
