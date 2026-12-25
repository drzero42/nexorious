package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/gamedlc"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
)

// GamesHandler handles /api/games endpoints.
type GamesHandler struct {
	db   *bun.DB
	igdb *igdb.Client
	cfg  *config.Config
	lc   *joblifecycle.Module
}

// NewGamesHandler creates a GamesHandler.
func NewGamesHandler(db *bun.DB, igdbClient *igdb.Client, cfg *config.Config, lc *joblifecycle.Module) *GamesHandler {
	return &GamesHandler{db: db, igdb: igdbClient, cfg: cfg, lc: lc}
}

// IGDBGameCandidate is the response shape for IGDB search results.
type IGDBGameCandidate struct {
	IgdbID                     int      `json:"igdb_id"`
	IgdbSlug                   string   `json:"igdb_slug"`
	Title                      string   `json:"title"`
	ReleaseDate                *string  `json:"release_date"`
	CoverArtUrl                *string  `json:"cover_art_url"`
	Description                *string  `json:"description"`
	Platforms                  []string `json:"platforms"`
	PlatformIDs                []int    `json:"platform_ids"`
	HowlongtobeatMain          *float64 `json:"howlongtobeat_main"`
	HowlongtobeatExtra         *float64 `json:"howlongtobeat_extra"`
	HowlongtobeatCompletionist *float64 `json:"howlongtobeat_completionist"`
	// UserGameID is the id of the requesting user's existing library entry for
	// this game, or nil when the game is not yet in their library. It lets the
	// Add Game UI surface "already in library"/"already in wishlist" and link
	// to the detail page instead of re-adding (#856).
	UserGameID *string `json:"user_game_id"`
	// UserGameIsWishlisted is set alongside UserGameID (non-nil) and indicates
	// whether the existing entry is a wishlist-only entry (true) or a regular
	// library entry (false). Nil when UserGameID is nil.
	UserGameIsWishlisted *bool `json:"user_game_is_wishlisted"`
}

// IGDBSearchResponse wraps IGDB search results.
type IGDBSearchResponse struct {
	Games []IGDBGameCandidate `json:"games"`
	Total int                 `json:"total"`
}

// IGDBSearchRequest is the request body for POST /api/games/search/igdb.
type IGDBSearchRequest struct {
	Query          string  `json:"query"`
	Limit          int     `json:"limit"`
	ExternalGameID *string `json:"external_game_id,omitempty"`
	// Show is which entries the search shows: "games", "dlc" or "all"
	// (enum.IGDBSearchShow). Absent means "all" (#2097).
	Show enum.IGDBSearchShow `json:"show,omitempty"`
}

// IGDBImportRequest is the request body for POST /api/games/igdb-import.
// A download_cover_art field from an older client is ignored: igdbgame decides
// whether to download the cover.
type IGDBImportRequest struct {
	IgdbID int `json:"igdb_id"`
}

