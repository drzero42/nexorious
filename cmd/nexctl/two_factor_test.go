package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/clicfg"
)

// twoFactorServer asks for a code after the password, and accepts only
// wantCode with the pending login it handed out.
func twoFactorServer(t *testing.T, wantCode string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/auth/setup/admin", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"two_factor_required": true, "pending_token": "pending-1"})
	})
	mux.HandleFunc("POST /api/auth/login/code", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["pending_token"] != "pending-1" || body["code"] != wantCode {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "that is not it"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session_id", Value: "sess-2fa"})
		_ = json.NewEncoder(w).Encode(map[string]string{"username": "alice"})
	})
	mux.HandleFunc("POST /api/auth/api-keys", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("session_id"); err != nil || c.Value != "sess-2fa" {
			t.Errorf("API key made without the session of the second step: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "key-1", "key": "nxr_minted"})
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "ok"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func storedKey(t *testing.T) string {
	t.Helper()
	cfg, err := clicfg.Load()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := cfg.CurrentProfile()
	return p.Key
}

// The code is prompted for, also when the password comes from the environment,
// which must not be taken for the code.
func TestAccountLogin_PromptsForTheCode(t *testing.T) {
	for _, code := range []string{"123456", "ABCD-EFGH-IJKL-MNOP"} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("NEXORIOUS_PASSWORD", "pw")
		srv := twoFactorServer(t, code)
		out, err := runNexctl(t, "", code+"\n", "account", "login", "--url", srv.URL, "--username", "alice")
		if err != nil {
			t.Fatalf("login: %v\n%s", err, out)
		}
		if !strings.Contains(out, "Recovery code") {
			t.Errorf("the prompt does not mention Recovery codes: %q", out)
		}
		if k := storedKey(t); k != "nxr_minted" {
			t.Errorf("stored key = %q", k)
		}
	}
}

func TestAccountLogin_WrongCodeStoresNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("NEXORIOUS_PASSWORD", "pw")
	srv := twoFactorServer(t, "123456")
	_, err := runNexctl(t, "", "999999\n", "account", "login", "--url", srv.URL, "--username", "alice")
	if err == nil || !strings.Contains(err.Error(), "that is not it") {
		t.Fatalf("err = %v, want the server's refusal", err)
	}
	if k := storedKey(t); k != "" {
		t.Errorf("stored key = %q, want none", k)
	}
}

// The code follows the password on the same piped input.
func TestSetupAdminLogin_PromptsForTheCode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := twoFactorServer(t, "123456")
	out, err := runNexctl(t, "", "adminpass\n123456\n", "setup", "admin", "--url", srv.URL, "--username", "alice", "--password-stdin", "--login")
	if err != nil {
		t.Fatalf("setup admin --login: %v\n%s", err, out)
	}
	if k := storedKey(t); k != "nxr_minted" {
		t.Errorf("stored key = %q", k)
	}
}

func TestAdminUserShow_TwoFactor(t *testing.T) {
	for on, want := range map[bool]string{true: "two_factor: true", false: "two_factor: false"} {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/auth/admin/users/u-1", func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "u-1", "username": "alice", "two_factor_enabled": on})
		})
		srv := httptest.NewServer(mux)
		out, err := runNexctl(t, srv.URL, "", "admin", "user", "show", "u-1")
		srv.Close()
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("on=%v: %v, output %q lacks %q", on, err, out, want)
		}
	}
}

func TestAdminUserReset2FA(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /api/auth/admin/users/u-1/two-factor", func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "ok"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	if out, err := runNexctl(t, srv.URL, "n\n", "admin", "user", "reset-2fa", "u-1"); err != nil || calls != 0 {
		t.Fatalf("declined: err %v, %d calls\n%s", err, calls, out)
	}
	if out, err := runNexctl(t, srv.URL, "y\n", "admin", "user", "reset-2fa", "u-1"); err != nil || calls != 1 {
		t.Fatalf("confirmed: err %v, %d calls\n%s", err, calls, out)
	}
}
