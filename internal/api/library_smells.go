package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/librarysmells"
	"github.com/drzero42/nexorious/internal/usergame"
)

// maxSmellIDsPerRequest caps the user_game_ids list accepted by mutating endpoints.
// Mirrors the per_page upper bound of 200 used in parseSmellPageParams.
const maxSmellIDsPerRequest = 200

// LibrarySmellsHandler serves the /api/library/smells endpoints.
type LibrarySmellsHandler struct {
	db *bun.DB
}

// NewLibrarySmellsHandler returns a new LibrarySmellsHandler.
func NewLibrarySmellsHandler(db *bun.DB) *LibrarySmellsHandler {
	return &LibrarySmellsHandler{db: db}
}

type smellSummaryItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Tier        string `json:"tier"`
	AutoFixable bool   `json:"auto_fixable"`
	// PerStorefrontEntry: the Check flags storefront entries, its items carry
	// external_game_id, and its Ignores take external_game_ids.
	PerStorefrontEntry bool `json:"per_storefront_entry"`
	Count              int  `json:"count"`
}

type flaggedListResponse struct {
	Items   []librarysmells.FlaggedItem `json:"items"`
	Total   int                         `json:"total"`
	Page    int                         `json:"page"`
	PerPage int                         `json:"per_page"`
	Pages   int                         `json:"pages"`
}

type smellIDsRequest struct {
	UserGameIDs []string `json:"user_game_ids"`
	// ExternalGameIDs names storefront entries, for a Check that flags them
	// (ignore and restore only).
	ExternalGameIDs []string `json:"external_game_ids"`
}

func paginateSmells[T any](items []T, page, perPage int) ([]T, int) {
	total := len(items)
	start := (page - 1) * perPage
	if start >= total {
		return []T{}, total
	}
	end := start + perPage
	if end > total {
		end = total
	}
	return items[start:end], total
}

func parseSmellPageParams(c *echo.Context) (page, perPage int) {
	page = 1
	if p := c.QueryParam("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v >= 1 {
			page = v
		}
	}
	return page, pageSize(c.QueryParam("per_page"), 25, 200)
}

// HandleSummary: GET /api/library/smells — per-check counts (post-ignore).
func (h *LibrarySmellsHandler) HandleSummary(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	ctx := c.Request().Context()
	out := make([]smellSummaryItem, 0, len(librarysmells.Registry()))
	for _, check := range librarysmells.Registry() {
		items, err := check.Detect(ctx, h.db, userID)
		if err != nil {
			logDBError(ctx, "library smells: detect failed", err, "check", check.ID)
			return echo.NewHTTPError(http.StatusInternalServerError, "detect failed")
		}
		out = append(out, smellSummaryItem{
			ID:                 check.ID,
			Title:              check.Title,
			Description:        check.Description,
			Tier:               string(check.Tier),
			AutoFixable:        check.Apply != nil,
			PerStorefrontEntry: check.PerStorefrontEntry,
			Count:              len(items),
		})
	}
	return c.JSON(http.StatusOK, out)
}

// HandleList: GET /api/library/smells/:checkID — paginated flagged items.
func (h *LibrarySmellsHandler) HandleList(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	check, ok := librarysmells.Lookup(c.Param("checkID"))
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "unknown check")
	}
	ctx := c.Request().Context()
	items, err := check.Detect(ctx, h.db, userID)
	if err != nil {
		logDBError(ctx, "library smells: detect failed", err, "check", check.ID)
		return echo.NewHTTPError(http.StatusInternalServerError, "detect failed")
	}
	if items == nil {
		items = []librarysmells.FlaggedItem{}
	}
	page, perPage := parseSmellPageParams(c)
	pageItems, total := paginateSmells(items, page, perPage)
	pages := (total + perPage - 1) / perPage
	return c.JSON(http.StatusOK, flaggedListResponse{
		Items: pageItems, Total: total, Page: page, PerPage: perPage, Pages: pages,
	})
}

