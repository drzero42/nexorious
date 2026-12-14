package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// fakeSteamClient answers connecting; it builds no library adapter.
type fakeSteamClient struct {
	SteamClient
	summary         *steamsvc.SteamPlayerSummary
	err             error
	calls           int
	apiKey, steamID string
}

func (f *fakeSteamClient) GetPlayerSummaries(_ context.Context, apiKey, steamID string) (*steamsvc.SteamPlayerSummary, error) {
	f.calls++
	f.apiKey, f.steamID = apiKey, steamID
	return f.summary, f.err
}

const (
	validSteamID  = "76561198012345678"
	validSteamKey = "AABBCCDD00112233445566778899AABB"
)

func TestConnectSteamRejects(t *testing.T) {
	public := &steamsvc.SteamPlayerSummary{PersonaName: "Ana", CommunityVisibilityState: 3}
	for _, tc := range []struct {
		name      string
		steamID   string
		key       string
		client    fakeSteamClient
		want      error
		wantCalls int
	}{
		{name: "steam id is not a SteamID64", steamID: "12345", key: validSteamKey, client: fakeSteamClient{summary: public}, want: ErrInvalidSteamID},
		{name: "key is not 32 hex digits", steamID: validSteamID, key: "tooshort", client: fakeSteamClient{summary: public}, want: ErrInvalidSteamAPIKey},
		{name: "no such player", steamID: validSteamID, key: validSteamKey, client: fakeSteamClient{}, want: ErrInvalidSteamID, wantCalls: 1},
		{name: "profile is private", steamID: validSteamID, key: validSteamKey, client: fakeSteamClient{summary: &steamsvc.SteamPlayerSummary{PersonaName: "Ana", CommunityVisibilityState: 1}}, want: ErrSteamPrivateProfile, wantCalls: 1},
		{name: "rate limited", steamID: validSteamID, key: validSteamKey, client: fakeSteamClient{err: fmt.Errorf("get summaries: %w", steamsvc.ErrRateLimited)}, want: ErrSteamRateLimited, wantCalls: 1},
		{name: "steam rejects the key", steamID: validSteamID, key: validSteamKey, client: fakeSteamClient{err: fmt.Errorf("get summaries: %w", steamsvc.ErrAPIKeyRejected)}, want: ErrInvalidSteamAPIKey, wantCalls: 1},
		{name: "steam unreachable", steamID: validSteamID, key: validSteamKey, client: fakeSteamClient{err: errors.New(`Get "https://api.steampowered.com/?key=` + validSteamKey + `": dial tcp: timeout`)}, want: ErrSteamUnavailable, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			truncateAllTables(t)
			userID := seedUser(t)
			client := tc.client
			conns := NewConnections(testDB, testEncrypter(t), Clients{Steam: &client})

			_, err := conns.ConnectSteam(context.Background(), userID, tc.steamID, tc.key)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), tc.key) {
				t.Errorf("err %q carries the Web API key", err)
			}
			if client.calls != tc.wantCalls {
				t.Errorf("Steam called %d times, want %d", client.calls, tc.wantCalls)
			}
			if st, err := conns.Status(context.Background(), userID, "steam"); err != nil || st.Connected {
				t.Errorf("status = %+v, %v; want nothing stored", st, err)
			}
		})
	}
}

func TestConnectSteamStoresTheSignIn(t *testing.T) {
	truncateAllTables(t)
	userID := seedUser(t)
	client := &fakeSteamClient{summary: &steamsvc.SteamPlayerSummary{PersonaName: "Ana", CommunityVisibilityState: 3}}
	conns := NewConnections(testDB, testEncrypter(t), Clients{Steam: client})
	ctx := context.Background()

	name, err := conns.ConnectSteam(ctx, userID, validSteamID, validSteamKey)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if name != "Ana" {
		t.Errorf("name = %q, want Ana", name)
	}
	if client.apiKey != validSteamKey || client.steamID != validSteamID {
		t.Errorf("Steam asked with key %q id %q", client.apiKey, client.steamID)
	}
	loaded, err := conns.Load(ctx, userID, "steam")
	if err != nil {
		t.Fatal(err)
	}
	var got SteamCredentials
	if err := json.Unmarshal(loaded.Plaintext, &got); err != nil {
		t.Fatal(err)
	}
	if want := (SteamCredentials{WebAPIKey: validSteamKey, SteamID: validSteamID, DisplayName: "Ana"}); got != want {
		t.Errorf("stored %+v, want %+v", got, want)
	}
}

// countingLimiter counts the waits on it and never blocks.
type countingLimiter struct{ waits atomic.Int32 }

func (l *countingLimiter) Wait(context.Context) error {
	l.waits.Add(1)
	return nil
}

// Two users' Steam syncs run on the one Steam client the server gives
// Connections, so they draw from one rate limit.
func TestSteamAdaptersShareTheClientsLimiter(t *testing.T) {
	truncateAllTables(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/appdetails" {
			_, _ = w.Write([]byte(`{"730":{"success":true,"data":{"platforms":{"windows":true}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"game_count":1,"games":[{"appid":730,"name":"Counter-Strike 2","playtime_forever":60}]}}`))
	}))
	t.Cleanup(srv.Close)
	general, achievements := &countingLimiter{}, &countingLimiter{}
	client := steamsvc.NewClient(steamsvc.Options{Limiter: general, AchievementsLimiter: achievements, HTTPClient: srv.Client(), WebAPIBase: srv.URL, StoreBase: srv.URL})
	conns := NewConnections(testDB, testEncrypter(t), Clients{Steam: client})
	ctx := context.Background()

	for range 2 {
		userID := seedUser(t)
		if err := conns.Store(ctx, userID, "steam", SteamCredentials{WebAPIKey: validSteamKey, SteamID: validSteamID}); err != nil {
			t.Fatal(err)
		}
		adapter, err := conns.AdapterFactory()(ctx, "steam", syncConfig(t, userID, "steam"))
		if err != nil {
			t.Fatalf("factory: %v", err)
		}
		if err := adapter.GetLibrary(ctx, 10, func([]storefrontadapter.ExternalGameEntry) error { return nil }); err != nil {
			t.Fatalf("library: %v", err)
		}
	}
	// Each sync reads one game: one appdetails and one achievements call.
	if g, a := general.waits.Load(), achievements.waits.Load(); g != 2 || a != 2 {
		t.Errorf("the client's limiters were waited on %d (general) and %d (achievements) times, want 2 each", g, a)
	}
}
