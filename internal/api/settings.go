package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/dealregion"
)

const defaultDealRegion = "us"
const defaultDateFormat = "auto"
const defaultTheme = "system"
const defaultLanguage = "auto"

// validDateFormats is the closed set accepted by PATCH /api/settings.
var validDateFormats = map[string]bool{"auto": true, "iso": true, "dmy": true, "mdy": true}

// validThemes is the closed set accepted by PATCH /api/settings.
var validThemes = map[string]bool{"system": true, "light": true, "dark": true}

// validLanguage is the shape accepted for language by PATCH /api/settings:
// "auto", or a two- or three-letter lowercase language code with an optional
// two-letter uppercase region ("es", "es-MX"). The server checks the shape
// only, so a language without translations can be saved. Adding a language
// means adding it to the SPA's catalogs and to internal/notify/locales, which
// renders notifications in the saved language; a test fails when the two sets
// of languages differ.
var validLanguage = regexp.MustCompile(`^(auto|[a-z]{2,3}(-[A-Z]{2})?)$`)

// hideableDashboardSections is the closed set accepted in
// hidden_dashboard_sections by PATCH /api/settings.
var hideableDashboardSections = map[string]bool{"almost_there": true, "achievements_complete": true, "loved": true}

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
	Language   string `json:"language"`
	// The dashboard sections the user hides, so a section added later shows
	// until the user hides it.
	HiddenDashboardSections []string `json:"hidden_dashboard_sections"`
}

// defaultUserSettings is a new settings row for userID: every preference at its
// default. Every writer that may create the row starts from it, so a new column
// gets its default in one place rather than the zero value Bun would insert.
func defaultUserSettings(userID string, now time.Time) models.UserSettings {
	return models.UserSettings{
		UserID:                  userID,
		DealRegion:              defaultDealRegion,
		DateFormat:              defaultDateFormat,
		Theme:                   defaultTheme,
		Language:                defaultLanguage,
		HiddenDashboardSections: []string{},
		CreatedAt:               now,
		UpdatedAt:               now,
	}
}

// toSettingsResponse maps a settings row to its API shape.
func toSettingsResponse(s models.UserSettings) settingsResponse {
	return settingsResponse{DealRegion: s.DealRegion, DateFormat: s.DateFormat, Theme: s.Theme, Language: s.Language, HiddenDashboardSections: s.HiddenDashboardSections}
}

// HandleGet handles GET /api/settings, returning defaults when no row exists.
func (h *SettingsHandler) HandleGet(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	ctx := c.Request().Context()

	var s models.UserSettings
	err := h.db.NewSelect().Model(&s).Where("user_id = ?", userID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return c.JSON(http.StatusOK, toSettingsResponse(defaultUserSettings(userID, time.Time{})))
	}
	if err != nil {
		logDBError(ctx, "settings: load failed", err)
		return apierror.New(apierror.DatabaseError)
	}
	return c.JSON(http.StatusOK, toSettingsResponse(s))
}

type updateSettingsRequest struct {
	DealRegion *string `json:"deal_region"`
	DateFormat *string `json:"date_format"`
	Theme      *string `json:"theme"`
	Language   *string `json:"language"`
	// Replaces the stored list.
	HiddenDashboardSections *[]string `json:"hidden_dashboard_sections"`
}

// HandlePatch handles PATCH /api/settings, upserting the caller's settings row.
func (h *SettingsHandler) HandlePatch(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	ctx := c.Request().Context()

	var req updateSettingsRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}

	now := time.Now().UTC()
	s := defaultUserSettings(userID, now)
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
		return apierror.New(apierror.DatabaseError)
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

	if req.Language != nil {
		if !validLanguage.MatchString(*req.Language) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid language")
		}
		s.Language = *req.Language
	}

	if req.HiddenDashboardSections != nil {
		hidden := []string{}
		for _, section := range *req.HiddenDashboardSections {
			if !hideableDashboardSections[section] {
				return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid hidden_dashboard_sections")
			}
			if !slices.Contains(hidden, section) {
				hidden = append(hidden, section)
			}
		}
		s.HiddenDashboardSections = hidden
	}

	_, err = h.db.NewInsert().Model(&s).
		On("CONFLICT (user_id) DO UPDATE").
		Set("deal_region = EXCLUDED.deal_region").
		Set("date_format = EXCLUDED.date_format").
		Set("theme = EXCLUDED.theme").
		Set("language = EXCLUDED.language").
		Set("hidden_dashboard_sections = EXCLUDED.hidden_dashboard_sections").
		Set("updated_at = EXCLUDED.updated_at").
		Exec(context.WithoutCancel(ctx))
	if err != nil {
		return dbWriteGenericError(c.Request().Context(), "settings: save failed", err)
	}
	return c.JSON(http.StatusOK, toSettingsResponse(s))
}