// HandleApply: POST /api/library/smells/:checkID/apply.
func (h *LibrarySmellsHandler) HandleApply(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	check, ok := librarysmells.Lookup(c.Param("checkID"))
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "unknown check")
	}
	if check.Apply == nil {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, "check is not auto-fixable")
	}
	var req smellIDsRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidBody)
	}
	if len(req.UserGameIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "user_game_ids must be a non-empty array")
	}
	if len(req.UserGameIDs) > maxSmellIDsPerRequest {
		return apierror.New(apierror.TooManyGames, apierror.P("max", maxSmellIDsPerRequest))
	}
	applied, skipped, err := check.Apply(context.WithoutCancel(c.Request().Context()), h.db, userID, req.UserGameIDs)
	if err != nil {
		if errors.Is(err, usergame.ErrValidation) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return dbWriteError(c.Request().Context(), "apply failed", "library smells: apply failed", err, "check", check.ID)
	}
	return c.JSON(http.StatusOK, map[string]int{"applied": applied, "skipped": skipped})
}

// smellTargets binds an ignore or restore body: user_game_ids, and for a
// Check that flags storefront entries also external_game_ids, together
// non-empty and at most maxSmellIDsPerRequest.
func smellTargets(c *echo.Context) (librarysmells.Targets, error) {
	var req smellIDsRequest
	if err := c.Bind(&req); err != nil {
		return librarysmells.Targets{}, apierror.New(apierror.InvalidBody)
	}
	n := len(req.UserGameIDs) + len(req.ExternalGameIDs)
	if n == 0 {
		return librarysmells.Targets{}, echo.NewHTTPError(http.StatusBadRequest, "user_game_ids or external_game_ids must be a non-empty array")
	}
	if n > maxSmellIDsPerRequest {
		return librarysmells.Targets{}, apierror.New(apierror.TooManyGames, apierror.P("max", maxSmellIDsPerRequest))
	}
	return librarysmells.Targets{UserGameIDs: req.UserGameIDs, ExternalGameIDs: req.ExternalGameIDs}, nil
}

// smellIgnoreError answers an Ignore or Restore error.
func smellIgnoreError(c *echo.Context, err error, public, op, checkID string) error {
	if errors.Is(err, librarysmells.ErrNotPerStorefrontEntry) {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return dbWriteError(c.Request().Context(), public, "library smells: "+op+" failed", err, "check", checkID)
}

// HandleIgnore: POST /api/library/smells/:checkID/ignore (librarysmells.Ignore).
func (h *LibrarySmellsHandler) HandleIgnore(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	check, ok := librarysmells.Lookup(c.Param("checkID"))
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "unknown check")
	}
	targets, err := smellTargets(c)
	if err != nil {
		return err
	}
	ignored, err := librarysmells.Ignore(context.WithoutCancel(c.Request().Context()), h.db, userID, check, targets)
	if err != nil {
		return smellIgnoreError(c, err, "ignore failed", "ignore", check.ID)
	}
	return c.JSON(http.StatusOK, map[string]int{"ignored": ignored})
}

// HandleRestore: DELETE /api/library/smells/:checkID/ignore (librarysmells.Restore).
func (h *LibrarySmellsHandler) HandleRestore(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	check, ok := librarysmells.Lookup(c.Param("checkID"))
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "unknown check")
	}
	targets, err := smellTargets(c)
	if err != nil {
		return err
	}
	restored, err := librarysmells.Restore(context.WithoutCancel(c.Request().Context()), h.db, userID, check, targets)
	if err != nil {
		return smellIgnoreError(c, err, "restore failed", "restore", check.ID)
	}
	return c.JSON(http.StatusOK, map[string]int{"restored": restored})
}

type ignoredListResponse struct {
	Items   []librarysmells.IgnoredItem `json:"items"`
	Total   int                         `json:"total"`
	Page    int                         `json:"page"`
	PerPage int                         `json:"per_page"`
	Pages   int                         `json:"pages"`
}

// HandleListIgnored: GET /api/library/smells/:checkID/ignored.
func (h *LibrarySmellsHandler) HandleListIgnored(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	check, ok := librarysmells.Lookup(c.Param("checkID"))
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "unknown check")
	}
	items, err := librarysmells.ListIgnored(c.Request().Context(), h.db, userID, check)
	if err != nil {
		logDBError(c.Request().Context(), "library smells: list ignored failed", err, "check", check.ID)
		return echo.NewHTTPError(http.StatusInternalServerError, "list dismissed failed")
	}
	page, perPage := parseSmellPageParams(c)
	pageItems, total := paginateSmells(items, page, perPage)
	pages := (total + perPage - 1) / perPage
	return c.JSON(http.StatusOK, ignoredListResponse{
		Items: pageItems, Total: total, Page: page, PerPage: perPage, Pages: pages,
	})
}
