package playstationstore

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

func TestFetchPlayHistory_HappyPath(t *testing.T) {
	type responseBody struct {
		Titles []struct {
			TitleID      string `json:"titleId"`
			Name         string `json:"name"`
			Category     string `json:"category"`
			Service      string `json:"service"`
			PlayDuration string `json:"playDuration"`
		} `json:"titles"`
		NextOffset     int `json:"nextOffset"`
		TotalItemCount int `json:"totalItemCount"`
	}

	// 3 titles: PS5 owned, PS4 PS Plus, pspc_game (excluded)
	// totalItemCount=2 so only 1 HTTP call is made (offset 0 + limit 200 >= 2)
	body := responseBody{
		Titles: []struct {
			TitleID      string `json:"titleId"`
			Name         string `json:"name"`
			Category     string `json:"category"`
			Service      string `json:"service"`
			PlayDuration string `json:"playDuration"`
		}{
			{TitleID: "PPSA07950_00", Name: "Call of Duty®", Category: "ps5_native_game", Service: "none(purchased)", PlayDuration: "PT340H46M13S"},
			{TitleID: "CUSA12345_00", Name: "Some PS4 Game", Category: "ps4_game", Service: "ps_plus_premium", PlayDuration: "PT12H30M00S"},
			{TitleID: "PCPC99999_00", Name: "PC Game", Category: "pspc_game", Service: "none(purchased)", PlayDuration: "PT5H"},
		},
		NextOffset:     0,
		TotalItemCount: 2,
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)

	result, err := c.fetchPlayHistory(context.Background(), "test-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(result))
	}

	ps5, ok := result["PPSA07950_00"]
	if !ok {
		t.Fatal("expected entry for PPSA07950_00")
	}
	if len(ps5.Platforms) == 0 || ps5.Platforms[0] != "playstation-5" {
		t.Errorf("expected Platforms[0]=playstation-5, got %v", ps5.Platforms)
	}
	const wantPS5 = 340 + 46.0/60.0
	if math.Abs(ps5.PlaytimeHours-wantPS5) > 1e-9 {
		t.Errorf("expected PlaytimeHours=%v, got %v", wantPS5, ps5.PlaytimeHours)
	}
	// Play history no longer classifies ownership — the owned endpoint is the
	// single source of truth (issue #753). It contributes playtime only.
	if ps5.OwnershipStatus != "" {
		t.Errorf("play history must not classify ownership, got %q", ps5.OwnershipStatus)
	}

	ps4, ok := result["CUSA12345_00"]
	if !ok {
		t.Fatal("expected entry for CUSA12345_00")
	}
	if len(ps4.Platforms) == 0 || ps4.Platforms[0] != "playstation-4" {
		t.Errorf("expected Platforms[0]=playstation-4, got %v", ps4.Platforms)
	}
	// Even a ps_plus service entry must not be classified by play history.
	if ps4.OwnershipStatus != "" {
		t.Errorf("play history must not classify ownership, got %q", ps4.OwnershipStatus)
	}

	// pspc_game entry must be excluded
	if _, ok := result["PCPC99999_00"]; ok {
		t.Error("expected pspc_game entry to be excluded")
	}
}

func TestFetchPlayHistory_Pagination(t *testing.T) {
	callCount := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		offset := r.URL.Query().Get("offset")

		type titleEntry struct {
			TitleID      string `json:"titleId"`
			Name         string `json:"name"`
			Category     string `json:"category"`
			Service      string `json:"service"`
			PlayDuration string `json:"playDuration"`
		}
		type respBody struct {
			Titles         []titleEntry `json:"titles"`
			NextOffset     int          `json:"nextOffset"`
			TotalItemCount int          `json:"totalItemCount"`
		}

		var body respBody
		if offset == "0" || offset == "" {
			body = respBody{
				Titles: []titleEntry{
					{TitleID: "PPSA00001_00", Name: "Game One", Category: "ps5_native_game", Service: "none(purchased)", PlayDuration: "PT10H"},
				},
				NextOffset:     200,
				TotalItemCount: 201,
			}
		} else {
			body = respBody{
				Titles: []titleEntry{
					{TitleID: "PPSA00002_00", Name: "Game Two", Category: "ps4_game", Service: "none(purchased)", PlayDuration: "PT5H"},
				},
				NextOffset:     0,
				TotalItemCount: 201,
			}
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	result, err := c.fetchPlayHistory(context.Background(), "test-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if callCount != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", callCount)
	}
	if len(result) != 2 {
		t.Errorf("expected 2 entries, got %d", len(result))
	}
}

