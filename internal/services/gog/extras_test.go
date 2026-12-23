package gog_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/drzero42/nexorious/internal/services/gog"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeCatalogue is a GOG that answers the owned list and the product lookup.
type fakeCatalogue struct {
	owned    []int64
	products map[int64]map[string]any // what products?ids= knows
	// failLookup makes the product lookup answer 500.
	failLookup bool
	// ownedStatus overrides the owned list's 200.
	ownedStatus int

	requests atomic.Int32
	lookups  atomic.Int32
}

func (f *fakeCatalogue) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		switch r.URL.Path {
		case "/user/data/games":
			if r.Header.Get("Authorization") != "Bearer access-token" {
				http.Error(w, "no token", http.StatusUnauthorized)
				return
			}
			if f.ownedStatus != 0 {
				w.WriteHeader(f.ownedStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"owned": f.owned})
		case "/products":
			f.lookups.Add(1)
			if f.failLookup {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			ids := strings.Split(r.URL.Query().Get("ids"), ",")
			if len(ids) > 50 {
				http.Error(w, "too many ids", http.StatusBadRequest)
				return
			}
			out := []map[string]any{}
			for _, s := range ids {
				id, err := strconv.ParseInt(s, 10, 64)
				if err != nil {
					http.Error(w, "bad id", http.StatusBadRequest)
					return
				}
				if p, ok := f.products[id]; ok {
					out = append(out, p)
				}
			}
			_ = json.NewEncoder(w).Encode(out)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// catalogueProduct is a products?ids= entry. dlcs nil is GOG's empty [].
func catalogueProduct(id int64, title, gameType string, dlcs ...int64) map[string]any {
	p := map[string]any{
		"id": id, "title": title, "game_type": gameType, "dlcs": []any{},
		"content_system_compatibility": map[string]bool{"windows": true, "osx": false, "linux": false},
	}
	if len(dlcs) > 0 {
		list := make([]map[string]any, 0, len(dlcs))
		for _, d := range dlcs {
			list = append(list, map[string]any{"id": d})
		}
		p["dlcs"] = map[string]any{"products": list}
	}
	return p
}

func ownedExtras(t *testing.T, f *fakeCatalogue) ([]storefrontadapter.OwnedExtra, error) {
	t.Helper()
	srv := f.server(t)
	return gog.NewClientWithURLs(srv.URL, srv.URL).GetOwnedExtras(context.Background(), "access-token")
}

// A DLC's parent is the owned game that lists it, never a pack that bundles
// it; games, packs and products GOG no longer knows are not Owned extras.
func TestGetOwnedExtras_DLCUnderTheGameThatListsIt(t *testing.T) {
	f := &fakeCatalogue{
		owned: []int64{10, 11, 20, 30, 99},
		products: map[int64]map[string]any{
			10: catalogueProduct(10, "Cyberpunk 2077", "game", 11),
			11: catalogueProduct(11, "Cyberpunk 2077: Phantom Liberty", "dlc"),
			20: catalogueProduct(20, "Cyberpunk 2077: Ultimate Edition", "pack", 11),
			30: catalogueProduct(30, "Some Other Game", "game"),
			// 99 is owned but unknown to the lookup.
		},
	}
	got, err := ownedExtras(t, f)
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	want := []storefrontadapter.OwnedExtra{{
		ExternalID: "11", Title: "Cyberpunk 2077: Phantom Liberty",
		Platforms:        []string{"pc-windows"},
		ParentExternalID: "10", ParentTitle: "Cyberpunk 2077",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("extras:\n got %+v\nwant %+v", got, want)
	}
}

// The calls do not grow with the library page by page: one owned list, then
// one lookup per 50 owned products.
func TestGetOwnedExtras_LooksUpFiftyAtATime(t *testing.T) {
	f := &fakeCatalogue{products: map[int64]map[string]any{}}
	for id := int64(1); id <= 150; id++ {
		f.owned = append(f.owned, id)
		f.products[id] = catalogueProduct(id, "Game "+strconv.FormatInt(id, 10), "game")
	}
	f.products[150] = catalogueProduct(150, "Late DLC", "dlc")
	f.products[1] = catalogueProduct(1, "Game 1", "game", 150)

	got, err := ownedExtras(t, f)
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if len(got) != 1 || got[0].ExternalID != "150" || got[0].ParentExternalID != "1" {
		t.Errorf("extras = %+v, want DLC 150 under game 1", got)
	}
	if n := f.requests.Load(); n != 4 {
		t.Errorf("requests = %d, want 4 (owned list + 3 lookups)", n)
	}
}

// Several owned games may list the same DLC; every sync picks the lowest ID.
func TestGetOwnedExtras_LowestListingGameIsParent(t *testing.T) {
	f := &fakeCatalogue{
		owned: []int64{50, 7, 11},
		products: map[int64]map[string]any{
			50: catalogueProduct(50, "Game GOTY", "game", 11),
			7:  catalogueProduct(7, "Game", "game", 11),
			11: catalogueProduct(11, "Expansion", "dlc"),
		},
	}
	got, err := ownedExtras(t, f)
	if err != nil {
		t.Fatalf("GetOwnedExtras: %v", err)
	}
	if len(got) != 1 || got[0].ParentExternalID != "7" || got[0].ParentTitle != "Game" {
		t.Errorf("extras = %+v, want DLC 11 under game 7", got)
	}
}

// A failed call fails the list: the sync would remove every extra missing
// from a partial one.
func TestGetOwnedExtras_FailedCallIsAnError(t *testing.T) {
	t.Run("lookup", func(t *testing.T) {
		f := &fakeCatalogue{owned: []int64{1}, products: map[int64]map[string]any{}, failLookup: true}
		if got, err := ownedExtras(t, f); err == nil {
			t.Fatalf("got %+v, want an error", got)
		}
	})
	t.Run("owned list", func(t *testing.T) {
		f := &fakeCatalogue{ownedStatus: http.StatusBadGateway}
		if got, err := ownedExtras(t, f); err == nil {
			t.Fatalf("got %+v, want an error", got)
		}
		if f.lookups.Load() != 0 {
			t.Error("looked products up after the owned list failed")
		}
	})
	t.Run("expired sign-in", func(t *testing.T) {
		f := &fakeCatalogue{ownedStatus: http.StatusUnauthorized}
		if _, err := ownedExtras(t, f); !errors.Is(err, gog.ErrGOGAuthExpired) {
			t.Fatalf("err = %v, want ErrGOGAuthExpired", err)
		}
	})
}