// HandleSearchIGDB handles POST /api/games/search/igdb.
func (h *GamesHandler) HandleSearchIGDB(c *echo.Context) error {
	var req IGDBSearchRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}
	if req.Query == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "query is required"})
	}
	if req.Limit <= 0 {
		req.Limit = 10
	}
	if req.Limit > 50 {
		req.Limit = 50
	}
	if req.Show == "" {
		req.Show = enum.IGDBSearchShowAll
	}
	if !req.Show.Valid() {
		return apierror.New(apierror.InvalidSearchShow).InErrorField()
	}

	ctx := c.Request().Context()
	userID := auth.UserIDFromContext(c)

	var platformIDs []int
	if req.ExternalGameID != nil && *req.ExternalGameID != "" {
		var exists bool
		if err := h.db.NewRaw(
			`SELECT EXISTS(SELECT 1 FROM external_games WHERE id = ? AND user_id = ?)`,
			*req.ExternalGameID, userID,
		).Scan(ctx, &exists); err != nil {
			logDBError(ctx, "games: check external game ownership failed", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "ownership check failed"})
		}
		if !exists {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "external_game not found or not owned by user"})
		}

		if ids, perErr := externalgame.IGDBPlatformIDs(ctx, h.db, *req.ExternalGameID); perErr == nil {
			platformIDs = ids
		} else {
			slog.DebugContext(ctx, "HandleSearchIGDB: platform resolution failed, falling back to unfiltered",
				logging.KeyExternalGameID, *req.ExternalGameID, logging.KeyErr, perErr)
		}
	}

	if !h.igdb.Configured() {
		return h.mapIGDBError(c, igdb.ErrIGDBNotConfigured)
	}

	results, err := h.searchIGDBWithIDInference(ctx, req.Query, req.Limit, platformIDs, req.Show)
	if err != nil {
		return h.mapIGDBError(c, err)
	}

	candidates := make([]IGDBGameCandidate, len(results))
	for i, md := range results {
		candidates[i] = metadataToCandidate(md)
	}
	if err := h.annotateLibraryMembership(ctx, userID, candidates); err != nil {
		// Annotation is best-effort enrichment; a failure here should not break
		// search. Log and return unannotated results.
		slog.ErrorContext(ctx, "HandleSearchIGDB: library membership annotation failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
	return c.JSON(http.StatusOK, IGDBSearchResponse{
		Games: candidates,
		Total: len(candidates),
	})
}

// igdbIDQueryPattern matches the explicit "igdb:NNNN" ID-lookup form
// (case-insensitive); the digits are captured in group 1.
var igdbIDQueryPattern = regexp.MustCompile(`(?i)^igdb:(\d+)$`)

// bareIDQueryPattern matches a query that is only digits, e.g. "1020".
var bareIDQueryPattern = regexp.MustCompile(`^\d+$`)

// searchIGDBWithIDInference runs the IGDB search with query-level ID inference,
// mirroring the convenience the web search box used to implement client-side
// (issue #1153) so every front-end behaves identically:
//   - "igdb:NNNN" (case-insensitive) → pure ID lookup, no name search.
//   - bare "NNNN" → ID lookup AND name search, merged & deduped by igdb_id with
//     the ID match pinned first (keeps purely-numeric titles like "2048"
//     discoverable by name).
//   - anything else → ordinary name search.
//
// show filters the name search only: an ID lookup asks for that exact entry.
//
// A not-found ID lookup is non-fatal: for the bare form it falls through to the
// name results; for the explicit form it yields an empty list (search
// semantics) rather than a 404.
func (h *GamesHandler) searchIGDBWithIDInference(ctx context.Context, query string, limit int, platformIDs []int, show enum.IGDBSearchShow) ([]igdb.GameMetadata, error) {
	if m := igdbIDQueryPattern.FindStringSubmatch(query); m != nil {
		id, err := strconv.Atoi(m[1])
		if err != nil {
			// Overflowing id can never match a real game.
			return nil, nil
		}
		md, err := h.igdb.GetGameByID(ctx, id)
		if err != nil {
			if errors.Is(err, igdb.ErrGameNotFound) {
				return nil, nil
			}
			return nil, err
		}
		return []igdb.GameMetadata{*md}, nil
	}

	if bareIDQueryPattern.MatchString(query) {
		if id, err := strconv.Atoi(query); err == nil {
			var idMatch *igdb.GameMetadata
			switch md, lookupErr := h.igdb.GetGameByID(ctx, id); {
			case lookupErr == nil:
				idMatch = md
			case errors.Is(lookupErr, igdb.ErrGameNotFound):
				// No game at that id — keep only the name results below.
			default:
				return nil, lookupErr
			}
			nameResults, err := h.igdb.SearchGames(ctx, query, limit, platformIDs, show, igdb.WithAlternativeNames)
			if err != nil {
				return nil, err
			}
			return mergeIGDBByID(idMatch, nameResults), nil
		}
		// Numeric but overflows int — fall through to a plain name search.
	}

	return h.igdb.SearchGames(ctx, query, limit, platformIDs, show, igdb.WithAlternativeNames)
}

// mergeIGDBByID prepends an ID-lookup match (if any) to name-search results,
// deduped by igdb_id so a game found both ways appears once, pinned first.
func mergeIGDBByID(idMatch *igdb.GameMetadata, nameResults []igdb.GameMetadata) []igdb.GameMetadata {
	if idMatch == nil {
		return nameResults
	}
	merged := make([]igdb.GameMetadata, 0, len(nameResults)+1)
	merged = append(merged, *idMatch)
	for _, g := range nameResults {
		if g.IgdbID != idMatch.IgdbID {
			merged = append(merged, g)
		}
	}
	return merged
}

// HandleGetIGDBGame handles GET /api/games/igdb/:igdb_id.
func (h *GamesHandler) HandleGetIGDBGame(c *echo.Context) error {
	igdbIDStr := c.Param("igdb_id")
	igdbID, err := strconv.Atoi(igdbIDStr)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid IGDB ID"})
	}
	if !h.igdb.Configured() {
		return h.mapIGDBError(c, igdb.ErrIGDBNotConfigured)
	}

	ctx := c.Request().Context()
	md, err := h.igdb.GetGameByID(ctx, igdbID)
	if err != nil {
		return h.mapIGDBError(c, err)
	}

	candidates := []IGDBGameCandidate{metadataToCandidate(*md)}
	if err := h.annotateLibraryMembership(ctx, auth.UserIDFromContext(c), candidates); err != nil {
		slog.ErrorContext(ctx, "HandleGetIGDBGame: library membership annotation failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
	return c.JSON(http.StatusOK, IGDBSearchResponse{
		Games: candidates,
		Total: 1,
	})
}

// HandleListIGDBDLC handles GET /api/games/igdb/:igdb_id/dlc: the game's DLC
// as IGDB lists it now (enum.DLCGameTypes), each marked when the user has
// added it. It backs the Add DLC dialog, which the user opens; a game's page
// never calls it (#2017).
func (h *GamesHandler) HandleListIGDBDLC(c *echo.Context) error {
	igdbID, err := strconv.Atoi(c.Param("igdb_id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid IGDB ID"})
	}
	if !h.igdb.Configured() {
		return h.mapIGDBError(c, igdb.ErrIGDBNotConfigured)
	}

	ctx := c.Request().Context()
	results, err := h.igdb.ListDLC(ctx, igdbID, enum.DLCGameTypes)
	if err != nil {
		return h.mapIGDBError(c, err)
	}
	candidates := make([]IGDBGameCandidate, len(results))
	for i, md := range results {
		candidates[i] = metadataToCandidate(md)
	}
	if err := h.annotateLibraryMembership(ctx, auth.UserIDFromContext(c), candidates); err != nil {
		slog.ErrorContext(ctx, "HandleListIGDBDLC: library membership annotation failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
	}
	return c.JSON(http.StatusOK, IGDBSearchResponse{Games: candidates, Total: len(candidates)})
}

// HandleImportFromIGDB handles POST /api/games/igdb-import.
func (h *GamesHandler) HandleImportFromIGDB(c *echo.Context) error {
	var req IGDBImportRequest
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidRequestBody).InErrorField()
	}
	if req.IgdbID == 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "igdb_id is required"})
	}
	if !h.igdb.Configured() {
		return h.mapIGDBError(c, igdb.ErrIGDBNotConfigured)
	}

	ctx := c.Request().Context()
	id := int32(req.IgdbID) //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)

	// A game whose row has metadata is left alone and returned; a stub is
	// filled in.
	existing, exists, err := h.loadGame(ctx, id)
	if err != nil {
		logDBFailure(ctx, slog.LevelError, "games: load game for IGDB import failed", err)
		return apierror.New(apierror.DatabaseError).InErrorField()
	}
	if exists && !igdbgame.IsStub(existing) {
		return c.JSON(http.StatusOK, existing)
	}

	f, err := igdbgame.Fetch(ctx, h.db, h.igdb, h.cfg.StoragePath, id)
	if err != nil {
		return h.mapIGDBError(c, err)
	}

	// The row is written whether or not the client is still waiting.
	wctx := context.WithoutCancel(ctx)
	written, inserted := false, false
	if exists {
		written, err = igdbgame.Write(wctx, h.db, id, f)
	}
	if err == nil && !written {
		inserted, err = igdbgame.Insert(wctx, h.db, f)
	}
	if err != nil {
		logDBWriteError(ctx, "games: create from IGDB failed", err, "game_id", id)
		return apierror.New(apierror.DatabaseError).InErrorField()
	}

	game, _, err := h.loadGame(wctx, id)
	if err != nil {
		logDBFailure(ctx, slog.LevelError, "games: load created game failed", err)
		return apierror.New(apierror.DatabaseError).InErrorField()
	}
	if !inserted {
		return c.JSON(http.StatusOK, game)
	}
	return c.JSON(http.StatusCreated, game)
}

