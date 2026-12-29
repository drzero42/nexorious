package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/platformchoice"
)

// PlatformsHandler handles platform and storefront endpoints.
type PlatformsHandler struct {
	db *bun.DB
}

// NewPlatformsHandler returns a new PlatformsHandler.
func NewPlatformsHandler(db *bun.DB) *PlatformsHandler {
	// Register the m2m join model so bun can resolve the Platform<->Storefront
	// many-to-many relation via Relation("Storefronts").
	db.RegisterModel((*models.PlatformStorefront)(nil))
	return &PlatformsHandler{db: db}
}

// HandleListPlatforms handles GET /api/platforms.
// Returns all platforms with their storefronts, ordered case-insensitively by
// display_name (both the platforms and each platform's nested storefronts).
// It lists those the user turned off too, as names and icons are looked up in
// it; enabled tells which to offer.
func (h *PlatformsHandler) HandleListPlatforms(c *echo.Context) error {
	ctx, userID := c.Request().Context(), auth.UserIDFromContext(c)
	states, err := platformchoice.States(ctx, h.db, userID)
	if err != nil {
		return dbError(ctx, "platforms: load the user's choices", err)
	}
	var platforms []models.Platform
	err = h.db.NewSelect().
		Model(&platforms).
		Relation("Storefronts", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.OrderExpr("lower(display_name) ASC")
		}).
		Relation("IgdbIDs", orderIgdbIDs).
		OrderExpr("lower(\"platform\".display_name) ASC").
		Scan(ctx)
	if err != nil {
		return dbError(ctx, "platforms: list platforms", err)
	}
	resp := make([]listedPlatformResponse, len(platforms))
	for i, p := range platforms {
		state := states[p.Name]
		resp[i] = listedPlatformResponse{
			platformResponse: toPlatformResponse(p),
			Group:            p.PlatformGroup,
			Enabled:          state.Enabled,
			Locked:           state.Locked,
		}
	}
	n := len(resp)
	return c.JSON(http.StatusOK, map[string]any{
		"platforms": resp,
		"total":     n,
		"page":      1,
		"per_page":  n,
		"pages":     1,
	})
}

type platformChoicesRequest struct {
	Platforms map[string]bool `json:"platforms"`
}

// HandlePatchChoices handles PATCH /api/platforms/choices: it turns the
// platforms named on or off for the user, leaves the others and those with a
// Copy as they are, and answers with the list as HandleListPlatforms does.
func (h *PlatformsHandler) HandlePatchChoices(c *echo.Context) error {
	var req platformChoicesRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := c.Request().Context()
	err := platformchoice.Save(context.WithoutCancel(ctx), h.db, auth.UserIDFromContext(c), req.Platforms)
	var unknown *platformchoice.UnknownPlatformError
	if errors.As(err, &unknown) {
		return apierror.New(apierror.UnknownPlatform, apierror.P("platform", strconv.Quote(unknown.Platform)))
	}
	if err != nil {
		return dbWriteGenericError(ctx, "platforms: save the user's choices", err)
	}
	return h.HandleListPlatforms(c)
}

// simpleItem is a minimal name/display_name pair used by simple-list endpoints.
type simpleItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

// storefrontResponse is the API response DTO for a storefront, including icon_url.
type storefrontResponse struct {
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Icon        *string `json:"icon"`
	BaseURL     *string `json:"base_url"`
	IconURL     *string `json:"icon_url"`
}

// platformResponse is the API response DTO for a platform, including icon_url.
type platformResponse struct {
	Name              string               `json:"name"`
	DisplayName       string               `json:"display_name"`
	Icon              *string              `json:"icon"`
	IgdbPlatformID    *int32               `json:"igdb_platform_id"`            // the main one
	IgdbPlatformIDs   []int32              `json:"igdb_platform_ids,omitempty"` // every one it covers, ascending; only from the platforms endpoints
	DefaultStorefront *string              `json:"default_storefront"`
	Storefronts       []storefrontResponse `json:"storefronts,omitempty"`
	IconURL           *string              `json:"icon_url"`
}

// listedPlatformResponse is a platform in the platforms list, with what the
// user is offered.
type listedPlatformResponse struct {
	platformResponse
	Group   string `json:"group"`
	Enabled bool   `json:"enabled"` // offered where the user chooses a platform
	Locked  bool   `json:"locked"`  // the user has a Copy on it, so it can't be turned off
}

// iconURL constructs the logo URL for a platform or storefront icon.
// Returns nil if icon is nil.
func iconURL(category, name string, icon *string) *string {
	if icon == nil {
		return nil
	}
	u := fmt.Sprintf("/logos/%s/%s/%s", category, name, *icon)
	return &u
}

// toStorefrontResponse converts a models.Storefront to a storefrontResponse DTO.
func toStorefrontResponse(sf models.Storefront) storefrontResponse {
	return storefrontResponse{
		Name:        sf.Name,
		DisplayName: sf.DisplayName,
		Icon:        sf.Icon,
		BaseURL:     sf.BaseUrl,
		IconURL:     iconURL("storefronts", sf.Name, sf.Icon),
	}
}

