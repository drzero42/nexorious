package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/config"
	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
)

// steamServer answers every appdetails and achievements request with success.
func steamServer(t *testing.T) steamsvc.Options {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/appdetails" {
			_, _ = w.Write([]byte(`{"730":{"success":true,"data":{"platforms":{"windows":true}}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"playerstats":{"success":true,"achievements":[]}}`))
	}))
	t.Cleanup(srv.Close)
	return steamsvc.Options{HTTPClient: srv.Client(), WebAPIBase: srv.URL, StoreBase: srv.URL}
}

// appDetailsWithin calls appdetails n times with a 100ms budget each and
// reports how many calls the rate limit let through in time.
func appDetailsWithin(t *testing.T, c *steamsvc.Client, n int) int {
	t.Helper()
	passed := 0
	for range n {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		_, err := c.GetAppDetailsPlatforms(ctx, 730)
		cancel()
		if err == nil {
			passed++
		}
	}
	return passed
}

// With no Steam settings, Steam calls are limited to 5 a second with a burst
// of 1: the second call would wait 200ms.
func TestSteamClientDefaultLimit(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("DB_ENCRYPTION_KEY", "unused-key")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := newSteamClient(cfg, nil, steamServer(t))
	if got := appDetailsWithin(t, c, 2); got != 1 {
		t.Errorf("%d of 2 calls passed within 100ms, want 1", got)
	}
}

// STEAM_REQUESTS_PER_SECOND and STEAM_BURST_CAPACITY reach the limiter, with
// either backend, and achievements draw from their own bucket.
func TestSteamClientConfiguredLimit(t *testing.T) {
	for _, backend := range []string{"local", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			truncateAllTables(t)
			cfg := &config.Config{SteamRequestsPerSecond: 0.01, SteamBurstCapacity: 3, RateLimiterBackend: backend}
			c := newSteamClient(cfg, testDB, steamServer(t))
			if got := appDetailsWithin(t, c, 4); got != 3 {
				t.Errorf("%d of 4 calls passed within 100ms, want the burst of 3", got)
			}
			if _, _, _, err := c.GetPlayerAchievements(context.Background(), "key", "id", 730); err != nil {
				t.Errorf("achievements after the general burst: %v, want their own bucket", err)
			}
		})
	}
}
