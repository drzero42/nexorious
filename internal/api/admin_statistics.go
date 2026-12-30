package api

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
)

// AdminStatisticsResponse holds the instance-wide numbers of the admin
// dashboard.
type AdminStatisticsResponse struct {
	// TotalGames is the sum of every user's own total: the games in their
	// Library, without wishlisted ones. A game two users have counts twice.
	TotalGames int `json:"total_games"`
}

// AdminStatisticsHandler serves GET /api/admin/statistics.
type AdminStatisticsHandler struct {
	db *bun.DB
}

func NewAdminStatisticsHandler(db *bun.DB) *AdminStatisticsHandler {
	return &AdminStatisticsHandler{db: db}
}

// HandleGet returns the statistics, counted live.
func (h *AdminStatisticsHandler) HandleGet(c *echo.Context) error {
	ctx := c.Request().Context()
	total, err := h.db.NewSelect().
		TableExpr("user_games").
		Where("is_wishlisted = ?", false).
		Count(ctx)
	if err != nil {
		return dbError(ctx, "admin statistics: total games", err)
	}
	return c.JSON(http.StatusOK, AdminStatisticsResponse{TotalGames: int(total)})
}