// toPlatformResponse converts a models.Platform to a platformResponse DTO.
func toPlatformResponse(p models.Platform) platformResponse {
	resp := platformResponse{
		Name:              p.Name,
		DisplayName:       p.DisplayName,
		Icon:              p.Icon,
		IgdbPlatformID:    p.IgdbPlatformID,
		DefaultStorefront: p.DefaultStorefront,
		IconURL:           iconURL("platforms", p.Name, p.Icon),
	}
	for _, id := range p.IgdbIDs {
		resp.IgdbPlatformIDs = append(resp.IgdbPlatformIDs, id.IgdbPlatformID)
	}
	for _, sf := range p.Storefronts {
		resp.Storefronts = append(resp.Storefronts, toStorefrontResponse(sf))
	}
	return resp
}

// orderIgdbIDs sorts a platform's IGDB IDs, so the response is stable.
func orderIgdbIDs(q *bun.SelectQuery) *bun.SelectQuery {
	return q.OrderExpr("igdb_platform_id ASC")
}

// HandleSimpleList handles GET /api/platforms/simple-list.
// Returns only name and display_name for each platform.
func (h *PlatformsHandler) HandleSimpleList(c *echo.Context) error {
	var items []simpleItem
	err := h.db.NewSelect().
		TableExpr("platforms").
		ColumnExpr("name, display_name").
		OrderExpr("lower(display_name) ASC").
		Scan(c.Request().Context(), &items)
	if err != nil {
		return dbError(c.Request().Context(), "platforms: list platforms", err)
	}
	return c.JSON(http.StatusOK, items)
}

// HandleGetPlatform handles GET /api/platforms/:platform.
// Returns the platform (with storefronts) or 404.
func (h *PlatformsHandler) HandleGetPlatform(c *echo.Context) error {
	name := c.Param("platform")
	var platform models.Platform
	err := h.db.NewSelect().
		Model(&platform).
		Where("\"platform\".name = ?", name).
		Relation("Storefronts").
		Relation("IgdbIDs", orderIgdbIDs).
		Scan(c.Request().Context())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.PlatformNotFound)
		}
		return dbError(c.Request().Context(), "platforms: get platform", err)
	}
	return c.JSON(http.StatusOK, toPlatformResponse(platform))
}

// HandlePlatformStorefronts handles GET /api/platforms/:platform/storefronts.
// Returns the storefronts associated with the platform, or 404 if platform not found.
func (h *PlatformsHandler) HandlePlatformStorefronts(c *echo.Context) error {
	name := c.Param("platform")

	// Verify platform exists.
	exists, err := h.db.NewSelect().
		TableExpr("platforms").
		Where("name = ?", name).
		Exists(c.Request().Context())
	if err != nil {
		return dbError(c.Request().Context(), "platforms: check platform", err)
	}
	if !exists {
		return apierror.New(apierror.PlatformNotFound)
	}

	var storefronts []models.Storefront
	err = h.db.NewSelect().
		Model(&storefronts).
		Join("JOIN platform_storefronts ps ON ps.storefront = \"storefront\".name").
		Where("ps.platform = ?", name).
		OrderExpr("lower(\"storefront\".display_name) ASC").
		Scan(c.Request().Context())
	if err != nil {
		return dbError(c.Request().Context(), "platforms: list storefronts", err)
	}
	resp := make([]storefrontResponse, len(storefronts))
	for i, sf := range storefronts {
		resp[i] = toStorefrontResponse(sf)
	}
	return c.JSON(http.StatusOK, resp)
}

// HandleListStorefronts handles GET /api/platforms/storefronts.
// Returns all storefronts ordered by display_name.
func (h *PlatformsHandler) HandleListStorefronts(c *echo.Context) error {
	var storefronts []models.Storefront
	err := h.db.NewSelect().
		Model(&storefronts).
		OrderExpr("lower(\"storefront\".display_name) ASC").
		Scan(c.Request().Context())
	if err != nil {
		return dbError(c.Request().Context(), "platforms: list storefronts", err)
	}
	resp := make([]storefrontResponse, len(storefronts))
	for i, sf := range storefronts {
		resp[i] = toStorefrontResponse(sf)
	}
	n := len(resp)
	return c.JSON(http.StatusOK, map[string]any{
		"storefronts": resp,
		"total":       n,
		"page":        1,
		"per_page":    n,
		"pages":       1,
	})
}

// HandleStorefrontSimpleList handles GET /api/platforms/storefronts/simple-list.
// Returns only name and display_name for each storefront.
func (h *PlatformsHandler) HandleStorefrontSimpleList(c *echo.Context) error {
	var items []simpleItem
	err := h.db.NewSelect().
		TableExpr("storefronts").
		ColumnExpr("name, display_name").
		OrderExpr("lower(display_name) ASC").
		Scan(c.Request().Context(), &items)
	if err != nil {
		return dbError(c.Request().Context(), "platforms: list storefronts", err)
	}
	return c.JSON(http.StatusOK, items)
}

// HandleGetStorefront handles GET /api/platforms/storefronts/:storefront.
// Returns the storefront or 404.
func (h *PlatformsHandler) HandleGetStorefront(c *echo.Context) error {
	name := c.Param("storefront")
	var sf models.Storefront
	err := h.db.NewSelect().
		Model(&sf).
		Where("\"storefront\".name = ?", name).
		Scan(c.Request().Context())
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.StorefrontNotFound)
		}
		return dbError(c.Request().Context(), "platforms: get storefront", err)
	}
	return c.JSON(http.StatusOK, toStorefrontResponse(sf))
}
