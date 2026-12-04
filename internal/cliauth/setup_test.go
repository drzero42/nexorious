package cliauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drzero42/nexorious/internal/cliclient"
)

func TestPreflightOK(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	if err := Preflight(t.Context(), &bytes.Buffer{}, cliclient.New(srv.URL), srv.URL); err != nil {
		t.Fatalf("Preflight: %v", err)
	}
}

func TestPreflightRunsMigrations(t *testing.T) {
	ran := false
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "needs_migration"})
	})
	mux.HandleFunc("/api/migrate/run", func(w http.ResponseWriter, _ *http.Request) {
		ran = true
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("/api/migrate/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "ready"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	var out bytes.Buffer
	if err := Preflight(t.Context(), &out, cliclient.New(srv.URL), srv.URL); err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	if !ran {
		t.Fatal("migrations were not triggered")
	}
	if !strings.Contains(out.String(), "Migrations complete.") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestPreflightRunsMigrationsWhenNeedsAdopt(t *testing.T) {
	ran := false
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "needs_adopt"})
	})
	mux.HandleFunc("/api/migrate/run", func(w http.ResponseWriter, _ *http.Request) {
		ran = true
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("/api/migrate/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "ready"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	if err := Preflight(t.Context(), &bytes.Buffer{}, cliclient.New(srv.URL), srv.URL); err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	if !ran {
		t.Fatal("needs_adopt must trigger migrations (adopt+catch-up)")
	}
}

func TestPreflightMigrationFailedSurfacesDetail(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "migration_failed"})
	})
	mux.HandleFunc("/api/migrate/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "migration_failed", "error": "migration 003 failed: boom"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	err := Preflight(t.Context(), &bytes.Buffer{}, cliclient.New(srv.URL), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "previously failed") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v; want previously-failed + detail", err)
	}
}

func TestPreflightMigrationFailedStatusUnreachable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "migration_failed"})
	})
	mux.HandleFunc("/api/migrate/status", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	err := Preflight(t.Context(), &bytes.Buffer{}, cliclient.New(srv.URL), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "fetching the failure detail also failed") {
		t.Fatalf("err = %v; want status-fetch-failure surfaced", err)
	}
}

func TestReportSetupResultCreated(t *testing.T) {
	var out bytes.Buffer
	err := ReportSetupResult(&out, "admin", &cliclient.SetupResult{StatusCode: http.StatusCreated})
	if err != nil {
		t.Fatalf("err = %v; want nil", err)
	}
	if !strings.Contains(out.String(), `Admin user "admin" created.`) {
		t.Fatalf("out = %q", out.String())
	}
}

func TestReportSetupResultRedirectToMigrate(t *testing.T) {
	err := ReportSetupResult(&bytes.Buffer{}, "admin", &cliclient.SetupResult{StatusCode: http.StatusFound, Location: "/migrate"})
	if err == nil || !strings.Contains(err.Error(), `run "nexctl migrate"`) {
		t.Fatalf("err = %v; want nexctl-migrate hint", err)
	}
}

func TestReportSetupResultForbidden(t *testing.T) {
	err := ReportSetupResult(&bytes.Buffer{}, "admin", &cliclient.SetupResult{StatusCode: http.StatusForbidden})
	if err == nil || !strings.Contains(err.Error(), "already complete") {
		t.Fatalf("err = %v; want already-complete", err)
	}
}

// A cancelled ctx must end the migration poll promptly with context.Canceled,
// not sleep out the poll interval (or the 5-minute timeout) — this is what
// lets Ctrl-C interrupt `nexctl migrate run`/`setup`.
func TestRunMigrateAndWaitCancelledDuringPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/migrate/run", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("/api/migrate/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "migrating"})
		// Cancel once the client has read this reply and entered the poll wait.
		time.AfterFunc(50*time.Millisecond, cancel)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	start := time.Now()
	err := RunMigrateAndWait(ctx, &bytes.Buffer{}, cliclient.New(srv.URL))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d >= migratePollInterval {
		t.Fatalf("returned after %s, want before the %s poll interval elapsed", d, migratePollInterval)
	}
}

// A server whose database runs a PostgreSQL version Nexorious does not run on
// fails the preflight naming that version (#1625).
func TestPreflightNamesUnsupportedPostgresVersion(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "db_version_unsupported", "postgres_version": "14.25"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	err := Preflight(t.Context(), &bytes.Buffer{}, cliclient.New(srv.URL), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "PostgreSQL 14.25") {
		t.Fatalf("Preflight: err = %v, want one naming PostgreSQL 14.25", err)
	}
}