func TestFetchPlayHistory_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)

	_, err := c.fetchPlayHistory(context.Background(), "test-token")
	if err == nil {
		t.Fatal("expected non-nil error for HTTP 503")
	}
}

func TestFetchPurchasedGames_HappyPath(t *testing.T) {
	body := `{"data":{"purchasedTitlesRetrieve":{"games":[
		{"titleId":"CUSA10410_00","name":"CODE VEIN","platform":"PS4","membership":"PS_PLUS"},
		{"titleId":"PPSA01234_00","name":"Demon's Souls","platform":"PS5","membership":"NONE"},
		{"titleId":"PCPC00001_00","name":"PC Game","platform":"PC","membership":"NONE"}
	]}}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)

	result, _, err := c.fetchPurchasedGames(context.Background(), "test-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 entries (PC excluded), got %d", len(result))
	}

	ps4, ok := result["CUSA10410_00"]
	if !ok {
		t.Fatal("expected entry for CUSA10410_00")
	}
	if len(ps4.Platforms) == 0 || ps4.Platforms[0] != "playstation-4" {
		t.Errorf("expected Platforms[0]=playstation-4, got %v", ps4.Platforms)
	}
	if ps4.OwnershipStatus != "subscription" {
		t.Errorf("expected OwnershipStatus=subscription, got %q", ps4.OwnershipStatus)
	}
	if ps4.PlaytimeHours != 0 {
		t.Errorf("expected PlaytimeHours=0, got %v", ps4.PlaytimeHours)
	}

	ps5, ok := result["PPSA01234_00"]
	if !ok {
		t.Fatal("expected entry for PPSA01234_00")
	}
	if len(ps5.Platforms) == 0 || ps5.Platforms[0] != "playstation-5" {
		t.Errorf("expected Platforms[0]=playstation-5, got %v", ps5.Platforms)
	}
	if ps5.OwnershipStatus != "owned" {
		t.Errorf("expected OwnershipStatus=owned, got %q", ps5.OwnershipStatus)
	}
}

func TestFetchPurchasedGames_GraphQLSchemaChanged(t *testing.T) {
	body := `{"data":{}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)

	_, _, err := c.fetchPurchasedGames(context.Background(), "test-token")
	if !errors.Is(err, ErrPSNGraphQLSchemaChanged) {
		t.Fatalf("expected ErrPSNGraphQLSchemaChanged, got %v", err)
	}
}

func TestFetchPurchasedGames_Pagination(t *testing.T) {
	callCount := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		var body string
		if callCount == 1 {
			body = `{"data":{"purchasedTitlesRetrieve":{"games":[
				{"titleId":"CUSA00001_00","name":"Game A","platform":"PS4","membership":"NONE"},
				{"titleId":"CUSA00002_00","name":"Game B","platform":"PS4","membership":"NONE"}
			]}}}`
		} else {
			body = `{"data":{"purchasedTitlesRetrieve":{"games":[
				{"titleId":"CUSA00003_00","name":"Game C","platform":"PS5","membership":"NONE"}
			]}}}`
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)
	c.SetGraphQLPageSize(2)
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	result, _, err := c.fetchPurchasedGames(context.Background(), "test-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if callCount != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", callCount)
	}
	if len(result) != 3 {
		t.Errorf("expected 3 total entries, got %d", len(result))
	}
}