// loadGame loads the games row of id and reports whether it exists.
func (h *GamesHandler) loadGame(ctx context.Context, id int32) (*models.Game, bool, error) {
	var game models.Game
	err := h.db.NewSelect().Model(&game).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &game, true, nil
}

// startMaintenanceRefresh creates a refresh Job owned by userID with its
// dispatch, through the Job lifecycle module, and returns its id. When an
// equivalent Job (the same job_type, source system) is already active it
// returns that Job's id and creates nothing. Creating the Job does not depend
// on the client still waiting, so it runs detached from ctx.
func (h *GamesHandler) startMaintenanceRefresh(ctx context.Context, userID, jobType string) (string, error) {
	c, err := h.lc.CreateWithDispatch(context.WithoutCancel(ctx), joblifecycle.NewJob{
		UserID: userID, JobType: jobType, Source: models.JobSourceSystem, Priority: models.JobPriorityLow,
	})
	return c.JobID, err
}

// HandleStartMetadataRefreshJob handles POST /api/games/metadata/refresh-job.
// Admin-only: creates the refresh Job with its dispatch.
func (h *GamesHandler) HandleStartMetadataRefreshJob(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	if !auth.IsAdminFromContext(c) {
		return apierror.New(apierror.Forbidden)
	}

	ctx := c.Request().Context()
	jobID, err := h.startMaintenanceRefresh(ctx, userID, models.JobTypeMetadataRefresh)
	if err != nil {
		slog.ErrorContext(ctx, "failed to start metadata refresh", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to queue metadata refresh")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"message": "Metadata refresh job queued",
		"job_id":  jobID,
	})
}

