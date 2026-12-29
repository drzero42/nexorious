package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/clicfg"
)

// serveSyncConfigs registers the GET /api/sync/config handler that
// clientops.ResolveStorefront relies on, advertising the given storefront slugs.
func serveSyncConfigs(mux *http.ServeMux, slugs ...string) {
	mux.HandleFunc("/api/sync/config", func(w http.ResponseWriter, _ *http.Request) {
		configs := make([]map[string]any, len(slugs))
		for i, s := range slugs {
			configs[i] = map[string]any{
				"id": "sc-" + s, "storefront": s, "frequency": "daily", "connected": true,
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"configs": configs, "total": len(configs)})
	})
}

func TestSyncConnectSteam(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "steam")
	mux.HandleFunc("/api/sync/steam/connection", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["steam_id"] != "76561198000000001" {
			t.Errorf("steam_id = %v", body["steam_id"])
		}
		if body["web_api_key"] != "DEADBEEF" {
			t.Errorf("web_api_key = %v", body["web_api_key"])
		}
		_ = json.NewEncoder(w).Encode(connection("bob"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// non-TTY: no prompting
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "steam", "--steam-id", "76561198000000001", "--api-key", "DEADBEEF")
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, out)
	}
	if !strings.Contains(out, "bob") {
		t.Fatalf("output = %q, want it to mention the username", out)
	}
}

func TestSyncConnectPSN(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "playstation-store")
	mux.HandleFunc("/api/sync/playstation-store/connection", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["npsso_token"] != "tok-123" {
			t.Errorf("npsso_token = %v", body["npsso_token"])
		}
		_ = json.NewEncoder(w).Encode(connection("psnuser"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "playstation-store", "--npsso", "tok-123")
	if err != nil {
		t.Fatalf("connect psn: %v\n%s", err, out)
	}
	if !strings.Contains(out, "psnuser") {
		t.Fatalf("output = %q", out)
	}
}

// connection is a successful connect's answer, the one shape every
// storefront answers with.
func connection(account string) map[string]any {
	return map[string]any{"connected": true, "credentials_error": false, "account": account, "disabled": false}
}

// A refused sign-in is an error, whether the server answers it with an error
// code or, as an older server did for Steam, with 200 and no connected: true.
func TestSyncConnectSteamInvalid(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    map[string]any
		wantErr string
	}{
		{"error code", http.StatusBadRequest, map[string]any{"code": "invalid_steam_api_key", "message": "Steam did not accept that Web API key"}, "Steam did not accept that Web API key"},
		{"older server's 200", http.StatusOK, map[string]any{"valid": false, "error": "invalid_api_key"}, "did not report the storefront as connected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			serveSyncConfigs(mux, "steam")
			mux.HandleFunc("/api/sync/steam/connection", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(tc.body)
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			out, err := runNexctl(t, srv.URL, "", "sync", "connect", "steam", "--steam-id", "76561198000000001", "--api-key", "BADKEY")
			if err == nil {
				t.Fatalf("expected an error, got nil\n%s", out)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
			}
			if strings.Contains(out, "connected") {
				t.Fatalf("must not print success on rejection: %q", out)
			}
		})
	}
}

func TestSyncConnectMissingFlagOffTTY(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "steam")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// non-TTY: must error, not hang
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "steam", "--steam-id", "76561198000000001")
	if err == nil {
		t.Fatalf("expected error for missing --api-key, got nil\n%s", out)
	}
	if !strings.Contains(err.Error(), "--api-key") {
		t.Fatalf("error = %v, want it to mention --api-key", err)
	}
}

func TestSyncDisconnect(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "steam")
	var deleted bool
	mux.HandleFunc("/api/sync/steam/connection", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "sync", "disconnect", "steam", "-y")
	if err != nil {
		t.Fatalf("disconnect: %v\n%s", err, out)
	}
	if !deleted {
		t.Fatal("DELETE not received")
	}
	if !strings.Contains(out, "disconnected steam") {
		t.Fatalf("output = %q", out)
	}
}

func TestSyncDisconnectAbortsWithoutYes(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "steam")
	var deleted bool
	mux.HandleFunc("/api/sync/steam/connection", func(w http.ResponseWriter, _ *http.Request) {
		deleted = true
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// non-TTY, no -y: must abort
	out, err := runNexctl(t, srv.URL, "", "sync", "disconnect", "steam")
	if err != nil {
		t.Fatalf("disconnect abort: unexpected error %v", err)
	}
	if deleted {
		t.Fatal("DELETE must not be sent when not confirmed")
	}
	if !strings.Contains(out, "Aborted.") {
		t.Fatalf("output = %q, want Aborted.", out)
	}
}

func TestSyncConnectAmazonGamesFinish(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "amazon-games")
	mux.HandleFunc("/api/sync/amazon-games/connection/login", func(http.ResponseWriter, *http.Request) {
		t.Error("an attempt id was given; no new sign-in should start")
	})
	mux.HandleFunc("/api/sync/amazon-games/connection", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["attempt_id"] != "att-1" || body["redirect_url"] != "https://www.amazon.com/?openid.oa2.authorization_code=AN1" {
			t.Errorf("body = %v", body)
		}
		_ = json.NewEncoder(w).Encode(connection("Ama"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "amazon-games", "--attempt-id", "att-1", "--redirect-url", "https://www.amazon.com/?openid.oa2.authorization_code=AN1")
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, out)
	}
	if !strings.Contains(out, "connected amazon-games as Ama") {
		t.Fatalf("output = %q", out)
	}
}