func TestFetchPurchasedGames_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)

	_, _, err := c.fetchPurchasedGames(context.Background(), "test-token")
	if err == nil {
		t.Fatal("expected non-nil error for HTTP 500")
	}
	if errors.Is(err, ErrPSNGraphQLSchemaChanged) {
		t.Fatal("expected error to NOT be ErrPSNGraphQLSchemaChanged for HTTP 500")
	}
}

// ---------------------------------------------------------------------------
// applyPlaytimeToOwned — owned endpoint is authoritative; play history only
// contributes playtime for games already in the owned set.
// ---------------------------------------------------------------------------

func TestApplyPlaytimeToOwned_OwnedIsAuthoritative(t *testing.T) {
	owned := map[string]storefrontadapter.ExternalGameEntry{
		"DL1": {ExternalID: "DL1", Title: "Digital", Platforms: []string{"playstation-5"}, PlaytimeHours: 0, OwnershipStatus: "owned"},
	}
	played := map[string]storefrontadapter.ExternalGameEntry{
		"DISC1": {ExternalID: "DISC1", Title: "Disc Game", Platforms: []string{"playstation-4"}, PlaytimeHours: 5, OwnershipStatus: "owned"},
		"DL1":   {ExternalID: "DL1", Title: "Digital", Platforms: []string{"playstation-5"}, PlaytimeHours: 7, OwnershipStatus: "owned"},
	}
	result := applyPlaytimeToOwned(owned, played)
	if len(result) != 1 {
		t.Fatalf("expected 1 entry (owned only), got %d", len(result))
	}
	if result[0].ExternalID != "DL1" {
		t.Errorf("expected only the owned title DL1, got %q", result[0].ExternalID)
	}
}

func TestApplyPlaytimeToOwned_PlayHistoryOnlyTitleDropped(t *testing.T) {
	owned := map[string]storefrontadapter.ExternalGameEntry{}
	played := map[string]storefrontadapter.ExternalGameEntry{
		"DISC1": {ExternalID: "DISC1", Title: "Disc Game", Platforms: []string{"playstation-4"}, PlaytimeHours: 3, OwnershipStatus: "owned"},
	}
	result := applyPlaytimeToOwned(owned, played)
	if len(result) != 0 {
		t.Errorf("expected play-history-only title to be dropped, got %v", result)
	}
}

func TestApplyPlaytimeToOwned_PlaytimeEnrichedFromHistory(t *testing.T) {
	owned := map[string]storefrontadapter.ExternalGameEntry{
		"GAME1": {ExternalID: "GAME1", Platforms: []string{"playstation-4"}, PlaytimeHours: 0, OwnershipStatus: "owned"},
	}
	played := map[string]storefrontadapter.ExternalGameEntry{
		"GAME1": {ExternalID: "GAME1", Platforms: []string{"playstation-4"}, PlaytimeHours: 10, OwnershipStatus: "owned"},
	}
	result := applyPlaytimeToOwned(owned, played)
	if len(result) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(result))
	}
	if result[0].PlaytimeHours != 10 {
		t.Errorf("expected playtime enriched from play history (10), got %v", result[0].PlaytimeHours)
	}
}

func TestApplyPlaytimeToOwned_OwnedNeverPlayedHasZeroPlaytime(t *testing.T) {
	owned := map[string]storefrontadapter.ExternalGameEntry{
		"GAME1": {ExternalID: "GAME1", Platforms: []string{"playstation-4"}, PlaytimeHours: 0, OwnershipStatus: "owned"},
	}
	result := applyPlaytimeToOwned(owned, map[string]storefrontadapter.ExternalGameEntry{})
	if len(result) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(result))
	}
	if result[0].PlaytimeHours != 0 {
		t.Errorf("expected zero playtime for never-played owned game, got %v", result[0].PlaytimeHours)
	}
}