// HandleStartStoreLinkRefreshJob handles POST /api/games/store-links/refresh-job.
// Admin-only: creates a global, forced store-link re-resolution Job with its dispatch.
func (h *GamesHandler) HandleStartStoreLinkRefreshJob(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if !auth.IsAdminFromContext(c) {
		return apierror.New(apierror.Forbidden)
	}

	ctx := c.Request().Context()
	jobID, err := h.startMaintenanceRefresh(ctx, userID, models.JobTypeStoreLinkRefresh)
	if err != nil {
		slog.ErrorContext(ctx, "failed to start store-link refresh", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to queue store link refresh")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"message": "Store link refresh job queued",
		"job_id":  jobID,
	})
}

func (h *GamesHandler) mapIGDBError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, igdb.ErrIGDBNotConfigured):
		return apierror.New(apierror.IGDBNotConfigured).InErrorField()
	case errors.Is(err, igdb.ErrGameNotFound):
		return apierror.New(apierror.IGDBGameNotFound).InErrorField()
	case errors.Is(err, igdb.ErrTwitchAuth):
		return apierror.New(apierror.IGDBAuthFailed).InErrorField()
	default:
		return apierror.New(apierror.IGDBError, apierror.P("error", err.Error())).InErrorField()
	}
}

// annotateLibraryMembership stamps UserGameID and UserGameIsWishlisted onto
// every candidate that already exists in userID's library, so the Add Game UI
// can surface "already in library"/"already in wishlist" and link to the detail
// page instead of re-adding (#856). Candidates not in the library are left with
// nil fields. An empty candidate slice is a no-op.
func (h *GamesHandler) annotateLibraryMembership(ctx context.Context, userID string, candidates []IGDBGameCandidate) error {
	if len(candidates) == 0 {
		return nil
	}

	igdbIDs := make([]int, len(candidates))
	for i, c := range candidates {
		igdbIDs[i] = c.IgdbID
	}

	var rows []struct {
		ID           string `bun:"id"`
		GameID       int32  `bun:"game_id"`
		IsWishlisted bool   `bun:"is_wishlisted"`
	}
	if err := h.db.NewSelect().
		Table("user_games").
		Column("id", "game_id", "is_wishlisted").
		Where("user_id = ?", userID).
		Where("game_id IN (?)", bun.List(igdbIDs)).
		Scan(ctx, &rows); err != nil {
		return err
	}

	type ownedEntry struct {
		id           string
		isWishlisted bool
	}
	owned := make(map[int32]ownedEntry, len(rows))
	for _, r := range rows {
		owned[r.GameID] = ownedEntry{id: r.ID, isWishlisted: r.IsWishlisted}
	}
	for i := range candidates {
		if entry, ok := owned[int32(candidates[i].IgdbID)]; ok { //nolint:gosec // IGDB game IDs are positive and fit within int32 (games.id is int32)
			ugID := entry.id
			candidates[i].UserGameID = &ugID
			wishlisted := entry.isWishlisted
			candidates[i].UserGameIsWishlisted = &wishlisted
		}
	}
	return nil
}

