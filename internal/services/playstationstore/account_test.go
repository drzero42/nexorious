package playstationstore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
