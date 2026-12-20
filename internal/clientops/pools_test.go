package clientops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/cliclient"
)

const (
	backlogID = "11111111-1111-1111-1111-111111111111"
	rpgID     = "22222222-2222-2222-2222-222222222222"
	rpg2ID    = "33333333-3333-3333-3333-333333333333"
)

func poolServer(t *testing.T) *cliclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pools", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": backlogID, "name": "Backlog"},
			{"id": rpgID, "name": "RPGs"},
			{"id": rpg2ID, "name": "rpgs"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return cliclient.New(srv.URL)
}

func TestSetPoolFacet(t *testing.T) {
	c := poolServer(t)

	t.Run("names and ids become in_pool, no pool becomes no_pool", func(t *testing.T) {
		params := url.Values{}
		if err := SetPoolFacet(t.Context(), c, "k", []string{"backlog", rpgID}, true, params); err != nil {
			t.Fatalf("SetPoolFacet: %v", err)
		}
		if got := params["in_pool"]; !slices.Equal(got, []string{backlogID, rpgID}) {
			t.Errorf("in_pool = %v", got)
		}
		if params.Get("no_pool") != "true" {
			t.Errorf("no_pool = %q, want true", params.Get("no_pool"))
		}
	})

	t.Run("nothing asked adds nothing", func(t *testing.T) {
		params := url.Values{}
		if err := SetPoolFacet(t.Context(), c, "k", nil, false, params); err != nil {
			t.Fatalf("SetPoolFacet: %v", err)
		}
		if len(params) != 0 {
			t.Errorf("params = %v, want none", params)
		}
	})

	t.Run("an unknown name is an error", func(t *testing.T) {
		err := SetPoolFacet(t.Context(), c, "k", []string{"nope"}, false, url.Values{})
		if err == nil || !strings.Contains(err.Error(), `"nope"`) {
			t.Fatalf("err = %v, want one naming the pool", err)
		}
	})

	t.Run("an ambiguous name is an error listing the ids", func(t *testing.T) {
		err := SetPoolFacet(t.Context(), c, "k", []string{"RPGs"}, false, url.Values{})
		if err == nil || !strings.Contains(err.Error(), rpgID) || !strings.Contains(err.Error(), rpg2ID) {
			t.Fatalf("err = %v, want one listing both ids", err)
		}
	})
}
