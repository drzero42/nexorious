package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// The largest file an import accepts, and how its refusal names that size.
const (
	maxImportBodyBytes = 50 * 1024 * 1024
	maxImportBodyLabel = "50 MB"
)

// errImportTooLarge refuses an import file over maxImportBodyBytes.
func errImportTooLarge() error {
	return apierror.New(apierror.FileTooLarge, apierror.P("size", maxImportBodyLabel))
}

// errUploadTooSlow answers an import file or a cover that did not arrive within the
// upload read deadline.
func errUploadTooSlow() error {
	return apierror.New(apierror.UploadTimeout)
}

// readUploadFile parses the multipart form and reads the "file" field, enforcing
// the 50 MB limit. Returns the bytes or an *echo.HTTPError. Shared by every
// import upload handler so they read identically.
func (h *ImportHandler) readUploadFile(c *echo.Context) ([]byte, error) {
	if err := c.Request().ParseMultipartForm(maxImportBodyBytes); err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "failed to parse multipart form")
	}
	file, _, err := c.Request().FormFile("file")
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "missing file field")
	}
	defer func() { _ = file.Close() }()
	lr := io.LimitReader(file, maxImportBodyBytes+1)
	body, err := io.ReadAll(lr)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "import: read upload failed", logging.KeyErr, err)
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to read file")
	}
	if len(body) > maxImportBodyBytes {
		return nil, errImportTooLarge()
	}
	return body, nil
}

// igdbGuard returns a 400 *echo.HTTPError when IGDB is not configured. Every
// import requires IGDB for title matching and metadata; displayName names the
// collection in the error message (e.g. "CSV", "Nexorious", "vglist").
func (h *ImportHandler) igdbGuard(displayName string) error {
	if !h.igdbClient.Configured() {
		return apierror.New(apierror.IGDBNeededForImport, apierror.P("source", displayName))
	}
	return nil
}

// ImportHandler handles import-related endpoints.
type ImportHandler struct {
	lc         *joblifecycle.Module
	igdbClient *igdb.Client
}

// NewImportHandler returns a new ImportHandler.
func NewImportHandler(lc *joblifecycle.Module, igdbClient *igdb.Client) *ImportHandler {
	return &ImportHandler{lc: lc, igdbClient: igdbClient}
}

// HandleImportNexorious handles POST /api/import/nexorious.
func (h *ImportHandler) HandleImportNexorious(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	// Prerequisite: IGDB must be configured. Each game is re-hydrated from its
	// igdb_id; with no client an import cannot construct usable games.
	if err := h.igdbGuard("Nexorious"); err != nil {
		return err
	}

	body, herr := h.readUploadFile(c)
	if herr != nil {
		return herr
	}

	export, err := importer.ReadExport(body)
	if err != nil {
		return codedOrBadRequest(err)
	}

	reqCtx := c.Request().Context()
	games, skipCount := importer.ExportGames(reqCtx, export)
	if len(games) == 0 {
		return apierror.New(apierror.NoUsableGames)
	}
	now := time.Now().UTC()
	items, err := importer.ExportItems(userID, export, games, now)
	if err != nil {
		slog.ErrorContext(reqCtx, "import: build items failed", logging.KeyErr, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to build job item metadata")
	}
	jobID, err := h.createImportJob(reqCtx, userID, models.JobSourceNexorious, now, items, len(games))
	if errors.Is(err, errImportBusy) {
		return apierror.New(apierror.NexoriousImportBusy, apierror.P("source", "Nexorious"))
	}
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]any{
		"job_id":        jobID,
		"source":        models.JobSourceNexorious,
		"status":        models.JobStatusProcessing,
		"message":       fmt.Sprintf("Import job created. Processing %d games.", len(games)),
		"total_items":   len(games),
		"skipped_count": skipCount,
	})
}

// errImportBusy is createImportJob's refusal of a second active import for
// (user, source); each caller answers it with its own error.
var errImportBusy = errors.New("import busy")

// createImportJob creates the processing import Job with its items, each
// pending one with its match River job, in one transaction. A second active
// import for (user, source) is refused with errImportBusy; any other error
// can be returned directly.
func (h *ImportHandler) createImportJob(reqCtx context.Context, userID, source string, now time.Time, items []joblifecycle.NewItem, total int) (string, error) {
	// Detached from the request: a client that disconnects must not roll back
	// a Job it was about to be told about.
	created, err := h.lc.CreateWithItems(context.WithoutCancel(reqCtx), joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeImport, Source: source,
		Priority: models.JobPriorityHigh, TotalItems: total,
		CreatedAt: now,
	}, items, nil)
	if err != nil {
		slog.ErrorContext(reqCtx, "import: create job", logging.KeySource, source, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return "", echo.NewHTTPError(http.StatusInternalServerError, "failed to create import job")
	}
	if !created.Created {
		return "", errImportBusy
	}
	return created.JobID, nil
}

// enqueueImportJob runs the shared post-mapping import tail: it creates the
// processing Job with one item per game. It returns the job id and item
// count, or an error the caller can return directly.
func (h *ImportHandler) enqueueImportJob(reqCtx context.Context, userID, source, displayName string, games []importmodel.Game) (string, int, error) {
	now := time.Now().UTC()
	items, err := importer.GameItems(userID, games, now)
	if err != nil {
		slog.ErrorContext(reqCtx, "import: build items failed", logging.KeyErr, err)
		return "", 0, echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal game payload")
	}
	jobID, err := h.createImportJob(reqCtx, userID, source, now, items, len(games))
	if errors.Is(err, errImportBusy) {
		return "", 0, apierror.New(apierror.ImportInProgress, apierror.P("source", displayName))
	}
	if err != nil {
		return "", 0, err
	}
	return jobID, len(games), nil
}

// handleImportSource returns an Echo handler for a registered import source.
// It validates IGDB is configured, parses the upload via the source's mapper,
// creates the job + one job_item per game, and enqueues the match stage. One
// active import per (user, source) is allowed at a time.
func (h *ImportHandler) handleImportSource(src importer.Source) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := auth.UserIDFromContext(c)
		if err := h.igdbGuard(src.DisplayName); err != nil {
			return err
		}

		body, herr := h.readUploadFile(c)
		if herr != nil {
			return herr
		}

		games, err := src.ParseUpload(body)
		if err != nil {
			return codedOrBadRequest(err)
		}

		jobID, total, err := h.enqueueImportJob(c.Request().Context(), userID, src.Slug, src.DisplayName, games)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{
			"job_id":      jobID,
			"source":      src.Slug,
			"status":      models.JobStatusProcessing,
			"message":     fmt.Sprintf("%s import job created. Matching %d games.", src.DisplayName, total),
			"total_items": total,
		})
	}
}
