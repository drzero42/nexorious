package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/logging"
)

// captureDBErrorLog runs dbError with ctx and returns the one line it logged
// (at Debug and above) and the error it returned.
func captureDBErrorLog(t *testing.T, ctx context.Context, err error) (map[string]any, error) {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := dbError(ctx, "list sessions: query", err)

	var line map[string]any
	if jerr := json.Unmarshal(buf.Bytes(), &line); jerr != nil {
		t.Fatalf("want one JSON log line, got %q: %v", buf.String(), jerr)
	}
	return line, got
}

func TestDBError_FailedReadLogsDBError(t *testing.T) {
	line, got := captureDBErrorLog(t, context.Background(), errors.New("connection refused"))

	if line["level"] != "ERROR" {
		t.Errorf("level = %v, want ERROR", line["level"])
	}
	if line[logging.KeyCategory] != "db" {
		t.Errorf("category = %v, want db", line[logging.KeyCategory])
	}
	var he *echo.HTTPError
	if !errors.As(got, &he) || he.Code != http.StatusInternalServerError {
		t.Errorf("returned %v, want a 500 HTTPError", got)
	}
}

// A read cut off because the client went away is not a database fault: it
// must not log an ERROR in the db category (#1549).
func TestDBError_ClientGoneLogsDebug(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	line, got := captureDBErrorLog(t, ctx, context.Canceled)

	if line["level"] != "DEBUG" {
		t.Errorf("level = %v, want DEBUG", line["level"])
	}
	if _, ok := line[logging.KeyCategory]; ok {
		t.Errorf("category = %v, want none", line[logging.KeyCategory])
	}
	var he *echo.HTTPError
	if !errors.As(got, &he) || he.Code != http.StatusInternalServerError {
		t.Errorf("returned %v, want a 500 HTTPError", got)
	}
}