func TestSyncConnectAmazonGamesStartOffTTY(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "amazon-games")
	started := false
	mux.HandleFunc("/api/sync/amazon-games/connection/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		started = true
		_ = json.NewEncoder(w).Encode(map[string]any{"attempt_id": "att-9", "login_url": "https://amazon.com/ap/signin?x=9"})
	})
	mux.HandleFunc("/api/sync/amazon-games/connection", func(http.ResponseWriter, *http.Request) {
		t.Error("nothing to finish with off a TTY; no PUT expected")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "amazon-games")
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, out)
	}
	if !started {
		t.Fatal("sign-in not started")
	}
	for _, want := range []string{"https://amazon.com/ap/signin?x=9", "--attempt-id att-9"} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q, want it to contain %q", out, want)
		}
	}
}

// Started against a profile that is not the current one, the printed finish
// command must name that profile: the attempt exists only on its server.
func TestSyncConnectAmazonGamesStartKeepsProfile(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "amazon-games")
	mux.HandleFunc("/api/sync/amazon-games/connection/login", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"attempt_id": "att-9", "login_url": "https://amazon.com/ap/signin?x=9"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	seedProfile(t, "http://127.0.0.1:1") // the current profile points elsewhere
	cfg, err := clicfg.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.SetProfile("home", clicfg.Profile{URL: srv.URL, Username: "alice", Key: "k", KeyID: "key-2"})
	if err := clicfg.Save(cfg); err != nil {
		t.Fatal(err)
	}

	out, err := runNexctl(t, "", "", "--profile", "home", "sync", "connect", "amazon-games")
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, out)
	}
	if !strings.Contains(out, "nexctl --profile 'home' sync connect amazon-games --attempt-id att-9") {
		t.Errorf("output = %q, want the finish command to name the profile", out)
	}
}

func TestSyncConnectAmazonGamesRedirectWithoutAttempt(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "amazon-games")
	mux.HandleFunc("/api/sync/amazon-games/", func(http.ResponseWriter, *http.Request) {
		t.Error("no request expected")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	_, err := runNexctl(t, srv.URL, "", "sync", "connect", "amazon-games", "--redirect-url", "https://www.amazon.com/?x=1")
	if err == nil || !strings.Contains(err.Error(), "--attempt-id") {
		t.Fatalf("err = %v, want it to ask for --attempt-id", err)
	}
}

// Off a terminal nothing can wait for the code, so connect prints it with
// the command that finishes the sign-in.
func TestSyncConnectMicrosoftStoreStartOffTTY(t *testing.T) {
	mux := http.NewServeMux()
	serveSyncConfigs(mux, "microsoft-store")
	mux.HandleFunc("/api/sync/microsoft-store/connection/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"attempt_id": "att-9", "user_code": "ABCD1234", "verification_uri": "https://www.microsoft.com/link",
			"expires_in": 900, "interval": 5,
		})
	})
	mux.HandleFunc("/api/sync/microsoft-store/connection", func(http.ResponseWriter, *http.Request) {
		t.Error("the code cannot have been entered yet; no PUT expected")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out, err := runNexctl(t, srv.URL, "", "sync", "connect", "microsoft-store")
	if err != nil {
		t.Fatalf("connect: %v\n%s", err, out)
	}
	for _, want := range []string{"https://www.microsoft.com/link", "ABCD1234", "within 15 minutes", "nexctl sync connect microsoft-store --attempt-id att-9"} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q, want it to contain %q", out, want)
		}
	}
}

func TestSyncConnectMicrosoftStoreFinish(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    map[string]any
		wantOut string
		wantErr string
	}{
		{"connected", http.StatusOK, connection("Player One"), "connected microsoft-store as Player One", ""},
		{"code not entered yet", http.StatusAccepted, map[string]any{"pending": true}, "", "has not been entered yet"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			serveSyncConfigs(mux, "microsoft-store")
			mux.HandleFunc("/api/sync/microsoft-store/connection/login", func(http.ResponseWriter, *http.Request) {
				t.Error("an attempt id was given; no new sign-in should start")
			})
			mux.HandleFunc("/api/sync/microsoft-store/connection", func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				if r.Method != http.MethodPut || body["attempt_id"] != "att-1" {
					t.Errorf("request = %s %v", r.Method, body)
				}
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(tc.body)
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			out, err := runNexctl(t, srv.URL, "", "sync", "connect", "microsoft-store", "--attempt-id", "att-1")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !strings.Contains(out, tc.wantOut) {
				t.Fatalf("out = %q, err = %v", out, err)
			}
		})
	}
}
