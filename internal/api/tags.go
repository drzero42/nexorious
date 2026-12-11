package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/usergame"
)

// TagsHandler handles tag CRUD endpoints. It only translates HTTP: the tag
// operations and the name rule are internal/usergame's.
type TagsHandler struct {
	db *bun.DB
}

// NewTagsHandler returns a new TagsHandler.
func NewTagsHandler(db *bun.DB) *TagsHandler {
	return &TagsHandler{db: db}
}

// tagListItem is the response shape for the list endpoint (includes game_count).
type tagListItem struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	GameCount int64     `json:"game_count"`
}

// tagResponse is the response shape for create/update (no game_count).
type tagResponse struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// toTagResponse maps a tag model to its API DTO.
func toTagResponse(t models.Tag) tagResponse {
	return tagResponse{
		ID:        t.ID,
		UserID:    t.UserID,
		Name:      t.Name,
		Color:     t.Color,
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}
}

// HandleListTags handles GET /api/tags.
// Returns all tags for the authenticated user with their game_count.
func (h *TagsHandler) HandleListTags(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	var tags []tagListItem
	err := h.db.NewRaw(`
		SELECT t.id, t.user_id, t.name, t.color, t.created_at, t.updated_at,
		       COUNT(ugt.id) AS game_count
		FROM tags t
		LEFT JOIN user_game_tags ugt ON ugt.tag_id = t.id
		WHERE t.user_id = ?
		GROUP BY t.id
		ORDER BY t.name`,
		userID,
	).Scan(c.Request().Context(), &tags)
	if err != nil {
		return dbError(c.Request().Context(), "list tags: query", err)
	}

	// Return an empty slice (not null) if there are no tags.
	if tags == nil {
		tags = []tagListItem{}
	}
	return c.JSON(http.StatusOK, tags)
}

// createTagRequest is the body for POST /api/tags.
type createTagRequest struct {
	Name  string  `json:"name"`
	Color *string `json:"color"`
}

// tagWriteError answers a failed tag operation: the coded error usergame
// chose (name rules, taken, not found) as it is, an uncoded
// usergame.ErrValidation as a 400 with its message, anything else a logged
// 500.
func tagWriteError(c *echo.Context, msg, logMsg string, err error) error {
	if coded := codedError(err); coded != nil {
		return coded
	}
	if errors.Is(err, usergame.ErrValidation) {
		return echo.NewHTTPError(http.StatusBadRequest, strings.TrimSuffix(err.Error(), ": validation"))
	}
	return dbWriteError(c.Request().Context(), msg, logMsg, err)
}

// HandleCreateTag handles POST /api/tags.
func (h *TagsHandler) HandleCreateTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	var req createTagRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}

	tag, err := usergame.CreateTag(context.WithoutCancel(c.Request().Context()), h.db, userID, req.Name, req.Color)
	if err != nil {
		return tagWriteError(c, "failed to create tag", "tags: create failed", err)
	}
	return c.JSON(http.StatusCreated, toTagResponse(tag))
}

// HandleUpdateTag handles PUT /api/tags/:id.
func (h *TagsHandler) HandleUpdateTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	tagID := c.Param("id")

	// Decode into a raw map so we can distinguish an absent field (leave
	// unchanged) from an explicit null (clear), matching HandleUpdatePool.
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(c.Request().Body).Decode(&raw); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}

	var upd usergame.TagUpdate
	if nameRaw, ok := raw["name"]; ok {
		var name string
		if err := json.Unmarshal(nameRaw, &name); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid name")
		}
		upd.Name = &name
	}
	if colorRaw, ok := raw["color"]; ok {
		var color *string
		if err := json.Unmarshal(colorRaw, &color); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid color")
		}
		upd.Color = color
		upd.ClearColor = color == nil
	}
	tag, err := usergame.UpdateTag(context.WithoutCancel(c.Request().Context()), h.db, userID, tagID, upd)
	if err != nil {
		return tagWriteError(c, "failed to update tag", "tags: update failed", err)
	}
	return c.JSON(http.StatusOK, toTagResponse(tag))
}

// HandleDeleteTag handles DELETE /api/tags/:id.
func (h *TagsHandler) HandleDeleteTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	if err := usergame.DeleteTag(context.WithoutCancel(c.Request().Context()), h.db, userID, c.Param("id")); err != nil {
		return tagWriteError(c, "failed to delete tag", "tags: delete failed", err)
	}
	return c.NoContent(http.StatusNoContent)
}