func TestApplyPlaytimeToOwned_ClassificationComesFromOwnedNotHistory(t *testing.T) {
	// Play history would classify GAME1 as subscription (ps_plus service); the
	// owned endpoint says it is owned outright. Classification must follow the
	// owned endpoint and ignore play history entirely.
	owned := map[string]storefrontadapter.ExternalGameEntry{
		"GAME1": {ExternalID: "GAME1", Platforms: []string{"playstation-4"}, PlaytimeHours: 0, OwnershipStatus: "owned"},
	}
	played := map[string]storefrontadapter.ExternalGameEntry{
		"GAME1": {ExternalID: "GAME1", Platforms: []string{"playstation-4"}, PlaytimeHours: 4, OwnershipStatus: "subscription"},
	}
	result := applyPlaytimeToOwned(owned, played)
	if len(result) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(result))
	}
	if result[0].OwnershipStatus != "owned" {
		t.Errorf("classification must come from owned endpoint (owned), got %q", result[0].OwnershipStatus)
	}
	if result[0].PlaytimeHours != 4 {
		t.Errorf("playtime should still be enriched from history (4), got %v", result[0].PlaytimeHours)
	}
}

// ---------------------------------------------------------------------------
// GetLibrary end-to-end (authFn injected)
// ---------------------------------------------------------------------------

func TestGetLibrary_OwnedOnly_DropsPlayHistoryOnlyTitles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			// DISC1 is played but not owned → must be dropped.
			// DL1 is both played and owned → kept, playtime enriched to 5h.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"titles": []map[string]any{
					{"titleId": "DISC1", "name": "Disc Game", "category": "ps4_game", "service": "none(purchased)", "playDuration": "PT3H"},
					{"titleId": "DL1", "name": "Digital Game", "category": "ps5_native_game", "service": "none(purchased)", "playDuration": "PT5H"},
				},
				"totalItemCount": 2,
			})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"purchasedTitlesRetrieve": map[string]any{
						"games": []map[string]any{
							{"titleId": "DL1", "name": "Digital Game", "platform": "PS5", "membership": "NONE"},
						},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "test-token", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	var entries []storefrontadapter.ExternalGameEntry
	err := c.GetLibrary(context.Background(), "fake-npsso", 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		entries = append(entries, batch...)
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry (owned only), got %d: %v", len(entries), entries)
	}
	if entries[0].ExternalID != "DL1" {
		t.Errorf("expected only owned title DL1, got %q", entries[0].ExternalID)
	}
	if entries[0].PlaytimeHours != 5 {
		t.Errorf("expected owned title playtime enriched from history (5), got %v", entries[0].PlaytimeHours)
	}
}

func TestGetLibrary_PlayHistoryError_ReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "tok", nil })

	err := c.GetLibrary(context.Background(), "npsso", 10, func([]storefrontadapter.ExternalGameEntry) error { return nil })
	if err == nil {
		t.Fatal("expected error when gamelist endpoint fails, got nil")
	}
}

func TestGetLibrary_GraphQLSchemaChanged_ReturnsSentinel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "tok", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	err := c.GetLibrary(context.Background(), "npsso", 10, func([]storefrontadapter.ExternalGameEntry) error { return nil })
	if !errors.Is(err, ErrPSNGraphQLSchemaChanged) {
		t.Errorf("expected ErrPSNGraphQLSchemaChanged, got %v", err)
	}
}

