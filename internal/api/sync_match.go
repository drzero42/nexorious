package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/decision"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/logging"
)

// Match, Skip and Unskip are a user's Decision on an External game; the
// rules, the Jobs they touch and their Diff rows, belong to internal/decision.
// These handlers bind the request, call the module and answer its refusals.
// With the option only_this_edition=true a Decision acts on the given edition
// alone (#1452).

// onlyThisEdition reads the only_this_edition query parameter: only "true"
// sets it; anything else acts on the whole set.
func onlyThisEdition(c *echo.Context) bool {
	return c.QueryParam("only_this_edition") == "true"
}

// decisionRefusal is the API error code of a Decision's coded refusal; ok is
// false for any other error.
func decisionRefusal(err error) (code apierror.Code, ok bool) {
	switch {
	case errors.Is(err, externalgame.ErrNotFound):
		return apierror.NotFound, true
	case errors.Is(err, externalgame.ErrEditionsChanged):
		return apierror.GameChanged, true
	case errors.Is(err, decision.ErrStillWorking):
		return apierror.SyncStillWorking, true
	}
	return apierror.Code{}, false
}

// decisionError answers a Decision's error: its refusals as their HTTP
// errors, anything else as a logged 500 with public as its message. ctx is
// the request's.
func decisionError(ctx context.Context, err error, id, op, public string) error {
	if code, ok := decisionRefusal(err); ok {
		return apierror.New(code)
	}
	if errors.Is(err, externalgame.ErrOrphanActionRequired) {
		return echo.NewHTTPError(http.StatusConflict, externalgame.ErrOrphanActionRequired.Error())
	}
	return dbWriteError(ctx, public, "sync: "+op+" failed", err, logging.KeyExternalGameID, id)
}

// HandleMatchExternalGame handles POST /api/sync/external-games/:id/match:
// it resolves an External game and its editions (or, with
// only_this_edition=true, the game alone) to a new IGDB id and writes them to
// the library (decision.Module.Match).
func (h *SyncHandler) HandleMatchExternalGame(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	id := c.Param("id")
	reqCtx := c.Request().Context()

	var body struct {
		IGDBID       int    `json:"igdb_id"`
		OrphanAction string `json:"orphan_action"`
	}
	if err := c.Bind(&body); err != nil || body.IGDBID == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "igdb_id is required")
	}
	req := externalgame.MatchRequest{
		IGDBID: body.IGDBID, IGDBTitle: h.igdbTitleForNewGame(reqCtx, userID, id, body.IGDBID),
		OrphanAction: body.OrphanAction, OnlyThisEdition: onlyThisEdition(c),
	}
	if err := h.decisions.Match(context.WithoutCancel(reqCtx), userID, id, req); err != nil {
		return decisionError(reqCtx, err, id, "match", "failed to match external game")
	}
	return c.NoContent(http.StatusNoContent)
}

// igdbTitleForNewGame looks up the IGDB title of igdbID when a Match of
// the user's External game id would create its games row, so the row takes
// the IGDB title rather than the storefront's (#1455). It returns "" (the row
// takes the storefront title until the metadata fetch replaces it) when the
// game is not the user's, the row exists, IGDB is not configured or a step
// fails. It runs before the Match, so no lock is held while IGDB answers.
func (h *SyncHandler) igdbTitleForNewGame(ctx context.Context, userID, id string, igdbID int) string {
	if !h.igdbClient.Configured() {
		return ""
	}
	needs, err := externalgame.NeedsGameRow(ctx, h.db, userID, id, igdbID)
	if err != nil {
		warnDBError(ctx, "sync: match: check games row, using the storefront title", err,
			logging.KeyExternalGameID, id, "game_id", igdbID)
		return ""
	}
	if !needs {
		return ""
	}
	md, err := h.igdbClient.GetGameByID(ctx, igdbID)
	if err != nil {
		slog.WarnContext(ctx, "sync: match: look up IGDB title, using the storefront title",
			logging.KeyErr, err, "game_id", igdbID, logging.Cat(logging.CategoryExternalAPI))
		return ""
	}
	return md.Title
}

