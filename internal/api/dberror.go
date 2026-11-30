package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/logging"
)

// dbError logs a failed database read in a handler and returns the 500 the
// handler sends. ctx is the request's ctx the read ran on. When the client has
// gone away the read fails because ctx was cancelled, not because the database
// did, so it logs at Debug rather than as a DB error.
func dbError(ctx context.Context, msg string, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		slog.DebugContext(ctx, msg+": client went away", logging.KeyErr, err)
	} else {
		slog.ErrorContext(ctx, msg, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
	return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
}
