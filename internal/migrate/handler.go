package migrate

import (
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/ui"
)

type Handler struct {
	migrator *Migrator
	db       *bun.DB
	tmpl     *template.Template
}

func NewHandler(m *Migrator, db *bun.DB) *Handler {
	tmpl, err := template.ParseFS(ui.MigrateBox, "migrate/index.html")
	if err != nil {
		panic(fmt.Sprintf("migrate: failed to parse template: %v", err))
	}
	return &Handler{migrator: m, db: db, tmpl: tmpl}
}

func (h *Handler) HandleMigrateUI(c *echo.Context) error {
	pending, err := h.migrator.PendingCount()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get pending count")
	}

	snap := h.migrator.snapshot()
	state := snap.state
	data := struct {
		PendingCount int
		State        string
		Refused      bool
		Adopt        bool
		Error        string
	}{
		PendingCount: pending,
		State:        state.String(),
		Refused:      state == AppStateMigrationRefused,
		Adopt:        state == AppStateNeedsAdopt,
		Error:        snap.lastError,
	}

	c.Response().Header().Set(echo.HeaderContentType, "text/html; charset=utf-8")
	return h.tmpl.Execute(c.Response(), data)
}

func (h *Handler) HandleStatus(c *echo.Context) error {
	// State and error come from one snapshot, so they always match.
	snap := h.migrator.snapshot()
	state := snap.state

	if state == AppStateMigrationRefused {
		return c.JSON(http.StatusOK, map[string]any{
			"pending_count": 0,
			"state":         state.String(),
			"error":         snap.lastError,
		})
	}

	// In the failed state, try for a real pending count; fall back to 0 if
	// PendingCount itself errors (e.g. DB closed during a Lock-acquire failure).
	if state == AppStateMigrationFailed {
		pending := 0
		if n, err := h.migrator.PendingCount(); err == nil {
			pending = n
		}
		return c.JSON(http.StatusOK, map[string]any{
			"pending_count": pending,
			"state":         state.String(),
			"error":         snap.lastError,
		})
	}

	pending, err := h.migrator.PendingCount()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get pending count")
	}
	return c.JSON(http.StatusOK, map[string]any{
		"pending_count": pending,
		"state":         state.String(),
	})
}

func (h *Handler) HandleRun(c *echo.Context) error {
	snap := h.migrator.snapshot()
	switch snap.state {
	case AppStateMigrating:
		return c.JSON(http.StatusConflict, map[string]string{"error": "migration already in progress"})
	case AppStateReady:
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "already up to date"})
	case AppStateMigrationRefused:
		return c.JSON(http.StatusConflict, map[string]string{
			"error": "this database cannot be migrated automatically; see the page for upgrade instructions",
		})
	case AppStateRestoreFailed:
		return c.JSON(http.StatusConflict, map[string]string{
			"error": "a backup restore did not finish; see the admin guide before migrating",
		})
	case AppStateDBVersionUnsupported:
		return c.JSON(http.StatusConflict, map[string]string{"error": unsupportedVersionError(snap.serverVersion).Error()})
	}
	// Allowed: AppStateNeedsMigration, AppStateMigrationFailed, and AppStateNeedsAdopt.
	// (Gate 1 redirects callers away before AppStateDBUnavailable can reach here.)

	go func() {
		ctx := context.Background()
		if err := h.migrator.RunMigrations(ctx); err != nil {
			slog.ErrorContext(ctx, "migrate: run migrations failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			// A failed run stored its outcome itself, unless the probe found
			// the database down meanwhile; a run that could not start changed
			// nothing.
			return
		}
		if h.db != nil {
			if err := h.migrator.InitNeedsSetup(ctx, h.db); err != nil {
				slog.ErrorContext(ctx, "migrate: init needs-setup failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
				// A successful run leaves the state at Migrating, so this
				// applies unless the probe found the database down meanwhile.
				h.migrator.TransitionToFailed(err)
				return
			}
		}
		// Ready goes through determineState, never straight to the state: with
		// a restore marker at cleanup, work left in flight by the restore is
		// cleared before Ready is stored (#1341).
		if err := h.migrator.determineState(); err != nil {
			slog.ErrorContext(ctx, "migrate: determine state after migrating failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}()

	return c.JSON(http.StatusAccepted, map[string]string{"status": "migration started"})
}

func (h *Handler) HandleProgress(c *echo.Context) error {
	ch := h.migrator.LogCh()
	if ch == nil {
		return c.JSON(http.StatusConflict, map[string]string{"error": "no migration in progress"})
	}

	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		return echo.NewHTTPError(http.StatusInternalServerError, "streaming not supported")
	}

	for line := range ch {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", line)
		flusher.Flush()
	}

	_, _ = fmt.Fprintf(w, "event: complete\ndata: {}\n\n")
	flusher.Flush()
	return nil
}
