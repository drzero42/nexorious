package api

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/dealregion"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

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
// renders notifications in the recipient's language; a test fails when the two
// sets of languages differ. browser_language takes the same shape, but not
// "auto".
var validLanguage = regexp.MustCompile(`^(auto|[a-z]{2,3}(-[A-Z]{2})?)$`)

// validDashboardSections is the closed set accepted in dashboard_sections by
// PATCH /api/settings. The SPA owns the default order (dashboard-sections.ts).
var validDashboardSections = map[string]bool{
	"currently_playing":     true,
	"figures":               true,
	"status_breakdown":      true,
	"almost_there":          true,
	"achievements_complete": true,
	"loved":                 true,
	"top_genres":            true,
	"personal_stats":        true,
}

// SettingsHandler handles /api/settings endpoints.
type SettingsHandler struct {
	db *bun.DB
	lc *joblifecycle.Module
}

// NewSettingsHandler constructs a SettingsHandler.
func NewSettingsHandler(db *bun.DB, lc *joblifecycle.Module) *SettingsHandler {
	return &SettingsHandler{db: db, lc: lc}
}

type settingsResponse struct {
	DealRegion string `json:"deal_region"`
	DateFormat string `json:"date_format"`
	Theme      string `json:"theme"`
	Language   string `json:"language"`
	// The language the SPA last showed while Language followed the browser
	// ("auto" or a language without translations); empty until it has reported
	// one. Notifications then use it.
	BrowserLanguage string `json:"browser_language"`
	// The dashboard's sections in the user's order; empty is the default. A
	// section it lacks, such as one added later, is shown.
	DashboardSections []models.DashboardSection `json:"dashboard_sections"`
	// Whether the SPA's keyboard shortcuts work, the Command menu's aside.
	KeyboardShortcuts bool `json:"keyboard_shortcuts"`
}

// defaultUserSettings is a new settings row for userID: every preference at its
// default. Every writer that may create the row starts from it, so a new column
// gets its default in one place rather than the zero value Bun would insert.
func defaultUserSettings(userID string, now time.Time) models.UserSettings {
	return models.UserSettings{
		UserID:            userID,
		DealRegion:        dealregion.Default,
		DateFormat:        defaultDateFormat,
		Theme:             defaultTheme,
		Language:          defaultLanguage,
		DashboardSections: []models.DashboardSection{},
		KeyboardShortcuts: true,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

// toSettingsResponse maps a settings row to its API shape.
func toSettingsResponse(s models.UserSettings) settingsResponse {
	return settingsResponse{DealRegion: s.DealRegion, DateFormat: s.DateFormat, Theme: s.Theme, Language: s.Language, BrowserLanguage: s.BrowserLanguage, DashboardSections: s.DashboardSections, KeyboardShortcuts: s.KeyboardShortcuts}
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
	// Reported by the SPA, never chosen by the user.
	BrowserLanguage *string `json:"browser_language"`
	// Replaces the stored list.
	DashboardSections *[]models.DashboardSection `json:"dashboard_sections"`
	KeyboardShortcuts *bool                      `json:"keyboard_shortcuts"`
}

// HandlePatch handles PATCH /api/settings, upserting the caller's settings row.
// A changed deal region forgets the tracked prices and has them checked again.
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

	oldRegion := s.DealRegion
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

	if req.BrowserLanguage != nil {
		// What a browser shows is a real language, never "auto".
		if *req.BrowserLanguage == "auto" || !validLanguage.MatchString(*req.BrowserLanguage) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid browser_language")
		}
		s.BrowserLanguage = *req.BrowserLanguage
	}

	if req.DashboardSections != nil {
		seen := map[string]bool{}
		for _, d := range *req.DashboardSections {
			if !validDashboardSections[d.Section] || seen[d.Section] {
				return echo.NewHTTPError(http.StatusUnprocessableEntity, "invalid dashboard_sections")
			}
			seen[d.Section] = true
		}
		s.DashboardSections = *req.DashboardSections
	}

	if req.KeyboardShortcuts != nil {
		s.KeyboardShortcuts = *req.KeyboardShortcuts
	}

	regionChanged := s.DealRegion != oldRegion
	writeCtx := context.WithoutCancel(ctx)
	err = h.db.RunInTx(writeCtx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&s).
			On("CONFLICT (user_id) DO UPDATE").
			Set("deal_region = EXCLUDED.deal_region").
			Set("date_format = EXCLUDED.date_format").
			Set("theme = EXCLUDED.theme").
			Set("language = EXCLUDED.language").
			Set("browser_language = EXCLUDED.browser_language").
			Set("dashboard_sections = EXCLUDED.dashboard_sections").
			Set("keyboard_shortcuts = EXCLUDED.keyboard_shortcuts").
			Set("updated_at = EXCLUDED.updated_at").
			Exec(ctx); err != nil {
			return err
		}
		if !regionChanged {
			return nil
		}
		return pricetracking.ForgetPrices(ctx, tx, userID)
	})
	if err != nil {
		return dbWriteGenericError(ctx, "settings: save failed", err)
	}
	if regionChanged {
		// The region is saved; without this check the next scheduled one
		// fills in the prices.
		if err := tasks.RestartPriceCheck(writeCtx, h.db, h.lc, userID); err != nil {
			warnDBError(ctx, "settings: start price check failed", err)
		}
	}
	return c.JSON(http.StatusOK, toSettingsResponse(s))
}