// HandleSkipGame handles POST /api/sync/ignored/:id: it skips an
// External game and its editions (with only_this_edition=true, the game
// alone) and their open items (decision.Module.Skip).
func (h *SyncHandler) HandleSkipGame(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	id := c.Param("id")
	reqCtx := c.Request().Context()
	if err := h.decisions.Skip(context.WithoutCancel(reqCtx), userID, id, onlyThisEdition(c)); err != nil {
		return decisionError(reqCtx, err, id, "skip game", "failed to skip game")
	}
	return c.NoContent(http.StatusNoContent)
}

// maxDecisionIDsPerRequest caps the ids of one Skip the rest or Unskip all
// request: each is its own Decision, so the cap bounds the request's time.
// The SPA sends a longer list in requests of this size.
const maxDecisionIDsPerRequest = 200

// decisionNotDone is a game a Decision on many games (Skip the rest, Unskip
// all) did not decide, with the API error code of the reason.
type decisionNotDone struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

// decideEach binds a body of External game ids and runs decide once per
// distinct id, each its own Decision, so one game's failure neither stops nor
// undoes the others. It answers 200 with the games not decided under the key
// notDoneKey, and refuses an empty list or more than maxDecisionIDsPerRequest
// ids whole. op names the operation in the log.
func decideEach(c *echo.Context, op, notDoneKey string, decide func(ctx context.Context, id string) error) error {
	reqCtx := c.Request().Context()
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := c.Bind(&body); err != nil || len(body.IDs) == 0 {
		return apierror.New(apierror.InvalidBody)
	}
	if len(body.IDs) > maxDecisionIDsPerRequest {
		return apierror.New(apierror.TooManyExternalGameIDs, apierror.P("max", maxDecisionIDsPerRequest))
	}
	ctx := context.WithoutCancel(reqCtx)
	seen := make(map[string]bool, len(body.IDs))
	notDone := []decisionNotDone{}
	for _, id := range body.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		err := decide(ctx, id)
		if err == nil {
			continue
		}
		code, ok := decisionRefusal(err)
		if !ok {
			code = apierror.InternalError
			logDBWriteError(reqCtx, "sync: "+op+" failed", err, logging.KeyExternalGameID, id)
		}
		notDone = append(notDone, decisionNotDone{ID: id, Code: code.ID()})
	}
	return c.JSON(http.StatusOK, map[string]any{notDoneKey: notDone})
}

// HandleSkipGames handles POST /api/sync/ignored, Skip the rest: it skips
// each External game of the body's ids with its editions, each as its own
// Decision (decision.Module.Skip), and answers 200 with the games not
// skipped (decideEach).
func (h *SyncHandler) HandleSkipGames(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	return decideEach(c, "skip the rest: skip game", "not_skipped", func(ctx context.Context, id string) error {
		return h.decisions.Skip(ctx, userID, id, false)
	})
}

// HandleUnskipGames handles DELETE /api/sync/ignored, Unskip all: it unskips
// each External game of the body's ids with its set, each exactly as a single
// Unskip of it (decision.Module.Unskip), and answers 200 with the games not
// unskipped (decideEach). An edition skipped alone is its own set, so only
// it is unskipped.
func (h *SyncHandler) HandleUnskipGames(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	return decideEach(c, "unskip all: unskip game", "not_unskipped", func(ctx context.Context, id string) error {
		return h.decisions.Unskip(ctx, userID, id, false)
	})
}

// HandleUnskipGame handles DELETE /api/sync/ignored/:id. It clears the skip on
// an External game and its editions (with only_this_edition=true, on the game
// alone); matched ones are written to the library at once
// (decision.Module.Unskip).
func (h *SyncHandler) HandleUnskipGame(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	id := c.Param("id")
	reqCtx := c.Request().Context()
	if err := h.decisions.Unskip(context.WithoutCancel(reqCtx), userID, id, onlyThisEdition(c)); err != nil {
		return decisionError(reqCtx, err, id, "unskip", "failed to unskip game")
	}
	return c.NoContent(http.StatusNoContent)
}
