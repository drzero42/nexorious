package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drzero42/nexorious/internal/config"
)

// loginVia posts a login that reaches the server from peer, carrying
// X-Forwarded-For forwardedFor when it is not empty.
func loginVia(t *testing.T, e http.Handler, peer, forwardedFor, username, password string) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = peer + ":40000"
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func proxyRange(t *testing.T, cidr string) config.ProxyRange {
	t.Helper()
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return config.ProxyRange{IPNet: *n}
}

// Behind a listed proxy, each forwarded client address has its own limit, and
// the session records the forwarded address.
func TestClientAddress_TrustedProxyForwardsTheClient(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	cfg.TrustedProxies = []config.ProxyRange{proxyRange(t, "10.0.0.1/32")}
	e := newTestEcho(t, testDB, cfg).(http.Handler)
	insertAuthTestUser(t, testDB, "u-ca-1", "gina", "rightpass1", true, false)

	for range 20 {
		// A client-supplied entry before the proxy's own: the proxy appends the
		// address it saw, which is the one believed.
		loginVia(t, e, "10.0.0.1", "192.0.2.200, 203.0.113.5", "gina", "wrong")
	}
	assertLimited(t, loginVia(t, e, "10.0.0.1", "203.0.113.5", "gina", "rightpass1"))

	rec := loginVia(t, e, "10.0.0.1", "203.0.113.6", "gina", "rightpass1")
	if rec.Code != http.StatusOK {
		t.Fatalf("another client behind the proxy: status %d, want 200: %s", rec.Code, rec.Body)
	}
	var ip string
	if err := testDB.QueryRowContext(context.Background(),
		`SELECT ip_address FROM user_sessions WHERE user_id = 'u-ca-1'`).Scan(&ip); err != nil {
		t.Fatalf("session address: %v", err)
	}
	if ip != "203.0.113.6" {
		t.Errorf("session ip_address = %q, want the forwarded client 203.0.113.6", ip)
	}
}

// Without the setting, X-Forwarded-For is not believed: every client of an
// unlisted proxy shares the proxy's address and its limit, the session records
// the proxy's address, and the server warns once, naming the setting.
func TestClientAddress_UnlistedProxyIsTheClient(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	truncateAllTables(t)
	e := newTestEcho(t, testDB, testCfg()).(http.Handler)
	insertAuthTestUser(t, testDB, "u-ca-2", "hank", "rightpass1", true, false)

	if rec := loginVia(t, e, "10.0.0.1", "203.0.113.9", "hank", "rightpass1"); rec.Code != http.StatusOK {
		t.Fatalf("login: status %d", rec.Code)
	}
	var ip string
	if err := testDB.QueryRowContext(context.Background(),
		`SELECT ip_address FROM user_sessions WHERE user_id = 'u-ca-2'`).Scan(&ip); err != nil {
		t.Fatalf("session address: %v", err)
	}
	if ip != "10.0.0.1" {
		t.Errorf("session ip_address = %q, want the peer 10.0.0.1", ip)
	}

	for i := range 20 {
		loginVia(t, e, "10.0.0.1", "203.0.113."+string(rune('a'+i)), "hank", "wrong")
	}
	assertLimited(t, loginVia(t, e, "10.0.0.1", "198.51.100.77", "hank", "rightpass1"))

	if n := strings.Count(logs.String(), "TRUSTED_PROXIES"); n != 1 {
		t.Errorf("warnings naming TRUSTED_PROXIES: %d, want exactly 1; logs:\n%s", n, logs.String())
	}
}