// TestFetchPurchasedGames_RateLimiterWaitsBetweenPages covers the spec
// invariant from docs/sync.md § PSN: the adapter applies a conservative
// request delay between pages. With a 50ms-per-token limiter and 3 page
// fetches, the second and third calls each wait one token => total
// elapsed time must be >= 100ms.
func TestFetchPurchasedGames_RateLimiterWaitsBetweenPages(t *testing.T) {
	// Server emits 2 games per call for the first two calls and 1 game for
	// the third (so the < size condition breaks the loop after the third).
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		var body string
		if callCount < 3 {
			body = `{"data":{"purchasedTitlesRetrieve":{"games":[
				{"titleId":"CUSA00001_00","name":"Game A","platform":"PS5","membership":"NONE"},
				{"titleId":"CUSA00002_00","name":"Game B","platform":"PS5","membership":"NONE"}
			]}}}`
		} else {
			body = `{"data":{"purchasedTitlesRetrieve":{"games":[
				{"titleId":"CUSA00003_00","name":"Game C","platform":"PS5","membership":"NONE"}
			]}}}`
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)
	c.SetGraphQLPageSize(2)
	c.SetLimiter(rate.NewLimiter(rate.Every(50*time.Millisecond), 1))

	start := time.Now()
	if _, _, err := c.fetchPurchasedGames(context.Background(), "test-token"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	elapsed := time.Since(start)

	if callCount != 3 {
		t.Fatalf("expected 3 HTTP calls, got %d", callCount)
	}
	// First call passes through immediately (bucket starts full); the next
	// two each wait ~50ms => >= 100ms total.
	if elapsed < 100*time.Millisecond {
		t.Errorf("expected elapsed >= 100ms, got %v (limiter not consulted between pages?)", elapsed)
	}
}

// TestGetLibrary_NotAGame: a PS5 title every one of whose game entitlements
// says isGame false is left out; a title whose entitlement lacks isGame, or
// has another one saying true, is kept. A title whose name says it is not a
// game is kept but marked NotAGame (#2100).
func TestGetLibrary_NotAGame(t *testing.T) {
	var entitlementQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"purchasedTitlesRetrieve": map[string]any{"games": []map[string]any{
					{"titleId": "PPSA00001_00", "name": "DIGITAL CONTENT VIEWER", "platform": "PS5", "membership": "NONE"},
					{"titleId": "PPSA00002_00", "name": "Baldur's Gate 3", "platform": "PS5", "membership": "NONE"},
					{"titleId": "PPSA00003_00", "name": "Borderlands 4", "platform": "PS5", "membership": "NONE"},
					{"titleId": "PPSA00004_00", "name": "Two Entitlements", "platform": "PS5", "membership": "NONE"},
					{"titleId": "CUSA00005_00", "name": "The Art of Horizon Zero Dawn™", "platform": "PS4", "membership": "NONE"},
					{"titleId": "CUSA00006_00", "name": "YouTube", "platform": "PS4", "membership": "NONE"},
				}}},
			})
		case strings.HasPrefix(r.URL.Path, "/api/entitlement"):
			entitlementQueries = append(entitlementQueries, r.URL.RawQuery)
			if r.URL.Query().Get("gameMetaPackageType") != "PSGD" {
				_, _ = w.Write([]byte(`{"totalResults":0,"entitlements":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"totalResults":5,"entitlements":[
				{"id":"E1","activeFlag":true,"isGame":false,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00001_00"}},
				{"id":"E2","activeFlag":true,"isGame":true,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00002_00"}},
				{"id":"E3","activeFlag":true,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00003_00"}},
				{"id":"E4a","activeFlag":true,"isGame":false,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00004_00"}},
				{"id":"E4b","activeFlag":true,"isGame":true,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00004_00"}}
			]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "test-token", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	got := map[string]bool{} // ExternalID → NotAGame
	err := c.GetLibrary(context.Background(), "fake-npsso", 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e.NotAGame
		}
		return nil
	})
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	want := map[string]bool{
		"PPSA00002_00": false,
		"PPSA00003_00": false,
		"PPSA00004_00": false,
		"CUSA00005_00": true,
		"CUSA00006_00": true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("library (ExternalID → NotAGame) = %v, want %v", got, want)
	}
	if !slices.ContainsFunc(entitlementQueries, func(q string) bool { return strings.Contains(q, "gameMetaPackageType=PSGD") }) {
		t.Errorf("entitlements queries %q do not ask for PS5 games", entitlementQueries)
	}
}

// A title carries the other names the store gives the copy (#2131): the
// title name and the name of the product that granted it, read from the game
// entitlement the purchased list names, on PS4 and PS5. A title whose
// entitlement is not found carries none. The names are real ones.
func TestGetLibrary_TitleAndProductNames(t *testing.T) {
	var entitlementQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"purchasedTitlesRetrieve": map[string]any{"games": []map[string]any{
					{"titleId": "CUSA11454_00", "entitlementId": "EP4040-CUSA11454_00-CONTROLULTIMATE0", "name": "Control", "platform": "PS4", "membership": "NONE"},
					{"titleId": "PPSA03208_00", "entitlementId": "EP9000-PPSA03208_00-GHOSTSHIP0000000", "name": "Ghost of Tsushima", "platform": "PS5", "membership": "NONE"},
					{"titleId": "CUSA00001_00", "entitlementId": "EP0001-CUSA00001_00-MISSING000000000", "name": "No Entitlement", "platform": "PS4", "membership": "NONE"},
				}}},
			})
		case strings.HasPrefix(r.URL.Path, "/api/entitlement"):
			entitlementQueries = append(entitlementQueries, r.URL.RawQuery)
			switch r.URL.Query().Get("gameMetaPackageType") {
			case "PS4GD":
				_, _ = w.Write([]byte(`{"totalResults":1,"entitlements":[
					{"id":"EP4040-CUSA11454_00-CONTROLULTIMATE0","activeFlag":true,"gameMeta":{"name":"Control","packageType":"PS4GD"},
					 "titleMeta":{"titleId":"CUSA11454_00","name":"Control"},"productMeta":{"name":"CONTROL Ultimate Edition"}}]}`))
			case "PSGD":
				// Another entitlement of the same title, which the purchased
				// list does not name, lends its names to no title.
				_, _ = w.Write([]byte(`{"totalResults":2,"entitlements":[
					{"id":"EP9000-PPSA03208_00-GHOSTSHIP0000000","activeFlag":true,"isGame":true,"gameMeta":{"name":"Ghost of Tsushima","packageType":"PSGD"},
					 "titleMeta":{"titleId":"PPSA03208_00","name":"Ghost of Tsushima DIRECTOR’S CUT"},"productMeta":{"name":"Ghost of Tsushima: Legends"}},
					{"id":"EP9000-PPSA03208_00-GHOSTDIRECTORPS5","activeFlag":true,"isGame":true,"gameMeta":{"name":"Ghost of Tsushima","packageType":"PSGD"},
					 "titleMeta":{"titleId":"PPSA03208_00","name":"Ghost of Tsushima DIRECTOR’S CUT"},"productMeta":{"name":"Ghost of Tsushima DIRECTOR’S CUT"}}]}`))
			default:
				_, _ = w.Write([]byte(`{"totalResults":0,"entitlements":[]}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "test-token", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	got := map[string]map[string]string{}
	err := c.GetLibrary(context.Background(), "fake-npsso", 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e.SourceMetadata
		}
		return nil
	})
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	want := map[string]map[string]string{
		"CUSA11454_00": {storefrontadapter.MetaTitleName: "Control", storefrontadapter.MetaProductName: "CONTROL Ultimate Edition"},
		"PPSA03208_00": {storefrontadapter.MetaTitleName: "Ghost of Tsushima DIRECTOR’S CUT", storefrontadapter.MetaProductName: "Ghost of Tsushima: Legends"},
		"CUSA00001_00": nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("library (ExternalID → names) = %v, want %v", got, want)
	}
	for _, q := range entitlementQueries {
		if !strings.Contains(q, "productMeta") {
			t.Errorf("entitlements query %q does not ask for productMeta", q)
		}
	}
}

