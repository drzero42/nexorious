package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/logging"
)

// codedError is the *apierror.Error err is or wraps, made by the module
// that owns the rule, or nil. A handler answers with it as it is.
func codedError(err error) *apierror.Error {
	var coded *apierror.Error
	if errors.As(err, &coded) {
		return coded
	}
	return nil
}

// dbError logs a failed database read in a handler and returns the 500 the
// handler sends. ctx is the request's ctx the read ran on; see logDBError.
func dbError(ctx context.Context, msg string, err error) error {
	logDBError(ctx, msg, err)
	return apierror.New(apierror.InternalError)
}

// logDBError logs a failed database read in a handler that builds its own
// error response. ctx is the request's ctx the read ran on. When the client
// has gone away the read fails because ctx was cancelled, not because the
// database did, so it logs at Debug rather than as a DB error. args are extra
// attributes for the line.
func logDBError(ctx context.Context, msg string, err error, args ...any) {
	logDBFailure(ctx, slog.LevelError, msg, err, args...)
}

// warnDBError is logDBError for a read whose failure the handler survives: it
// answers without that part of the response, so the failure logs at Warn.
func warnDBError(ctx context.Context, msg string, err error, args ...any) {
	logDBFailure(ctx, slog.LevelWarn, msg, err, args...)
}

// dbWriteError logs a failed database write in a handler and returns the 500
// the handler sends, with public as its message. A write whose failure is
// reported as the generic database error uses dbWriteGenericError instead, so it
// carries that error's code. The write ran detached from
// the request, so a client that went away is not the cause and, unlike
// logDBError, it always logs at Error. Pass the request's ctx, not the
// detached one the write ran on: either carries the logging values, and one
// convention keeps call sites alike. args are extra attributes for the line.
func dbWriteError(ctx context.Context, public, msg string, err error, args ...any) error {
	logDBWriteError(ctx, msg, err, args...)
	return echo.NewHTTPError(http.StatusInternalServerError, public)
}

// dbWriteGenericError is dbWriteError answering with the generic database error.
func dbWriteGenericError(ctx context.Context, msg string, err error, args ...any) error {
	logDBWriteError(ctx, msg, err, args...)
	return apierror.New(apierror.DatabaseError)
}

// logDBWriteError logs a failed database write in a handler that builds its
// own error response; see dbWriteError.
func logDBWriteError(ctx context.Context, msg string, err error, args ...any) {
	args = append([]any{logging.KeyErr, err}, args...)
	slog.ErrorContext(ctx, msg, append(args, logging.Cat(logging.CategoryDB))...)
}

func logDBFailure(ctx context.Context, level slog.Level, msg string, err error, args ...any) {
	args = append([]any{logging.KeyErr, err}, args...)
	if errors.Is(ctx.Err(), context.Canceled) {
		slog.DebugContext(ctx, msg+": client went away", args...)
		return
	}
	slog.Log(ctx, level, msg, append(args, logging.Cat(logging.CategoryDB))...)
}

// codedOrBadRequest answers a refusal worded for the user, such as a sign-in
// internal/storefront refused or a CSV mapping that cannot be used: the
// *apierror.Error it is or wraps, or else a 400 with its text.
func codedOrBadRequest(err error) error {
	if coded := codedError(err); coded != nil {
		return coded
	}
	return echo.NewHTTPError(http.StatusBadRequest, err.Error())
}
