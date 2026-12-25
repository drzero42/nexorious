package itchio_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"github.com/drzero42/nexorious/internal/services/itchio"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeAPI serves api.itch.io's owned-keys pages: pages[i] is the body of
// page i+1, and every later page is the empty object itch.io answers with.
func fakeAPI(t *testing.T, token string, pages ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/profile/owned-keys" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"errors":["invalid key"]}`))
			return
		}
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || page < 1 {
			t.Errorf("owned-keys requested without a page: %q", r.URL.RawQuery)
			page = 1
		}
		w.Header().Set("Content-Type", "application/json")
		if page-1 < len(pages) {
			_, _ = w.Write([]byte(pages[page-1]))
			return
		}
		_, _ = w.Write([]byte(`{"owned_keys":{}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func fetchAll(t *testing.T, srvURL, token string) ([]storefrontadapter.ExternalGameEntry, error) {
	t.Helper()
	adapter := itchio.NewAdapter(itchio.NewClientWithURL(srvURL), token)
	var got []storefrontadapter.ExternalGameEntry
	err := adapter.GetLibrary(context.Background(), 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		got = append(got, batch...)
		return nil
	})
	return got, err
}

func TestGetLibrary(t *testing.T) {
	page1 := `{"page":1,"per_page":500,"owned_keys":[
		{"id":1,"game_id":10,"game":{"id":10,"title":"Downloadable","url":"https://dev.itch.io/downloadable","type":"default","classification":"game","traits":["p_windows","p_linux","p_osx","can_be_bought"]}},
		{"id":2,"game_id":20,"game":{"id":20,"title":"A Soundtrack","url":"https://dev.itch.io/ost","type":"default","classification":"soundtrack","traits":["p_windows"]}},
		{"id":3,"game_id":30,"game":{"id":30,"title":"Browser And Linux","url":"https://other.itch.io/web","type":"html","classification":"game","traits":["p_linux"]}}
	]}`
	page2 := `{"page":2,"per_page":500,"owned_keys":[
		{"id":4,"game_id":10,"game":{"id":10,"title":"Downloadable","url":"https://dev.itch.io/downloadable","type":"default","classification":"game","traits":["p_windows","p_linux","p_osx"]}},
		{"id":5,"game_id":40,"game":{"id":40,"title":"No Platforms","url":"https://third.itch.io/none","type":"default","classification":"game","traits":[]}},
		{"id":6,"game_id":50,"game":{"id":50,"title":"Bad Link","url":"javascript:alert(1)","type":"html","classification":"game"}}
	]}`
	srv := fakeAPI(t, "tok", page1, page2)

	got, err := fetchAll(t, srv.URL, "tok")
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}

	want := []storefrontadapter.ExternalGameEntry{
		{ExternalID: "10", Title: "Downloadable", Platforms: []string{"pc-windows", "mac", "pc-linux"}, StoreLink: "https://dev.itch.io/downloadable"},
		{ExternalID: "30", Title: "Browser And Linux", Platforms: []string{"pc-linux", "web-browser"}, StoreLink: "https://other.itch.io/web"},
		{ExternalID: "40", Title: "No Platforms", StoreLink: "https://third.itch.io/none"},
		{ExternalID: "50", Title: "Bad Link", Platforms: []string{"web-browser"}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.ExternalID != w.ExternalID || g.Title != w.Title || g.StoreLink != w.StoreLink || !slices.Equal(g.Platforms, w.Platforms) {
			t.Errorf("entry %d = %+v, want %+v", i, g, w)
		}
		// The game ID is the uid of IGDB's itch.io store records.
		if g.IGDBStoreID != w.ExternalID {
			t.Errorf("entry %d Store ID = %q, want %q", i, g.IGDBStoreID, w.ExternalID)
		}
		if g.OwnershipStatus != "owned" {
			t.Errorf("entry %d ownership = %q, want owned", i, g.OwnershipStatus)
		}
	}
}

func TestGetLibraryEmpty(t *testing.T) {
	srv := fakeAPI(t, "tok") // page 1 is already {"owned_keys":{}}
	got, err := fetchAll(t, srv.URL, "tok")
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d entries for an empty library, want 0", len(got))
	}
}

func TestGetLibraryForbiddenIsCredentialsError(t *testing.T) {
	srv := fakeAPI(t, "the-right-token")
	_, err := fetchAll(t, srv.URL, "revoked")
	if !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Fatalf("err = %v, want ErrCredentials", err)
	}
}

func TestGetLibraryForbiddenWithoutErrorBodyIsCredentialsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	_, err := fetchAll(t, srv.URL, "tok")
	if !errors.Is(err, storefrontadapter.ErrCredentials) {
		t.Fatalf("err = %v, want ErrCredentials", err)
	}
}
