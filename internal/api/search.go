package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/filter"
)

// searchGamesLimit is the most games the Command menu's search returns.
const searchGamesLimit = 20

// SearchHandler handles GET /api/search, the Command menu's search.
type SearchHandler struct {
	db *bun.DB
}

// NewSearchHandler creates a SearchHandler.
func NewSearchHandler(db *bun.DB) *SearchHandler {
	return &SearchHandler{db: db}
}

// searchResponse is the response for GET /api/search. MoreGames says that more
// games match than the ones listed.
type searchResponse struct {
	Games     []searchGame `json:"games"`
	MoreGames bool         `json:"more_games"`
	Pools     []searchPool `json:"pools"`
}

// searchGame is a found game: what the Command menu shows of it.
type searchGame struct {
	ID           string             `json:"id" bun:"id"`
	Title        string             `json:"title" bun:"title"`
	ReleaseDate  *time.Time         `json:"release_date" bun:"release_date"`
	CoverArtURL  *string            `json:"cover_art_url" bun:"cover_art_url"`
	CoverSource  customcover.Source `json:"cover_source" bun:"cover_source"`
	IgdbGameType *int16             `json:"igdb_game_type" bun:"igdb_game_type"`
	PlayStatus   *enum.PlayStatus   `json:"play_status" bun:"play_status"`
	IsWishlisted bool               `json:"is_wishlisted" bun:"is_wishlisted"`
	Platforms    []platformResponse `json:"platforms" bun:"-"`
}

type searchPool struct {
	ID    string  `json:"id" bun:"id"`
	Name  string  `json:"name" bun:"name"`
	Color *string `json:"color" bun:"color"`
}

// HandleSearch handles GET /api/search?q=: the games of the user's Collection
// (Library and Wishlist, DLC and every version included) by title, and the
// user's pools by name. Notes are not searched. Names that start with the
// query come first.
func (h *SearchHandler) HandleSearch(c *echo.Context) error {
	ctx := c.Request().Context()
	userID := auth.UserIDFromContext(c)
	query := c.QueryParam("q")

	resp := searchResponse{Games: []searchGame{}, Pools: []searchPool{}}
	if strings.TrimSpace(query) == "" {
		return c.JSON(http.StatusOK, resp)
	}

	// One more than the limit, to know whether there are more.
	match, args := filter.TitleMatches("g.title", query)
	games := h.db.NewSelect().
		TableExpr("user_games AS ug").
		Join("JOIN games AS g ON g.id = ug.game_id").
		ColumnExpr("ug.id, g.title, g.release_date, "+customcover.Columns+", g.igdb_game_type, ug.play_status, ug.is_wishlisted").
		Where("ug.user_id = ?", userID).
		Where(match, args...)
	if err := filter.OrderTitleMatches(games, "g.title", query).
		OrderExpr("g.title, g.release_date, ug.id").
		Limit(searchGamesLimit+1).
		Scan(ctx, &resp.Games); err != nil {
		return dbError(ctx, "search: query games", err)
	}
	if len(resp.Games) > searchGamesLimit {
		resp.Games, resp.MoreGames = resp.Games[:searchGamesLimit], true
	}

	match, args = filter.TitleMatches("p.name", query)
	pools := h.db.NewSelect().
		TableExpr("pools AS p").
		ColumnExpr("p.id, p.name, p.color").
		Where("p.user_id = ?", userID).
		Where(match, args...)
	if err := filter.OrderTitleMatches(pools, "p.name", query).
		OrderExpr("p.position, p.name, p.id").
		Scan(ctx, &resp.Pools); err != nil {
		return dbError(ctx, "search: query pools", err)
	}

	if err := h.attachPlatforms(c, resp.Games); err != nil {
		return dbError(ctx, "search: query platforms", err)
	}
	return c.JSON(http.StatusOK, resp)
}

// attachPlatforms sets each game's Platforms: those of its Copies, each once.
func (h *SearchHandler) attachPlatforms(c *echo.Context, games []searchGame) error {
	if len(games) == 0 {
		return nil
	}
	index := make(map[string]int, len(games))
	ids := make([]string, len(games))
	for i := range games {
		games[i].Platforms = []platformResponse{}
		ids[i], index[games[i].ID] = games[i].ID, i
	}
	var rows []struct {
		UserGameID string `bun:"user_game_id"`
		models.Platform
	}
	if err := h.db.NewSelect().
		TableExpr("user_game_platforms AS ugp").
		Join("JOIN platforms AS p ON p.name = ugp.platform").
		ColumnExpr("DISTINCT ugp.user_game_id, p.*").
		Where("ugp.user_game_id IN (?)", bun.List(ids)).
		OrderExpr("p.display_name").
		Scan(c.Request().Context(), &rows); err != nil {
		return err
	}
	for _, r := range rows {
		g := &games[index[r.UserGameID]]
		g.Platforms = append(g.Platforms, toPlatformResponse(r.Platform))
	}
	return nil
}
