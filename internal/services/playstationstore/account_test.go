package playstationstore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/services/playstationstore"
)

const (
	testNPSSO       = "npsso-secret-123"
	testAccessToken = "access-secret-456"
)

// newAccountClient returns a client whose sign-in always yields
// testAccessToken and whose profile read is answered by handler.
func newAccountClient(t *testing.T, handler http.HandlerFunc) *playstationstore.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := playstationstore.NewClient()
	c.SetHTTPClient(srv.Client())
	c.SetProfileURL(srv.URL)
	c.SetAuthFn(func(context.Context, string) (string, error) { return testAccessToken, nil })
	return c
}

// captureWarns routes the default logger to a buffer for the test and
// returns a func that decodes the warn records written so far.
func captureWarns(t *testing.T) func() []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return func() []map[string]any {
		var warns []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			if line == "" {
				continue
			}
			var rec map[string]any
			if err := json.Unmarshal([]byte(line), &rec); err != nil {
				t.Fatalf("decode log line %q: %v", line, err)
			}
			if rec["level"] == "WARN" {
				warns = append(warns, rec)
			}
		}
		return warns
	}
}

func TestGetAccountInfo_ProfileReadFailure_WarnsAndStillSucceeds(t *testing.T) {
	warns := captureWarns(t)
	c := newAccountClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	onlineID, err := c.GetAccountInfo(context.Background(), testNPSSO)
	if err != nil {
		t.Fatalf("GetAccountInfo error = %v, want nil", err)
	}
	if onlineID != "" {
		t.Errorf("onlineID = %q, want empty", onlineID)
	}

	got := warns()
	if len(got) != 1 {
		t.Fatalf("got %d warn lines, want 1: %v", len(got), got)
	}
	rec := got[0]
	if rec["source"] != "playstation-store" {
		t.Errorf("source = %v, want playstation-store", rec["source"])
	}
	if rec["category"] != "external_api" {
		t.Errorf("category = %v, want external_api", rec["category"])
	}
	if errMsg, _ := rec["err"].(string); !strings.Contains(errMsg, "500") {
		t.Errorf("err = %v, want the profile read's HTTP 500", rec["err"])
	}
	line, _ := json.Marshal(rec)
	for _, secret := range []string{testNPSSO, testAccessToken} {
		if strings.Contains(string(line), secret) {
			t.Errorf("warn line contains a token: %s", line)
		}
	}
}

func TestGetAccountInfo_ProfileReadSuccess_NoWarn(t *testing.T) {
	warns := captureWarns(t)
	c := newAccountClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"profile":{"onlineId":"Kratos"}}`))
	})

	onlineID, err := c.GetAccountInfo(context.Background(), testNPSSO)
	if err != nil {
		t.Fatalf("GetAccountInfo error = %v, want nil", err)
	}
	if onlineID != "Kratos" {
		t.Errorf("onlineID = %q, want Kratos", onlineID)
	}
	if got := warns(); len(got) != 0 {
		t.Errorf("got %d warn lines, want 0: %v", len(got), got)
	}
}

func TestGetAccountInfo_LimiterWaitFails_SendsNoProfileRequest(t *testing.T) {
	warns := captureWarns(t)
	var requests atomic.Int32
	c := newAccountClient(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"profile":{"onlineId":"Kratos"}}`))
	})
	// The context is cancelled once sign-in succeeds, so the profile read's
	// limiter Wait fails before it can send a request.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.SetAuthFn(func(context.Context, string) (string, error) {
		cancel()
		return testAccessToken, nil
	})

	onlineID, err := c.GetAccountInfo(ctx, testNPSSO)
	if err != nil {
		t.Fatalf("GetAccountInfo error = %v, want nil", err)
	}
	if onlineID != "" {
		t.Errorf("onlineID = %q, want empty", onlineID)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("profile endpoint got %d requests, want 0", n)
	}
	got := warns()
	if len(got) != 1 {
		t.Fatalf("got %d warn lines, want 1: %v", len(got), got)
	}
	if msg, _ := got[0]["msg"].(string); !strings.Contains(msg, "profile read failed") {
		t.Errorf("msg = %q, want the profile-read-failure warning", msg)
	}
	if errMsg, _ := got[0]["err"].(string); !strings.Contains(errMsg, "rate limiter wait") {
		t.Errorf("err = %v, want the limiter wait failure", got[0]["err"])
	}
}

func TestAuthenticate_LimiterWaitFails_DoesNotSignIn(t *testing.T) {
	c := playstationstore.NewClient()
	var signIns atomic.Int32
	c.SetAuthFn(func(context.Context, string) (string, error) {
		signIns.Add(1)
		return testAccessToken, nil
	})
	// A zero-burst limiter can never grant a token, so Wait fails at once.
	c.SetLimiter(rate.NewLimiter(0, 0))

	token, err := c.Authenticate(context.Background(), testNPSSO)
	if err == nil || !strings.Contains(err.Error(), "rate limiter wait") {
		t.Fatalf("Authenticate error = %v, want the limiter wait failure", err)
	}
	if errors.Is(err, playstationstore.ErrInvalidNPSSOToken) {
		t.Errorf("Authenticate error = %v, must not report the NPSSO token as invalid", err)
	}
	if token != "" {
		t.Errorf("token = %q, want empty", token)
	}
	if n := signIns.Load(); n != 0 {
		t.Errorf("sign-in ran %d times, want 0", n)
	}
}
