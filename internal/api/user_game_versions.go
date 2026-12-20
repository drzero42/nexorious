package api

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/gameversion"
)

// HandleGetUserGameVersions handles GET /api/user-games/:id/versions: the
// user's other versions of the user game's game, their remakes and remasters
// of it, and for a remake or remaster, the game it remakes
// (internal/gameversion). It reads only the database.
func (h *UserGamesHandler) HandleGetUserGameVersions(c *echo.Context) error {
	ctx := c.Request().Context()
	related, err := gameversion.ForUserGame(ctx, h.db, auth.UserIDFromContext(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserGameNotFound)
		}
		return dbError(ctx, "get user game versions", err)
	}
	return c.JSON(http.StatusOK, related)
}
