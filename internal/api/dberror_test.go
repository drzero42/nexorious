package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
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
	assertAPIError(t, got, apierror.InternalError)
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
	assertAPIError(t, got, apierror.InternalError)
}

// The extra attributes a handler passes (a job id, a storefront) must reach
// the line, both as a DB error and when the client went away.
func TestLogDBError_KeepsExtraAttributes(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	for name, ctx := range map[string]context.Context{"db error": context.Background(), "client gone": cancelled} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
			t.Cleanup(func() { slog.SetDefault(prev) })

			logDBError(ctx, "jobs: fetch item counts failed", errors.New("boom"), logging.KeyJobID, "job-1")

			var line map[string]any
			if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
				t.Fatalf("want one JSON log line, got %q: %v", buf.String(), err)
			}
			if line[logging.KeyJobID] != "job-1" {
				t.Errorf("%s = %v, want job-1", logging.KeyJobID, line[logging.KeyJobID])
			}
			if line[logging.KeyErr] != "boom" {
				t.Errorf("%s = %v, want boom", logging.KeyErr, line[logging.KeyErr])
			}
		})
	}
}

// A read whose failure the handler survives logs at Warn, not Error (leveling
// policy, docs/logging-conventions.md), and still at Debug when the client
// went away.
func TestWarnDBError_Levels(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	for name, tc := range map[string]struct {
		ctx       context.Context
		wantLevel string
	}{
		"db error":    {context.Background(), "WARN"},
		"client gone": {cancelled, "DEBUG"},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
			t.Cleanup(func() { slog.SetDefault(prev) })

			warnDBError(tc.ctx, "recent jobs: query changes", errors.New("boom"))

			var line map[string]any
			if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
				t.Fatalf("want one JSON log line, got %q: %v", buf.String(), err)
			}
			if line["level"] != tc.wantLevel {
				t.Errorf("level = %v, want %s", line["level"], tc.wantLevel)
			}
		})
	}
}

// A write runs detached from the request, so a failure is a database fault
// even when the client has gone away: unlike a read, it logs an ERROR in the
// db category, and the 500 keeps the handler's own message (#1553).
func TestDBWriteError_ClientGoneStillLogsDBError(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := dbWriteError(cancelled, "failed to delete tag", "tags: delete failed", errors.New("boom"), "tag_id", "t-1")

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("want one JSON log line, got %q: %v", buf.String(), err)
	}
	if line["level"] != "ERROR" {
		t.Errorf("level = %v, want ERROR", line["level"])
	}
	if line[logging.KeyCategory] != "db" {
		t.Errorf("category = %v, want db", line[logging.KeyCategory])
	}
	if line["tag_id"] != "t-1" || line[logging.KeyErr] != "boom" {
		t.Errorf("line = %v, want tag_id t-1 and err boom", line)
	}
	var he *echo.HTTPError
	if !errors.As(got, &he) || he.Code != http.StatusInternalServerError || he.Message != "failed to delete tag" {
		t.Errorf("returned %v, want a 500 HTTPError with the handler's message", got)
	}
}

// assertAPIError fails unless err is the coded API error code.
func assertAPIError(t *testing.T, err error, code apierror.Code) {
	t.Helper()
	var ae *apierror.Error
	if !errors.As(err, &ae) {
		t.Fatalf("expected an *apierror.Error, got %T: %v", err, err)
	}
	if ae.Code() != code {
		t.Fatalf("code = %s (%d), want %s (%d)", ae.Code().ID(), ae.StatusCode(), code.ID(), code.Status())
	}
}

// A rematch or skip answers as it is only with an error a handler raised in
// its transaction. A module's coded error (one that wraps the module's
// sentinel) still ends in the handler's own 500, as it did before codes.
func TestIsHTTPError(t *testing.T) {
	sentinel := errors.New("conflict")
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"echo error", fmt.Errorf("tx: %w", echo.NewHTTPError(http.StatusConflict, "x")), true},
		{"handler's coded error", fmt.Errorf("tx: %w", apierror.New(apierror.GameChanged)), true},
		{"module's coded error", fmt.Errorf("tx: %w", apierror.New(apierror.GameInCollection).Wrap(sentinel)), false},
		{"plain error", fmt.Errorf("tx: %w", sentinel), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isHTTPError(tc.err); got != tc.want {
				t.Errorf("isHTTPError = %v, want %v", got, tc.want)
			}
		})
	}
}
