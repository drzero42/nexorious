package api

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/importer"
)

// HandleImportCSVInspect handles POST /api/import/csv/inspect. It parses the
// uploaded CSV and returns headers, data-row count, and per-column distinct
// values (capped) to drive the mapping dialog.
func (h *ImportHandler) HandleImportCSVInspect(c *echo.Context) error {
	if err := h.igdbGuard("CSV"); err != nil {
		return err
	}
	body, herr := h.readUploadFile(c)
	if herr != nil {
		return herr
	}

	inspection, err := importer.InspectCSV(body)
	if err != nil {
		return codedOrBadRequest(err)
	}
	return c.JSON(http.StatusOK, inspection)
}

// HandleImportCSV handles POST /api/import/csv. It parses the uploaded CSV
// with the config its "format" and "mapping" form fields ask for
// (importer.ParseCSV), then hands off to the shared import pipeline
// (enqueueImportJob).
func (h *ImportHandler) HandleImportCSV(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if err := h.igdbGuard("CSV"); err != nil {
		return err
	}
	body, herr := h.readUploadFile(c)
	if herr != nil {
		return herr
	}

	games, autoRes, err := importer.ParseCSV(body, c.Request().FormValue("format"), c.Request().FormValue("mapping"))
	if err != nil {
		return codedOrBadRequest(err)
	}

	jobID, total, err := h.enqueueImportJob(c.Request().Context(), userID, models.JobSourceCSV, "CSV", games)
	if err != nil {
		return err
	}
	resp := map[string]any{
		"job_id":      jobID,
		"source":      models.JobSourceCSV,
		"status":      models.JobStatusProcessing,
		"message":     fmt.Sprintf("CSV import job created. Matching %d games.", total),
		"total_items": total,
	}
	if autoRes != nil {
		auto := map[string]any{}
		if autoRes.Detected != nil {
			auto["mode"] = "preset"
			auto["preset"] = autoRes.Detected
		} else {
			auto["mode"] = "guessed"
			auto["mapping"] = autoRes.Mapping
		}
		resp["auto"] = auto
	}
	return c.JSON(http.StatusOK, resp)
}
