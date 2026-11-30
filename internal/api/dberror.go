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
// handler sends. ctx is the request's ctx the read ran on; see logDBError.
func dbError(ctx context.Context, msg string, err error) error {
	logDBError(ctx, msg, err)
	return echo.NewHTTPError(http.StatusInternalServerError, "internal server error")
}

// logDBError logs a failed database read in a handler that builds its own
// error response. ctx is the request's ctx the read ran on. When the client
// has gone away the read fails because ctx was cancelled, not because the
// database did, so it logs at Debug rather than as a DB error. args are extra
// attributes for the line.
func logDBError(ctx context.Context, msg string, err error, args ...any) {
	args = append([]any{logging.KeyErr, err}, args...)
	if errors.Is(ctx.Err(), context.Canceled) {
		slog.DebugContext(ctx, msg+": client went away", args...)
		return
	}
	slog.ErrorContext(ctx, msg, append(args, logging.Cat(logging.CategoryDB))...)
}
