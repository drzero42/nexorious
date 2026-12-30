package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/exportfile"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
)

// ExportHandler handles export-related endpoints.
type ExportHandler struct {
	db          *bun.DB
	lc          *joblifecycle.Module
	storagePath string
}

// NewExportHandler returns a new ExportHandler.
func NewExportHandler(db *bun.DB, lc *joblifecycle.Module, storagePath string) *ExportHandler {
	return &ExportHandler{db: db, lc: lc, storagePath: storagePath}
}

// handleExport is the shared logic for JSON and CSV export initiation.
func (h *ExportHandler) handleExport(c *echo.Context, source string) error {
	userID := auth.UserIDFromContext(c)

	ctx := c.Request().Context()

	count, err := h.db.NewSelect().
		TableExpr("user_games").
		Where("user_id = ?", userID).
		Count(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dbError(ctx, "export: count games", err)
	}
	if count == 0 {
		return apierror.New(apierror.NoGamesToExport)
	}

	// The export River job is the Job's dispatch: created with it, in one
	// transaction. Exports have no duplicate key.
	created, err := h.lc.CreateWithDispatch(context.WithoutCancel(ctx), joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeExport, Source: source,
		Priority: models.JobPriorityNormal, TotalItems: int(count),
	})
	if err != nil {
		slog.ErrorContext(ctx, "export: create job", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create export job")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"job_id":          created.JobID,
		"status":          models.JobStatusPending,
		"message":         fmt.Sprintf("Export job created. Exporting %d games.", count),
		"estimated_items": count,
	})
}

// HandleExportJSON handles POST /api/export/json.
func (h *ExportHandler) HandleExportJSON(c *echo.Context) error {
	return h.handleExport(c, models.JobSourceNexorious)
}

// HandleExportCSV handles POST /api/export/csv.
func (h *ExportHandler) HandleExportCSV(c *echo.Context) error {
	return h.handleExport(c, models.JobSourceCSV)
}

// HandleDownload handles GET /api/export/:id/download.
func (h *ExportHandler) HandleDownload(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	jobID := c.Param("id")
	ctx := c.Request().Context()

	// Load the job, scoped to the requesting user.
	job := &models.Job{}
	err := h.db.NewSelect().
		Model(job).
		Where("id = ? AND user_id = ?", jobID, userID).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.JobNotFound)
		}
		return dbError(ctx, "export download: load job", err)
	}

	if job.JobType != models.JobTypeExport {
		return echo.NewHTTPError(http.StatusBadRequest, "not an export job")
	}

	if job.Status != models.JobStatusCompleted {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("export job is not completed (status: %s)", job.Status))
	}

	// An export's file is kept for 24 hours after it completed.
	expired := job.CompletedAt != nil && time.Now().After(job.CompletedAt.Add(24*time.Hour))
	if job.FilePath == nil {
		// The cleanup removed an expired file, or a restore brought the Job
		// back without it.
		if expired {
			return apierror.New(apierror.ExportFileExpired)
		}
		return apierror.New(apierror.ExportFileGone)
	}
	f, err := exportfile.Open(h.storagePath, *job.FilePath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.ErrorContext(logging.WithJobID(ctx, job.ID), "export: open file", logging.KeyErr, err)
		}
		return apierror.New(apierror.ExportFileGone)
	}
	defer func() { _ = f.Close() }()
	if expired {
		if err := exportfile.Remove(h.storagePath, *job.FilePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.WarnContext(logging.WithJobID(ctx, job.ID), "export: remove expired file", logging.KeyErr, err)
		}
		return apierror.New(apierror.ExportFileExpired)
	}

	ext := strings.ToLower(filepath.Ext(*job.FilePath))
	var contentType, filename string
	switch ext {
	case ".csv":
		contentType = "text/csv"
		filename = "nexorious_export_" + time.Now().Format("20060102_150405") + ".csv"
	default:
		contentType = "application/json"
		filename = "nexorious_export_" + time.Now().Format("20060102_150405") + ".json"
	}

	c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	return c.Stream(http.StatusOK, contentType, f)
}
