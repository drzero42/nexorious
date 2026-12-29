package api

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/usergame"
)

// setCoverRoute is the route a Custom cover is uploaded to (bodyLimitFor).
const setCoverRoute = "/api/user-games/:id/cover"

// HandleSetCustomCover handles PUT /api/user-games/:id/cover: a multipart form
// with the image as "file". It answers with the game.
func (h *UserGamesHandler) HandleSetCustomCover(c *echo.Context) error {
	userID, id := auth.UserIDFromContext(c), c.Param("id")
	// Before the body is read, so an upload to another user's game is refused
	// at once.
	if err := h.verifyUserGameOwnership(c.Request().Context(), id, userID); err != nil {
		return h.ownershipError(c, err)
	}
	if err := h.storeUploadedCover(c, userID, id); err != nil {
		return err
	}
	return h.answerWithGame(c, "set custom cover: reload")
}

// storeUploadedCover makes the image in the request's form field "file" the
// Custom cover of the user's game. The caller has checked whose game it is.
func (h *UserGamesHandler) storeUploadedCover(c *echo.Context, userID, id string) error {
	header, err := c.FormFile("file")
	if err != nil {
		return apierror.New(apierror.CoverFileRequired)
	}
	file, err := header.Open()
	if err != nil {
		return fileError(c, "set custom cover: open upload", err)
	}
	defer func() { _ = file.Close() }()

	// The upload has arrived: finish also when the client is gone.
	ctx := context.WithoutCancel(c.Request().Context())
	err = usergame.SetCustomCover(ctx, h.db, usergame.SetCustomCoverParams{
		UserID: userID, UserGameID: id, StoragePath: h.storagePath, Image: file,
	})
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fileError(c, "set custom cover: store", err)
	}
	if err != nil {
		return h.httpError(c, err)
	}
	return nil
}

// HandleRemoveCustomCover handles DELETE /api/user-games/:id/cover. It answers
// with the game, which has IGDB's cover again.
func (h *UserGamesHandler) HandleRemoveCustomCover(c *echo.Context) error {
	ctx := context.WithoutCancel(c.Request().Context())
	if err := usergame.RemoveCustomCover(ctx, h.db, auth.UserIDFromContext(c), c.Param("id")); err != nil {
		return h.httpError(c, err)
	}
	return h.answerWithGame(c, "remove custom cover: reload")
}

func (h *UserGamesHandler) answerWithGame(c *echo.Context, what string) error {
	ctx := c.Request().Context()
	ug, err := LoadUserGameDetail(ctx, h.db, c.Param("id"), auth.UserIDFromContext(c))
	if err != nil {
		return dbError(ctx, what, err)
	}
	return c.JSON(http.StatusOK, toUserGameWithPlatformsResponse(*ug))
}

// HandleGetCustomCover handles GET /api/user-games/:id/cover/:name, the URL a
// game with a Custom cover is sent with. The name is there to change the URL
// with the cover; whatever it says, the game's present cover is served. The
// browser asks again on every use, so signing out takes the cover away.
func (h *UserGamesHandler) HandleGetCustomCover(c *echo.Context) error {
	ctx := c.Request().Context()
	var name *string
	if err := h.db.NewRaw(`SELECT custom_cover FROM user_games WHERE id = ? AND user_id = ?`,
		c.Param("id"), auth.UserIDFromContext(c)).Scan(ctx, &name); err != nil {
		return h.ownershipError(c, err)
	}
	if name == nil {
		return apierror.New(apierror.CustomCoverNotFound)
	}
	f, err := os.Open(customcover.Path(h.storagePath, *name)) //nolint:gosec // the name is one customcover.Save made, read from the database
	if errors.Is(err, fs.ErrNotExist) {
		return apierror.New(apierror.CustomCoverNotFound)
	}
	if err != nil {
		return fileError(c, "get custom cover: open", err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return fileError(c, "get custom cover: stat", err)
	}
	header := c.Response().Header()
	header.Set("Content-Type", "image/jpeg")
	header.Set("Cache-Control", "private, no-cache")
	header.Set("ETag", `"`+*name+`"`)
	http.ServeContent(c.Response(), c.Request(), "", info.ModTime(), f)
	return nil
}

// fileError logs a failed file operation and answers 500.
func fileError(c *echo.Context, what string, err error) error {
	slog.ErrorContext(c.Request().Context(), what, logging.KeyErr, err)
	return apierror.New(apierror.InternalError)
}