func metadataToCandidate(md igdb.GameMetadata) IGDBGameCandidate {
	platforms := md.PlatformNames
	if platforms == nil {
		platforms = []string{}
	}
	platformIDs := md.PlatformIDs
	if platformIDs == nil {
		platformIDs = []int{}
	}
	return IGDBGameCandidate{
		IgdbID:                     md.IgdbID,
		IgdbSlug:                   md.IgdbSlug,
		Title:                      md.Title,
		ReleaseDate:                md.ReleaseDate,
		CoverArtUrl:                md.CoverArtURL,
		Description:                md.Description,
		Platforms:                  platforms,
		PlatformIDs:                platformIDs,
		HowlongtobeatMain:          md.HowlongtobeatMain,
		HowlongtobeatExtra:         md.HowlongtobeatExtra,
		HowlongtobeatCompletionist: md.HowlongtobeatCompletionist,
	}
}

// userGameDLCResponse is a game's DLC and parent, and whether IGDB is
// configured, which with Related.HasDLC decides whether the SPA offers Add DLC.
type userGameDLCResponse struct {
	gamedlc.Related
	IGDBConfigured bool `json:"igdb_configured"`
}

// HandleGetUserGameDLC handles GET /api/user-games/:id/dlc: the DLC of the
// user game's game that the user has added and, for a DLC, its parent game
// (internal/gamedlc). It reads only the database; Configured checks the
// credentials, not IGDB.
func (h *GamesHandler) HandleGetUserGameDLC(c *echo.Context) error {
	ctx := c.Request().Context()
	related, err := gamedlc.ForUserGame(ctx, h.db, auth.UserIDFromContext(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apierror.New(apierror.UserGameNotFound)
		}
		return dbError(ctx, "get user game DLC", err)
	}
	return c.JSON(http.StatusOK, userGameDLCResponse{Related: related, IGDBConfigured: h.igdb.Configured()})
}
