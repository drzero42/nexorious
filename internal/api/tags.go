package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/db/models"
)

// TagsHandler handles tag CRUD endpoints.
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
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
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

// HandleCreateTag handles POST /api/tags.
func (h *TagsHandler) HandleCreateTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req createTagRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	name, err := validateName(req.Name, 100)
	if err != nil {
		return err
	}
	req.Name = name

	now := time.Now().UTC()
	id := uuid.NewString()

	var tag tagResponse
	err = h.db.NewRaw(`
		INSERT INTO tags (id, user_id, name, color, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		RETURNING id, user_id, name, color, created_at, updated_at`,
		id, userID, req.Name, req.Color, now, now,
	).Scan(context.WithoutCancel(c.Request().Context()), &tag)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return echo.NewHTTPError(http.StatusConflict, "tag name already exists")
		}
		return dbWriteError(c.Request().Context(), "failed to create tag", "tags: create failed", err)
	}

	return c.JSON(http.StatusCreated, tag)
}

// HandleUpdateTag handles PUT /api/tags/:id.
func (h *TagsHandler) HandleUpdateTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	tagID := c.Param("id")

	// Decode into a raw map so we can distinguish an absent field (leave
	// unchanged) from an explicit null (clear), matching HandleUpdatePool.
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(c.Request().Body).Decode(&raw); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	// Build dynamic SET clause.
	q := h.db.NewUpdate().
		TableExpr("tags").
		Set("updated_at = ?", time.Now().UTC())
	hasFields := false

	if nameRaw, ok := raw["name"]; ok {
		var nameStr string
		if err := json.Unmarshal(nameRaw, &nameStr); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid name")
		}
		name, err := validateName(nameStr, 100)
		if err != nil {
			return err
		}
		q = q.Set("name = ?", name)
		hasFields = true
	}
	if colorRaw, ok := raw["color"]; ok {
		var color *string
		if err := json.Unmarshal(colorRaw, &color); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid color")
		}
		q = q.Set("color = ?", color)
		hasFields = true
	}

	if !hasFields {
		return errNoFieldsToUpdate()
	}

	var tag tagResponse
	err := q.
		Where("id = ? AND user_id = ?", tagID, userID).
		Returning("id, user_id, name, color, created_at, updated_at").
		Scan(context.WithoutCancel(c.Request().Context()), &tag)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusNotFound, "not found")
		}
		if db.IsUniqueViolation(err) {
			return echo.NewHTTPError(http.StatusConflict, "tag name already exists")
		}
		return dbWriteError(c.Request().Context(), "failed to update tag", "tags: update failed", err)
	}

	return c.JSON(http.StatusOK, tag)
}

// HandleDeleteTag handles DELETE /api/tags/:id.
func (h *TagsHandler) HandleDeleteTag(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	tagID := c.Param("id")

	result, err := h.db.NewRaw(
		`DELETE FROM tags WHERE id = ? AND user_id = ?`,
		tagID, userID,
	).Exec(context.WithoutCancel(c.Request().Context()))
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to delete tag", "tags: delete failed", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to delete tag", "tags: delete: rows affected failed", err)
	}
	if rows == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}

	return c.NoContent(http.StatusNoContent)
}
