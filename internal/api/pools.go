package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/pool"
)

// PoolsHandler handles /api/pools endpoints (Play Planning, #955).
type PoolsHandler struct {
	db *bun.DB
}

// NewPoolsHandler returns a new PoolsHandler.
func NewPoolsHandler(db *bun.DB) *PoolsHandler {
	return &PoolsHandler{db: db}
}

// poolListItem is the response shape for GET /api/pools.
type poolListItem struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Color          *string `json:"color"`
	Position       int     `json:"position"`
	HasFilter      bool    `json:"has_filter"`
	QueueCount     int64   `json:"queue_count"`
	CandidateCount int64   `json:"candidate_count"`
}

// poolResponse is the response shape for create/update.
type poolResponse struct {
	ID        string          `json:"id"`
	UserID    string          `json:"user_id"`
	Name      string          `json:"name"`
	Color     *string         `json:"color"`
	Position  int             `json:"position"`
	Filter    json.RawMessage `json:"filter"`
	HasFilter bool            `json:"has_filter"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// HandleListPools handles GET /api/pools.
func (h *PoolsHandler) HandleListPools(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	var pools []poolListItem
	err := h.db.NewRaw(`
		SELECT p.id, p.name, p.color, p.position,
		       (p.filter IS NOT NULL) AS has_filter,
		       COUNT(pg.id) FILTER (WHERE pg.position IS NOT NULL) AS queue_count,
		       COUNT(pg.id) FILTER (WHERE pg.position IS NULL)     AS candidate_count
		FROM pools p
		LEFT JOIN pool_games pg ON pg.pool_id = p.id
		WHERE p.user_id = ?
		GROUP BY p.id
		ORDER BY p.position`,
		userID,
	).Scan(c.Request().Context(), &pools)
	if err != nil {
		return dbError(c.Request().Context(), "list pools: query", err)
	}
	if pools == nil {
		pools = []poolListItem{}
	}
	return c.JSON(http.StatusOK, pools)
}

// createPoolRequest is the body for POST /api/pools.
type createPoolRequest struct {
	Name   string          `json:"name"`
	Color  *string         `json:"color"`
	Filter json.RawMessage `json:"filter"`
}

// HandleCreatePool handles POST /api/pools.
func (h *PoolsHandler) HandleCreatePool(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}

	var req createPoolRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	name, err := validateName(req.Name, 100)
	if err != nil {
		return err
	}
	req.Name = name

	p, err := pool.Create(context.WithoutCancel(c.Request().Context()), h.db, pool.CreateParams{
		UserID: userID, Name: req.Name, Color: req.Color, Filter: req.Filter,
	})
	if err != nil {
		return poolError(c, err, "", "failed to create pool", "pools: create failed")
	}
	return c.JSON(http.StatusCreated, toPoolResponse(p))
}

// updatePoolRequest is documented inline; PUT decodes into a raw map to detect
// which fields were present (absent → unchanged).

// HandleUpdatePool handles PUT /api/pools/:id.
func (h *PoolsHandler) HandleUpdatePool(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(c.Request().Body).Decode(&raw); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}

	params := pool.UpdateParams{UserID: userID, PoolID: poolID}
	if nameRaw, ok := raw["name"]; ok {
		var nameStr string
		if err := json.Unmarshal(nameRaw, &nameStr); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid name")
		}
		name, err := validateName(nameStr, 100)
		if err != nil {
			return err
		}
		params.Name = &name
	}
	if colorRaw, ok := raw["color"]; ok {
		if err := json.Unmarshal(colorRaw, &params.Color); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid color")
		}
		params.SetColor = true
	}
	if filterRaw, ok := raw["filter"]; ok {
		params.Filter = filterRaw
		params.SetFilter = true
	}
	if params.Name == nil && !params.SetColor && !params.SetFilter {
		return errNoFieldsToUpdate()
	}

	p, err := pool.Update(context.WithoutCancel(c.Request().Context()), h.db, params)
	if err != nil {
		return poolError(c, err, "", "failed to update pool", "pools: update failed")
	}
	return c.JSON(http.StatusOK, toPoolResponse(p))
}

// HandleDeletePool handles DELETE /api/pools/:id.
func (h *PoolsHandler) HandleDeletePool(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")

	if err := pool.Delete(context.WithoutCancel(c.Request().Context()), h.db, userID, poolID); err != nil {
		return poolError(c, err, "", "failed to delete pool", "pools: delete failed")
	}
	return c.NoContent(http.StatusNoContent)
}

// reorderRequest is the body for POST /api/pools/reorder and PUT queue.
type reorderRequest struct {
	IDs []string `json:"ids"`
}

// HandleReorderPools handles POST /api/pools/reorder — renumber pools.position
// contiguous in the given order, in a txn. Only the caller's own pools move.
func (h *PoolsHandler) HandleReorderPools(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	var req reorderRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}

	if err := pool.Reorder(context.WithoutCancel(c.Request().Context()), h.db, userID, req.IDs); err != nil {
		return dbWriteError(c.Request().Context(), "failed to reorder pools", "pools: reorder failed", err)
	}
	return c.NoContent(http.StatusNoContent)
}

// poolDetailResponse is the response for GET /api/pools/:id.
type poolDetailResponse struct {
	poolResponse
	Queue      []userGameWithPlatformsResponse `json:"queue"`
	Candidates []userGameWithPlatformsResponse `json:"candidates"`
}

// poolMember pairs a user_game id with its queue position (NULL = candidate).
type poolMember struct {
	UserGameID string `bun:"user_game_id"`
	Position   *int   `bun:"position"`
}

// loadPoolMembers returns the members of userID's pool poolID: queued first by
// (position, created_at), then candidates by created_at. It names the owner
// itself rather than trusting the caller's ownership check.
func loadPoolMembers(ctx context.Context, db *bun.DB, poolID, userID string) ([]poolMember, error) {
	var members []poolMember
	err := db.NewRaw(`
		SELECT pg.user_game_id, pg.position
		FROM pool_games pg
		JOIN pools p ON p.id = pg.pool_id AND p.user_id = ?
		WHERE pg.pool_id = ?
		ORDER BY (pg.position IS NULL), pg.position, pg.created_at`,
		userID, poolID,
	).Scan(ctx, &members)
	return members, err
}

// HandleGetPool handles GET /api/pools/:id — pool meta + members inline.
func (h *PoolsHandler) HandleGetPool(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")
	ctx := c.Request().Context()

	var pool poolResponse
	err := h.db.NewRaw(`
		SELECT id, user_id, name, color, position, filter, created_at, updated_at
		FROM pools WHERE id = ? AND user_id = ?`,
		poolID, userID,
	).Scan(ctx, &pool)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.NotFound)
		}
		return dbError(ctx, "get pool: query pool", err)
	}
	pool.HasFilter = pool.Filter != nil

	members, err := loadPoolMembers(ctx, h.db, poolID, userID)
	if err != nil {
		return dbError(ctx, "get pool: query members", err)
	}

	detail := poolDetailResponse{
		poolResponse: pool,
		Queue:        []userGameWithPlatformsResponse{},
		Candidates:   []userGameWithPlatformsResponse{},
	}
	if len(members) == 0 {
		return c.JSON(http.StatusOK, detail)
	}

	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.UserGameID
	}
	cards, err := h.loadUserGameCards(ctx, ids)
	if err != nil {
		return dbError(ctx, "get pool: load games", err)
	}
	for _, m := range members {
		card, ok := cards[m.UserGameID]
		if !ok {
			continue
		}
		if m.Position != nil {
			detail.Queue = append(detail.Queue, card)
		} else {
			detail.Candidates = append(detail.Candidates, card)
		}
	}
	return c.JSON(http.StatusOK, detail)
}

// loadUserGameCards fetches user_games with relations for a set of ids and
// returns them keyed by id, reusing the list-item DTO shape.
func (h *PoolsHandler) loadUserGameCards(ctx context.Context, ids []string) (map[string]userGameWithPlatformsResponse, error) {
	userGames, err := LoadUserGameCardsByIDs(ctx, h.db, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]userGameWithPlatformsResponse, len(userGames))
	for _, ug := range userGames {
		out[ug.ID] = toUserGameWithPlatformsResponse(ug)
	}
	return out, nil
}

// poolMembershipResponse is one element of GET /api/pools/memberships — a pool
// the given user_game belongs to, with its queue position (NULL = candidate).
type poolMembershipResponse struct {
	PoolID   string `json:"pool_id" bun:"pool_id"`
	Position *int   `json:"position" bun:"position"`
}

// HandleListGameMemberships handles GET /api/pools/memberships?user_game_id=:id —
// the pools a given user_game belongs to, for the Add-to-pool toggle (#971).
// Returns an empty array when the game is in no pools; 404 if the user_game does
// not exist or is not the caller's.
func (h *PoolsHandler) HandleListGameMemberships(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	userGameID := c.QueryParam("user_game_id")
	if userGameID == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "user_game_id is required")
	}
	ctx := c.Request().Context()

	// user_game must exist and belong to the caller.
	ugOK, err := h.db.NewSelect().Table("user_games").
		Where("id = ? AND user_id = ?", userGameID, userID).Exists(ctx)
	if err != nil {
		return dbError(ctx, "list game memberships: check user game", err)
	}
	if !ugOK {
		return apierror.New(apierror.NotFound)
	}

	memberships := []poolMembershipResponse{}
	err = h.db.NewRaw(`
		SELECT pg.pool_id, pg.position
		FROM pool_games pg
		JOIN pools p ON p.id = pg.pool_id
		WHERE p.user_id = ? AND pg.user_game_id = ?
		ORDER BY p.position`,
		userID, userGameID,
	).Scan(ctx, &memberships)
	if err != nil {
		return dbError(ctx, "list game memberships: query", err)
	}
	return c.JSON(http.StatusOK, memberships)
}

// addPoolGameRequest is the body for POST /api/pools/:id/games.
type addPoolGameRequest struct {
	UserGameID string `json:"user_game_id"`
}

// HandleAddPoolGame handles POST /api/pools/:id/games — insert as a Candidate.
// Idempotent: re-adding an existing member is a 200 no-op. Pools never create
// user_games; the user_game must already exist and belong to the user.
func (h *PoolsHandler) HandleAddPoolGame(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")

	var req addPoolGameRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	if req.UserGameID == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "user_game_id is required")
	}
	ctx := c.Request().Context()

	if err := pool.AddMember(context.WithoutCancel(ctx), h.db, userID, poolID, req.UserGameID); err != nil {
		return poolError(c, err, "add pool game", "", "pools: add game failed")
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// bulkAddPoolGamesRequest is the body for POST /api/pools/:id/games/bulk.
type bulkAddPoolGamesRequest struct {
	UserGameIDs []string `json:"user_game_ids"`
}

// HandleBulkAddPoolGames handles POST /api/pools/:id/games/bulk — add many games
// as Candidates in a single statement. Mirrors HandleAddPoolGame: pool must
// belong to the caller (404 otherwise); only the caller's own user_games are
// inserted (foreign ids are silently skipped). Idempotent on
// (pool_id, user_game_id). Returns {"added": <newly-inserted count>}.
func (h *PoolsHandler) HandleBulkAddPoolGames(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")

	var req bulkAddPoolGamesRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := c.Request().Context()

	added, err := pool.AddMembers(context.WithoutCancel(ctx), h.db, userID, poolID, req.UserGameIDs)
	if err != nil {
		return poolError(c, err, "bulk add pool games", "", "pools: bulk add games failed")
	}
	return c.JSON(http.StatusOK, map[string]int64{"added": added})
}

// HandleRemovePoolGame handles DELETE /api/pools/:id/games/:userGameId.
func (h *PoolsHandler) HandleRemovePoolGame(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")
	userGameID := c.Param("userGameId")

	if err := pool.RemoveMember(context.WithoutCancel(c.Request().Context()), h.db, userID, poolID, userGameID); err != nil {
		return poolError(c, err, "", "", "pools: remove game failed")
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleSetQueue handles PUT /api/pools/:id/queue — declarative queue state.
// Body {ids:[…ordered]} is the desired queued set: every id must already be a
// member (else 400); each listed id gets position = index; any member not in
// the list is demoted to Candidate (position NULL). Atomic.
func (h *PoolsHandler) HandleSetQueue(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if userID == "" {
		return apierror.New(apierror.Unauthorized)
	}
	poolID := c.Param("id")

	var req reorderRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody)
	}
	ctx := c.Request().Context()

	if err := pool.SetQueue(context.WithoutCancel(ctx), h.db, userID, poolID, req.IDs); err != nil {
		return poolError(c, err, "set queue", "", "pools: set queue failed")
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// toPoolResponse maps a pool the module returned to the create/update body.
func toPoolResponse(p pool.Pool) poolResponse {
	return poolResponse{
		ID: p.ID, UserID: p.UserID, Name: p.Name, Color: p.Color, Position: p.Position,
		Filter: p.Filter, HasFilter: p.Filter != nil, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// poolError answers an error from internal/pool. A failed check (the pool
// or user game is the caller's) is a failed read, logged as "<op>: check
// <what>". Any other database error is a failed write, answered with public
// as its message, or the generic database error when public is empty.
func poolError(c *echo.Context, err error, op, public, logMsg string) error {
	ctx := c.Request().Context()
	var fe *pool.FilterError
	var ce *pool.CheckError
	switch {
	case errors.As(err, &fe):
		return echo.NewHTTPError(http.StatusBadRequest, fe.Error())
	case errors.Is(err, pool.ErrNotFound):
		return apierror.New(apierror.NotFound)
	case errors.Is(err, pool.ErrUserGameNotFound):
		return apierror.New(apierror.UserGameRefNotFound)
	case errors.Is(err, pool.ErrNameTaken):
		return apierror.New(apierror.PoolNameTaken)
	case errors.Is(err, pool.ErrNotAllMembers):
		return echo.NewHTTPError(http.StatusBadRequest, "all ids must already be pool members")
	case errors.As(err, &ce):
		return dbError(ctx, op+": check "+ce.What, ce.Err)
	case public == "":
		return dbWriteGenericError(ctx, logMsg, err)
	}
	return dbWriteError(ctx, public, logMsg, err)
}
