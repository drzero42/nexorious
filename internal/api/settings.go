package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/dealregion"
)

const defaultDealRegion = "us"
const defaultDateFormat = "auto"
const defaultTheme = "system"

// validDateFormats is the closed set accepted by PATCH /api/settings.
var validDateFormats = map[string]bool{"auto": true, "iso": true, "dmy": true, "mdy": true}

// validThemes is the closed set accepted by PATCH /api/settings.
var validThemes = map[string]bool{"system": true, "light": true, "dark": true}

// SettingsHandler handles /api/settings endpoints.
type SettingsHandler struct {
	db *bun.DB
}

// NewSettingsHandler constructs a SettingsHandler.
func NewSettingsHandler(db *bun.DB) *SettingsHandler {
	return &SettingsHandler{db: db}
}

type settingsResponse struct {
	DealRegion string `json:"deal_region"`
	DateFormat string `json:"date_format"`
	Theme      string `json:"theme"`
}

// HandleGet handles GET /api/settings, returning defaults when no row exists.
func (h *SettingsHandler) HandleGet(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Request().Context()

	var s models.UserSettings
	err := h.db.NewSelect().Model(&s).Where("user_id = ?", userID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return c.JSON(http.StatusOK, settingsResponse{DealRegion: defaultDealRegion, DateFormat: defaultDateFormat, Theme: defaultTheme})
	}
	if err != nil {
		logDBError(ctx, "settings: load failed", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "database error")
	}
	return c.JSON(http.StatusOK, settingsResponse{DealRegion: s.DealRegion, DateFormat: s.DateFormat, Theme: s.Theme})
}

type updateSettingsRequest struct {
	DealRegion *string `json:"deal_region"`
	DateFormat *string `json:"date_format"`
	Theme      *string `json:"theme"`
}

// HandlePatch handles PATCH /api/settings, upserting the caller's settings row.
func (h *SettingsHandler) HandlePatch(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	ctx := c.Request().Context()

	var req updateSettingsRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	now := time.Now().UTC()
	s := models.UserSettings{UserID: userID, DealRegion: defaultDealRegion, DateFormat: defaultDateFormat, Theme: defaultTheme, CreatedAt: now, UpdatedAt: now}
	var existing models.UserSettings
	err := h.db.NewSelect().Model(&existing).Where("user_id = ?", userID).Scan(ctx)
	switch {
	case err == nil:
		s = existing
		s.UpdatedAt = now
	case errors.Is(err, sql.ErrNoRows):
		// keep defaults
	default:
		logDBError(ctx, "settings: load failed", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "database error")
	}

	if req.DealRegion != nil {
		if !dealregion.Valid(*req.DealRegion) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid deal_region")
		}
		s.DealRegion = *req.DealRegion
	}

	if req.DateFormat != nil {
		if !validDateFormats[*req.DateFormat] {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid date_format")
		}
		s.DateFormat = *req.DateFormat
	}

	if req.Theme != nil {
		if !validThemes[*req.Theme] {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid theme")
		}
		s.Theme = *req.Theme
	}

	_, err = h.db.NewInsert().Model(&s).
		On("CONFLICT (user_id) DO UPDATE").
		Set("deal_region = EXCLUDED.deal_region").
		Set("date_format = EXCLUDED.date_format").
		Set("theme = EXCLUDED.theme").
		Set("updated_at = EXCLUDED.updated_at").
		Exec(context.WithoutCancel(ctx))
	if err != nil {
		return dbWriteError(c.Request().Context(), "database error", "settings: save failed", err)
	}
	return c.JSON(http.StatusOK, settingsResponse{DealRegion: s.DealRegion, DateFormat: s.DateFormat, Theme: s.Theme})
}