// The PS4 and PS5 game entitlements are read apart: when the PS4 read fails,
// a PS5 title the store says is not a game is still left out (#2100).
func TestGetLibrary_PS4EntitlementsFailureKeepsThePS5Answer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"purchasedTitlesRetrieve": map[string]any{"games": []map[string]any{
					{"titleId": "PPSA00001_00", "entitlementId": "E1", "name": "DIGITAL CONTENT VIEWER", "platform": "PS5", "membership": "NONE"},
					{"titleId": "PPSA00002_00", "entitlementId": "E2", "name": "Baldur's Gate 3", "platform": "PS5", "membership": "NONE"},
				}}},
			})
		case strings.HasPrefix(r.URL.Path, "/api/entitlement") && r.URL.Query().Get("gameMetaPackageType") == "PSGD":
			_, _ = w.Write([]byte(`{"totalResults":2,"entitlements":[
				{"id":"E1","activeFlag":true,"isGame":false,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00001_00"}},
				{"id":"E2","activeFlag":true,"isGame":true,"gameMeta":{"packageType":"PSGD"},"titleMeta":{"titleId":"PPSA00002_00","name":"Baldur's Gate 3"},"productMeta":{"name":"Baldur's Gate 3"}}]}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "test-token", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	got := map[string]string{} // ExternalID → title name
	err := c.GetLibrary(context.Background(), "fake-npsso", 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		for _, e := range batch {
			got[e.ExternalID] = e.SourceMetadata[storefrontadapter.MetaTitleName]
		}
		return nil
	})
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if want := map[string]string{"PPSA00002_00": "Baldur's Gate 3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("library (ExternalID → title name) = %v, want %v", got, want)
	}
}

// TestGetLibrary_EntitlementsFailureKeepsEveryTitle: the isGame lookup is
// best effort; when it fails, no title is left out.
func TestGetLibrary_EntitlementsFailureKeepsEveryTitle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/gamelist"):
			_ = json.NewEncoder(w).Encode(map[string]any{"titles": []any{}, "totalItemCount": 0})
		case strings.HasPrefix(r.URL.Path, "/api/graphql"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"purchasedTitlesRetrieve": map[string]any{"games": []map[string]any{
					{"titleId": "PPSA00001_00", "name": "DIGITAL CONTENT VIEWER", "platform": "PS5", "membership": "NONE"},
				}}},
			})
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGamelistURL(srv.URL)
	c.SetGraphQLURL(srv.URL)
	c.SetAuthFn(func(_ context.Context, _ string) (string, error) { return "test-token", nil })
	c.SetLimiter(rate.NewLimiter(rate.Inf, 1))

	n := 0
	err := c.GetLibrary(context.Background(), "fake-npsso", 10, func(batch []storefrontadapter.ExternalGameEntry) error {
		n += len(batch)
		return nil
	})
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	if n != 1 {
		t.Errorf("got %d titles, want 1", n)
	}
}

// A PS Plus title the account no longer has (isActive false) is no longer
// owned; an active one is a subscription. A bought title stays owned when it
// is inactive: the only inactive bought titles seen are pre-orders. A title
// without isActive counts as active, so a dropped field never marks the
// whole PS Plus catalogue lapsed (#2103).
func TestFetchPurchasedGames_LapsedPSPlus(t *testing.T) {
	body := `{"data":{"purchasedTitlesRetrieve":{"games":[
		{"titleId":"PPSA00001_00","name":"Lapsed","platform":"PS5","membership":"PS_PLUS","isActive":false},
		{"titleId":"PPSA00002_00","name":"Active","platform":"PS5","membership":"PS_PLUS","isActive":true},
		{"titleId":"PPSA00003_00","name":"Pre-order","platform":"PS5","membership":"NONE","isActive":false,"isPreOrder":true},
		{"titleId":"PPSA00004_00","name":"No field","platform":"PS5","membership":"PS_PLUS"}
	]}}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetGraphQLURL(srv.URL)

	result, _, err := c.fetchPurchasedGames(context.Background(), "test-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]enum.OwnershipStatus{
		"PPSA00001_00": enum.OwnershipNoLongerOwned,
		"PPSA00002_00": enum.OwnershipSubscription,
		"PPSA00003_00": enum.OwnershipOwned,
		"PPSA00004_00": enum.OwnershipSubscription,
	}
	for id, w := range want {
		if got := result[id].OwnershipStatus; got != w {
			t.Errorf("%s: OwnershipStatus = %q, want %q", id, got, w)
		}
	}
}
