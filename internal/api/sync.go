package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/decision"
	"github.com/drzero42/nexorious/internal/dlcimport"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/usergame"
)

type syncConfigItem struct {
	ID           string             `json:"id"`
	Storefront   string             `json:"storefront"`
	Frequency    enum.SyncFrequency `json:"frequency"`
	LastSyncedAt *time.Time         `json:"last_synced_at"`
	// Connected: a sign-in is stored, also when the storefront is disabled.
	Connected bool `json:"connected"`
	// CredentialsError: a sync flagged the stored sign-in, or it does not
	// decrypt (storefront.Connections.CredentialsFlagged).
	CredentialsError bool `json:"credentials_error"`
	// Disabled: this server cannot sign in to or sync the storefront.
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// syncConfigResponse is a config as the single-config routes return it: the
// list's item plus the owner.
type syncConfigResponse struct {
	syncConfigItem
	UserID string `json:"user_id"`
}

type manualSyncTriggerResponse struct {
	Message    string `json:"message"`
	JobID      string `json:"job_id"`
	Storefront string `json:"storefront"`
	Status     string `json:"status"`
}

type syncStatusResponse struct {
	Storefront        string     `json:"storefront"`
	IsSyncing         bool       `json:"is_syncing"`
	LastSyncedAt      *time.Time `json:"last_synced_at"`
	ActiveJobID       *string    `json:"active_job_id"`
	ExternalGameCount int        `json:"external_game_count"`
}

type externalGameResponse struct {
	ID                         string   `bun:"id"                             json:"id"`
	Storefront                 string   `bun:"storefront"                     json:"storefront"`
	ExternalID                 string   `bun:"external_id"                    json:"external_id"`
	Title                      string   `bun:"title"                          json:"title"`
	ResolvedIGDBID             *int32   `bun:"resolved_igdb_id"               json:"resolved_igdb_id"`
	IsSkipped                  bool     `bun:"is_skipped"                     json:"is_skipped"`
	IsAvailable                bool     `bun:"is_available"                   json:"is_available"`
	IsSubscription             bool     `bun:"is_subscription"                json:"is_subscription"`
	HasUserGame                bool     `bun:"has_user_game"                  json:"has_user_game"`
	UserGameID                 *string  `bun:"user_game_id"                   json:"user_game_id"`
	IGDBTitle                  *string  `bun:"igdb_title"                     json:"igdb_title"`
	UserGameOtherPlatformCount int      `bun:"user_game_other_platform_count" json:"user_game_other_platform_count"`
	SyncStatus                 string   `bun:"sync_status"                    json:"sync_status"`
	FailedJobItemID            *string  `bun:"failed_job_item_id"             json:"failed_job_item_id"`
	PlatformsCSV               string   `bun:"platforms_csv"                  json:"-"`
	Platforms                  []string `bun:"-"                              json:"platforms"`
	StoreLink                  *string  `bun:"store_link"                     json:"-"`
	StoreURL                   *string  `bun:"-"                              json:"store_url"`
	// StoreSearchURL is the Store search link, only when StoreURL is absent
	// (#2009). Editions never get one: they share the title.
	StoreSearchURL *string `bun:"-" json:"store_search_url,omitempty"`
	// EditionsJSON is the entry's editions as the list query aggregates them;
	// Editions is what the client gets, with store_url built (#1452).
	EditionsJSON []byte                      `bun:"editions_json" json:"-"`
	Editions     []externalGameEditionResult `bun:"-"             json:"editions"`
}

// externalGameEditionResult is one edition of a storefront list entry, so a
// client can name it for a decision on that edition alone (#1452).
type externalGameEditionResult struct {
	ID          string   `json:"id"`
	ExternalID  string   `json:"external_id"`
	Platforms   []string `json:"platforms"`
	StoreLink   *string  `json:"store_link,omitempty"`
	StoreURL    *string  `json:"store_url"`
	IsAvailable bool     `json:"is_available"`
}

// connectionResponse is a storefront Connection as GET
// /sync/<sf>/connection, and a successful PUT, answer it for every
// storefront.
type connectionResponse struct {
	// Connected: a sign-in is stored, also when the storefront is disabled.
	Connected bool `json:"connected"`
	// CredentialsError: the stored sign-in does not decrypt, or a sync
	// flagged it; false when disabled.
	CredentialsError bool `json:"credentials_error"`
	// Account is the account's display name; empty where the storefront
	// stores none (Humble Bundle), and when disabled.
	Account string `json:"account"`
	// Disabled: this server cannot sign in to or sync the storefront.
	Disabled bool `json:"disabled"`
	// StoreSignIn is Steam's optional store sign-in: "stored", or "refused"
	// when CredentialsError is about it and not the Web API key. Absent when
	// none is stored, and for every other storefront.
	StoreSignIn storefront.StoreSignIn `json:"store_sign_in,omitempty"`
}

// connectedResponse is the answer to a successful connect.
func connectedResponse(account string) connectionResponse {
	return connectionResponse{Connected: true, Account: account}
}

// SyncHandler handles sync configuration, trigger, and status endpoints.
type SyncHandler struct {
	db          *bun.DB
	lc          *joblifecycle.Module
	decisions   *decision.Module
	connections *storefront.Connections
	igdbClient  *igdb.Client
}

// SyncDeps holds the dependencies of a SyncHandler.
type SyncDeps struct {
	DB *bun.DB
	// River inserts the immediate metadata fetch after a Match or an
	// Unskip, which is not Job work.
	River *river.Client[pgx.Tx]
	// Lifecycle owns the sync Jobs.
	Lifecycle *joblifecycle.Module
	// Connections owns the storefront Connections, and reaches the
	// storefronts through the clients it was built with. A client may be
	// left nil as long as no route that reaches that storefront is called.
	Connections *storefront.Connections
	// IGDB, nil or unconfigured: a Match stubs with the storefront title.
	IGDB *igdb.Client
}

// NewSyncHandler constructs a SyncHandler.
func NewSyncHandler(d SyncDeps) *SyncHandler {
	return &SyncHandler{
		db:          d.DB,
		lc:          d.Lifecycle,
		decisions:   decision.New(d.DB, d.Lifecycle, d.River),
		connections: d.Connections,
		igdbClient:  d.IGDB,
	}
}

// RegisterRoutes registers all sync routes on the given group.
func (h *SyncHandler) RegisterRoutes(g *echo.Group) {
	g.PUT("/steam/connection", h.HandleSteamConnect)
	g.GET("/steam/connection", h.getConnection("steam"))
	g.DELETE("/steam/connection", h.disconnect("steam"))
	g.PUT("/steam/connection/store-sign-in", h.HandleSteamStoreSignInAdd)
	g.DELETE("/steam/connection/store-sign-in", h.HandleSteamStoreSignInRemove)
	g.PUT("/playstation-store/connection", h.HandlePlaystationStoreConnect)
	g.GET("/playstation-store/connection", h.getConnection("playstation-store"))
	g.DELETE("/playstation-store/connection", h.disconnect("playstation-store"))
	g.PUT("/epic-games-store/connection", h.HandleEpicGamesStoreConnect)
	g.DELETE("/epic-games-store/connection", h.HandleEpicGamesStoreDisconnect)
	g.GET("/epic-games-store/connection", h.getConnection("epic-games-store"))
	g.PUT("/gog/connection", h.HandleGOGConnect)
	g.GET("/gog/connection", h.getConnection("gog"))
	g.DELETE("/gog/connection", h.disconnect("gog"))
	g.PUT("/humble-bundle/connection", h.HandleHumbleConnect)
	g.GET("/humble-bundle/connection", h.getConnection("humble-bundle"))
	g.DELETE("/humble-bundle/connection", h.disconnect("humble-bundle"))
	g.POST("/amazon-games/connection/login", h.HandleAmazonGamesLoginStart)
	g.PUT("/amazon-games/connection", h.HandleAmazonGamesConnect)
	g.GET("/amazon-games/connection", h.getConnection("amazon-games"))
	g.DELETE("/amazon-games/connection", h.HandleAmazonGamesDisconnect)
	g.POST("/itch-io/connection/login", h.HandleItchIOLoginStart)
	g.PUT("/itch-io/connection", h.HandleItchIOConnect)
	g.GET("/itch-io/connection", h.getConnection("itch-io"))
	g.DELETE("/itch-io/connection", h.disconnect("itch-io"))
	g.POST("/microsoft-store/connection/login", h.HandleMicrosoftStoreLoginStart)
	g.PUT("/microsoft-store/connection", h.HandleMicrosoftStoreConnect)
	g.GET("/microsoft-store/connection", h.getConnection("microsoft-store"))
	g.DELETE("/microsoft-store/connection", h.disconnect("microsoft-store"))
	g.POST("/nintendo-eshop/connection/login", h.HandleNintendoEShopLoginStart)
	g.PUT("/nintendo-eshop/connection", h.HandleNintendoEShopConnect)
	g.GET("/nintendo-eshop/connection", h.getConnection("nintendo-eshop"))
	g.DELETE("/nintendo-eshop/connection", h.disconnect("nintendo-eshop"))
	g.GET("/ignored", h.HandleListIgnored)
	g.POST("/ignored", h.HandleSkipGames)
	g.DELETE("/ignored", h.HandleUnskipGames)
	g.POST("/ignored/:id", h.HandleSkipGame)
	g.DELETE("/ignored/:id", h.HandleUnskipGame)
	g.POST("/external-games/:id/match", h.HandleMatchExternalGame)
	g.POST("/:storefront/external-games/retry-failed", h.HandleRetryFailedExternalGames)
	g.GET("/config", h.HandleListConfig)
	g.GET("/config/:storefront", h.HandleGetConfig)
	g.PUT("/config/:storefront", h.HandleUpdateConfig)
	// Echo prefers a static segment over a parameter whatever the order, so
	// DELETE /ignored/data reaches HandleUnskipGame, never this route.
	g.DELETE("/:storefront/data", h.HandleResetSyncData)
	g.POST("/:storefront", h.HandleTriggerSync)
	g.GET("/:storefront/status", h.HandleGetSyncStatus)
	g.GET("/:storefront/external-games", h.HandleListExternalGames)
}

// disconnect is DELETE /sync/<sf>/connection for a storefront whose
// disconnect only forgets the stored sign-in, and answers 204. Storefronts
// that need extra teardown (Epic's legendary cleanup, Amazon's device
// sign-out) have their own disconnect instead.
func (h *SyncHandler) disconnect(sf string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := auth.UserIDFromContext(c)
		if err := h.connections.Disconnect(context.WithoutCancel(c.Request().Context()), userID, sf); err != nil {
			slog.ErrorContext(c.Request().Context(), "sync: disconnect failed", logging.KeyErr, err, logging.KeySource, sf, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to disconnect "+sf)
		}
		return c.NoContent(http.StatusNoContent)
	}
}

// storefrontParam is the :storefront path parameter, or a 400 when it names
// no storefront.
func storefrontParam(c *echo.Context) (string, error) {
	sf := c.Param("storefront")
	if !storefront.Known(sf) {
		return "", echo.NewHTTPError(http.StatusBadRequest, "invalid storefront")
	}
	return sf, nil
}

// getConnection is GET /sync/<sf>/connection, the same for every
// storefront. A stored sign-in that decrypts but does not decode answers 500;
// a disabled storefront answers without decoding it.
func (h *SyncHandler) getConnection(sf string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		userID := auth.UserIDFromContext(c)

		st, err := h.connections.Status(c.Request().Context(), userID, sf)
		if errors.Is(err, storefront.ErrUndecodable) {
			slog.ErrorContext(c.Request().Context(), "sync: stored credentials are corrupted", logging.KeyErr, err, logging.KeySource, sf, logging.Cat(logging.CategoryValidation))
			return echo.NewHTTPError(http.StatusInternalServerError, "stored credentials are corrupted")
		}
		if err != nil {
			logDBError(c.Request().Context(), "sync: load connection status failed", err, logging.KeySource, sf)
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get "+sf+" config")
		}
		return c.JSON(http.StatusOK, connectionResponse{
			Connected:        st.Connected,
			CredentialsError: st.CredentialsError,
			Account:          st.Account,
			Disabled:         st.Disabled,
			StoreSignIn:      st.StoreSignIn,
		})
	}
}

func (h *SyncHandler) HandleListConfig(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	ctx := c.Request().Context()

	var rows []models.UserSyncConfig
	if err := h.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Scan(ctx); err != nil {
		return dbError(ctx, "sync: list configs", err)
	}
	byStorefront := make(map[string]*models.UserSyncConfig, len(rows))
	for i := range rows {
		byStorefront[rows[i].Storefront] = &rows[i]
	}

	now := time.Now().UTC()
	configs := make([]syncConfigItem, 0, len(storefront.Slugs()))
	for _, sf := range storefront.Slugs() {
		row, ok := byStorefront[sf]
		if !ok {
			row = defaultSyncConfig(userID, sf, now)
		}
		configs = append(configs, h.syncConfigItem(*row))
	}
	return c.JSON(http.StatusOK, map[string]any{"configs": configs, "total": len(configs)})
}

func (h *SyncHandler) HandleGetConfig(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()

	var row models.UserSyncConfig
	err = h.db.NewSelect().Model(&row).Where("user_id = ? AND storefront = ?", userID, sf).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return c.JSON(http.StatusOK, h.syncConfigResponse(*defaultSyncConfig(userID, sf, time.Now().UTC())))
	}
	if err != nil {
		return dbError(ctx, "sync: get config", err)
	}
	return c.JSON(http.StatusOK, h.syncConfigResponse(row))
}

func (h *SyncHandler) HandleUpdateConfig(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}

	var body struct {
		Frequency *enum.SyncFrequency `json:"frequency"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.InvalidBody)
	}
	if body.Frequency != nil && !body.Frequency.Valid() {
		return apierror.New(apierror.InvalidSyncFrequency)
	}

	ctx := c.Request().Context()
	now := time.Now().UTC()

	var row models.UserSyncConfig
	err = h.db.NewSelect().Model(&row).Where("user_id = ? AND storefront = ?", userID, sf).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		row = *defaultSyncConfig(userID, sf, now)
	} else if err != nil {
		return dbError(ctx, "sync: update config: load", err)
	}

	if body.Frequency != nil {
		row.Frequency = *body.Frequency
	}
	row.UpdatedAt = now

	// The upsert names only the columns it writes: the row holds the stored
	// sign-in, which must not travel back to the database (an old Epic one
	// was tens of megabytes, #1722).
	_, err = h.db.NewInsert().Model(&row).
		Column("id", "user_id", "storefront", "frequency", "created_at", "updated_at").
		On("CONFLICT (user_id, storefront) DO UPDATE SET frequency = EXCLUDED.frequency, updated_at = EXCLUDED.updated_at").
		Exec(context.WithoutCancel(ctx))
	if err != nil {
		return dbWriteError(c.Request().Context(), "failed to save config", "sync: save config failed", err)
	}

	return c.JSON(http.StatusOK, h.syncConfigResponse(row))
}

// defaultSyncConfig is the config a storefront has before the user saves one:
// manual, not connected, under a fresh id.
func defaultSyncConfig(userID, sf string, now time.Time) *models.UserSyncConfig {
	return &models.UserSyncConfig{
		ID: uuid.NewString(), UserID: userID, Storefront: sf,
		Frequency: enum.SyncManual, CreatedAt: now, UpdatedAt: now,
	}
}

func (h *SyncHandler) syncConfigItem(row models.UserSyncConfig) syncConfigItem {
	return syncConfigItem{
		ID:               row.ID,
		Storefront:       row.Storefront,
		Frequency:        row.Frequency,
		LastSyncedAt:     row.LastSyncedAt,
		Connected:        row.StorefrontCredentials != nil,
		CredentialsError: h.connections.CredentialsFlagged(row),
		Disabled:         h.connections.Disabled(row.Storefront),
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,
	}
}

func (h *SyncHandler) syncConfigResponse(row models.UserSyncConfig) syncConfigResponse {
	return syncConfigResponse{syncConfigItem: h.syncConfigItem(row), UserID: row.UserID}
}

func (h *SyncHandler) HandleTriggerSync(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	// A disconnect between this check and the Job fails the sync as a
	// credentials failure, as before the check.
	switch err := h.connections.CanSync(c.Request().Context(), userID, sf); {
	case errors.Is(err, storefront.ErrEpicGamesStoreNotConfigured):
		return apierror.New(apierror.EpicNotConfigured)
	case errors.Is(err, storefront.ErrAmazonGamesNotInstalled):
		return apierror.New(apierror.AmazonNotInstalled)
	case errors.Is(err, storefront.ErrNotConnected):
		return apierror.New(apierror.StorefrontNotConnected)
	case err != nil:
		logDBError(c.Request().Context(), "sync: check connection failed", err, logging.KeySource, sf)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create job")
	}
	// The module's duplicate check runs under the (sync, storefront, user)
	// lock the scheduled sync shares, so two triggers never both create one.
	created, err := h.lc.CreateWithDispatch(context.WithoutCancel(c.Request().Context()), joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeSync, Source: sf, Priority: models.JobPriorityHigh,
	})
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "sync: create job", logging.KeyErr, err, logging.KeySource, sf, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create job")
	}
	if !created.Created {
		return apierror.New(apierror.SyncInProgress)
	}
	jobID := created.JobID

	return c.JSON(http.StatusOK, manualSyncTriggerResponse{
		Message:    "Sync job created for " + sf,
		JobID:      jobID,
		Storefront: sf,
		Status:     "queued",
	})
}

func (h *SyncHandler) HandleGetSyncStatus(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()

	// A failed read answers 500, never an idle store: the store page treats a
	// cleared active job as an ended sync.
	statusReadFailed := func(what string, err error) error {
		logDBError(ctx, "sync: status read failed", err, "what", what, logging.KeySource, sf)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to read sync status")
	}

	var activeJobID *string
	var jobID string
	err = h.db.NewRaw(
		`SELECT id FROM jobs WHERE user_id = ? AND job_type = ? AND source = ? AND status IN (?) LIMIT 1`,
		userID, models.JobTypeSync, sf, bun.List(models.ActiveJobStatuses()),
	).Scan(ctx, &jobID)
	switch {
	case err == nil:
		activeJobID = &jobID
	case !errors.Is(err, sql.ErrNoRows):
		return statusReadFailed("active job", err)
	}

	// Only last_synced_at: the stored sign-in stays in the database (#1723).
	var lastSyncedAt *time.Time
	err = h.db.NewSelect().Model((*models.UserSyncConfig)(nil)).Column("last_synced_at").
		Where("user_id = ? AND storefront = ?", userID, sf).Scan(ctx, &lastSyncedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return statusReadFailed("sync config", err)
	}

	// One per set of editions with an available edition (ADR 0007, #1438), so
	// "N games" counts games, as the storefront list shows them.
	var externalGameCount int
	if err := h.db.NewRaw(
		`SELECT COUNT(*) FROM (
			SELECT 1 FROM external_games eg
			WHERE eg.user_id = ? AND eg.storefront = ? AND eg.is_available
			GROUP BY `+externalgame.EditionKey("eg")+`
		) sets`,
		userID, sf,
	).Scan(ctx, &externalGameCount); err != nil {
		return statusReadFailed("external game count", err)
	}

	return c.JSON(http.StatusOK, syncStatusResponse{
		Storefront:        sf,
		IsSyncing:         activeJobID != nil,
		LastSyncedAt:      lastSyncedAt,
		ActiveJobID:       activeJobID,
		ExternalGameCount: externalGameCount,
	})
}

// HandleSteamConnect is PUT /sync/steam/connection.
func (h *SyncHandler) HandleSteamConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var req struct {
		SteamID   string `json:"steam_id"`
		WebAPIKey string `json:"web_api_key"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidBody)
	}

	name, err := h.connections.ConnectSteam(c.Request().Context(), userID, req.SteamID, req.WebAPIKey)
	switch {
	case errors.Is(err, storefront.ErrInvalidSteamID):
		return apierror.New(apierror.InvalidSteamID)
	case errors.Is(err, storefront.ErrInvalidSteamAPIKey):
		return apierror.New(apierror.InvalidSteamAPIKey)
	case errors.Is(err, storefront.ErrSteamPrivateProfile):
		return apierror.New(apierror.SteamPrivateProfile)
	case errors.Is(err, storefront.ErrSteamRateLimited):
		return apierror.New(apierror.SteamRateLimited)
	case errors.Is(err, storefront.ErrSteamUnavailable):
		slog.WarnContext(c.Request().Context(), "steam: verify failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.SteamUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "sync: persist steam credentials failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Steam connection")
	}
	return c.JSON(http.StatusOK, connectedResponse(name))
}

// HandleSteamStoreSignInAdd is PUT /sync/steam/connection/store-sign-in: it
// verifies the store sign-in with Steam and adds it to the connected Steam,
// replacing the one stored, and answers 204.
func (h *SyncHandler) HandleSteamStoreSignInAdd(c *echo.Context) error {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidBody)
	}
	ctx := c.Request().Context()
	err := h.connections.AddSteamStoreSignIn(ctx, auth.UserIDFromContext(c), req.RefreshToken)
	switch {
	case errors.Is(err, storefront.ErrNotConnected):
		return apierror.New(apierror.StorefrontNotConnected)
	case errors.Is(err, storefront.ErrInvalidSteamStoreSignIn):
		return apierror.New(apierror.InvalidSteamStoreSignIn)
	case errors.Is(err, storefront.ErrSteamStoreSignInOtherAccount):
		return apierror.New(apierror.SteamStoreSignInOtherAccount)
	case errors.Is(err, storefront.ErrSteamRateLimited):
		return apierror.New(apierror.SteamRateLimited)
	case errors.Is(err, storefront.ErrSteamUnavailable):
		slog.WarnContext(ctx, "steam: verify store sign-in failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.SteamUnreachable)
	case err != nil:
		slog.ErrorContext(ctx, "sync: persist steam store sign-in failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist the Steam store sign-in")
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleSteamStoreSignInRemove is DELETE /sync/steam/connection/store-sign-in:
// it forgets the store sign-in, keeps the rest of the Connection, and answers
// 204, also when there was none.
func (h *SyncHandler) HandleSteamStoreSignInRemove(c *echo.Context) error {
	ctx := c.Request().Context()
	if err := h.connections.RemoveSteamStoreSignIn(context.WithoutCancel(ctx), auth.UserIDFromContext(c)); err != nil {
		slog.ErrorContext(ctx, "sync: remove steam store sign-in failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove the Steam store sign-in")
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *SyncHandler) HandlePlaystationStoreConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var req struct {
		NpssoToken string `json:"npsso_token"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidBody)
	}

	onlineID, err := h.connections.ConnectPlayStationStore(c.Request().Context(), userID, req.NpssoToken)
	switch {
	case errors.Is(err, storefront.ErrNPSSOTokenLength):
		return apierror.New(apierror.NPSSOTokenLength, apierror.P("length", storefront.NPSSOTokenLen))
	case errors.Is(err, storefront.ErrInvalidNPSSOToken):
		return apierror.New(apierror.InvalidNPSSOToken)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "psn: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "playstation-store", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist PSN connection")
	}

	return c.JSON(http.StatusOK, connectedResponse(onlineID))
}

// HandleHumbleConnect is PUT /sync/humble-bundle/connection: it verifies the
// pasted ory_session_… cookie against Humble's login service and, on success,
// stores it (create-or-replace). A malformed or rejected cookie returns 400
// before anything is stored.
func (h *SyncHandler) HandleHumbleConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	var req struct {
		SessionCookie string `json:"session_cookie"`
	}
	if err := c.Bind(&req); err != nil {
		return apierror.New(apierror.InvalidBody)
	}

	err := h.connections.ConnectHumbleBundle(c.Request().Context(), userID, req.SessionCookie)
	switch {
	case errors.Is(err, storefront.ErrHumbleBundleCookieMissing):
		return apierror.New(apierror.SessionCookieRequired)
	case errors.Is(err, storefront.ErrHumbleBundleCookieFormat):
		return apierror.New(apierror.SessionCookieFormat)
	case errors.Is(err, storefront.ErrInvalidHumbleBundleCookie):
		return apierror.New(apierror.InvalidSessionCookie)
	case errors.Is(err, storefront.ErrHumbleBundleUnavailable):
		slog.WarnContext(c.Request().Context(), "humble: verify failed", logging.KeyErr, err, logging.KeySource, "humble-bundle", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.HumbleUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "humble: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "humble-bundle", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Humble Bundle connection")
	}

	return c.JSON(http.StatusOK, connectedResponse(""))
}

// HandleEpicGamesStoreConnect exchanges an Epic auth code via legendary and stores the
// resulting legendary sign-in in the DB.
func (h *SyncHandler) HandleEpicGamesStoreConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	// Checked before the body, so an unconfigured server answers 503 to any
	// request.
	if !h.connections.EpicGamesStoreConfigured() {
		return apierror.New(apierror.EpicNotConfigured)
	}

	var body struct {
		AuthCode string `json:"auth_code"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.AuthCodeRequired)
	}

	displayName, err := h.connections.ConnectEpicGamesStore(c.Request().Context(), userID, body.AuthCode)
	switch {
	case errors.Is(err, storefront.ErrEpicGamesStoreNotConfigured):
		return apierror.New(apierror.EpicNotConfigured)
	case errors.Is(err, storefront.ErrEpicGamesStoreAuthCodeMissing):
		return apierror.New(apierror.AuthCodeRequired)
	case errors.Is(err, storefront.ErrEpicGamesStoreSignInFailed):
		// legendary's reason is logged, not echoed (#1528).
		slog.WarnContext(c.Request().Context(), "epic: sign-in failed", logging.KeyErr, err, logging.KeySource, "epic-games-store", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.EpicSignInFailed)
	case errors.Is(err, storefront.ErrEpicGamesStoreSignInBroken) && c.Request().Context().Err() != nil:
		// The client went away mid-sign-in and legendary was stopped with it;
		// nobody reads the answer, which is a 4xx so it never counts as a fault.
		slog.InfoContext(c.Request().Context(), "epic: sign-in abandoned", logging.KeyErr, err, logging.KeySource, "epic-games-store")
		return echo.NewHTTPError(http.StatusRequestTimeout, "Epic sign-in was cancelled")
	case errors.Is(err, storefront.ErrEpicGamesStoreSignInBroken):
		slog.ErrorContext(c.Request().Context(), "epic: sign-in broken on the server", logging.KeyErr, err, logging.KeySource, "epic-games-store", logging.Cat(logging.CategoryConfig))
		return apierror.New(apierror.EpicSignInBroken)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "epic: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "epic-games-store", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Epic connection")
	}

	return c.JSON(http.StatusOK, connectedResponse(displayName))
}

// HandleEpicGamesStoreDisconnect clears the user's Epic credentials and metadata cache, and
// removes any legendary files older versions left on disk. A failure to remove
// those is logged but still answers 204.
func (h *SyncHandler) HandleEpicGamesStoreDisconnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if err := h.connections.DisconnectEpicGamesStore(c.Request().Context(), userID); err != nil {
		slog.ErrorContext(c.Request().Context(), "sync: epic disconnect failed", logging.KeyErr, err, logging.KeySource, "epic-games-store", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to disconnect Epic")
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleAmazonGamesLoginStart is POST /sync/amazon-games/connection/login: it
// starts an Amazon sign-in and returns the URL to open and the attempt id to
// finish it with.
func (h *SyncHandler) HandleAmazonGamesLoginStart(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	signIn, err := h.connections.StartAmazonGamesSignIn(c.Request().Context(), userID)
	switch {
	case errors.Is(err, storefront.ErrAmazonGamesNotInstalled):
		return apierror.New(apierror.AmazonNotInstalled)
	case errors.Is(err, storefront.ErrAmazonGamesStartFailed):
		slog.ErrorContext(c.Request().Context(), "amazon: start sign-in failed", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.AmazonStartFailed)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "amazon: seal sign-in attempt failed", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryAuth))
		return apierror.New(apierror.AmazonStartBroken)
	}
	return c.JSON(http.StatusOK, map[string]string{
		"attempt_id": signIn.AttemptID,
		"login_url":  signIn.LoginURL,
	})
}

// HandleAmazonGamesConnect is PUT /sync/amazon-games/connection: it finishes
// the sign-in with the landing address (or bare code), registers the device
// through nile, and stores nile's user data encrypted.
func (h *SyncHandler) HandleAmazonGamesConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	// Checked before the body, so a server without nile answers 503 to any
	// request.
	if !h.connections.AmazonGamesConfigured() {
		return apierror.New(apierror.AmazonNotInstalled)
	}
	var body struct {
		AttemptID   string `json:"attempt_id"`
		RedirectURL string `json:"redirect_url"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	}
	username, err := h.connections.ConnectAmazonGames(c.Request().Context(), userID, body.AttemptID, body.RedirectURL)
	switch {
	case errors.Is(err, storefront.ErrAmazonGamesNotInstalled):
		return apierror.New(apierror.AmazonNotInstalled)
	case errors.Is(err, storefront.ErrAmazonGamesAttemptIDMissing):
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	case errors.Is(err, storefront.ErrInvalidAmazonGamesRedirect):
		return codedOrBadRequest(err)
	case errors.Is(err, storefront.ErrAmazonGamesAttemptUnusable):
		return apierror.New(apierror.AmazonAttemptUnusable)
	case errors.Is(err, storefront.ErrAmazonGamesSignInRejected):
		slog.WarnContext(c.Request().Context(), "amazon: device registration failed", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.AmazonSignInRejected)
	case errors.Is(err, storefront.ErrAmazonGamesNoAccount):
		slog.ErrorContext(c.Request().Context(), "amazon: no account after registration", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryExternalAPI))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Amazon Games connection")
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "amazon: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Amazon Games connection")
	}
	return c.JSON(http.StatusOK, connectedResponse(username))
}

// HandleAmazonGamesDisconnect is DELETE /sync/amazon-games/connection. It
// removes the stored sign-in and answers as the other stores do; the module
// signs that device out of Amazon in the background.
func (h *SyncHandler) HandleAmazonGamesDisconnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	if err := h.connections.DisconnectAmazonGames(c.Request().Context(), userID); err != nil {
		slog.ErrorContext(c.Request().Context(), "sync: disconnect failed", logging.KeyErr, err, logging.KeySource, "amazon-games", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to disconnect amazon-games")
	}
	return c.NoContent(http.StatusNoContent)
}

// HandleItchIOLoginStart is POST /sync/itch-io/connection/login: it starts
// an itch.io sign-in and returns the itch.io page to open and the attempt id
// to finish it with. It calls nothing at itch.io.
func (h *SyncHandler) HandleItchIOLoginStart(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	signIn, err := h.connections.StartItchIOSignIn(userID)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "itch.io: start sign-in failed", logging.KeyErr, err, logging.KeySource, "itch-io", logging.Cat(logging.CategoryAuth))
		return apierror.New(apierror.ItchIOStartBroken)
	}
	return c.JSON(http.StatusOK, map[string]string{
		"attempt_id": signIn.AttemptID,
		"login_url":  signIn.LoginURL,
	})
}

// HandleItchIOConnect is PUT /sync/itch-io/connection: it finishes the
// sign-in with the code itch.io showed the user and stores the token.
func (h *SyncHandler) HandleItchIOConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	var body struct {
		AttemptID string `json:"attempt_id"`
		AuthCode  string `json:"auth_code"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.AuthCodeRequired)
	}
	username, err := h.connections.ConnectItchIO(c.Request().Context(), userID, body.AttemptID, body.AuthCode)
	switch {
	case errors.Is(err, storefront.ErrItchIOAttemptIDMissing):
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	case errors.Is(err, storefront.ErrItchIOCodeMissing):
		return apierror.New(apierror.AuthCodeRequired)
	case errors.Is(err, storefront.ErrItchIOAttemptUnusable):
		return apierror.New(apierror.ItchIOAttemptUnusable)
	case errors.Is(err, storefront.ErrItchIOCodeRejected):
		// itch.io's answer is logged, not echoed (#1528).
		slog.WarnContext(c.Request().Context(), "itch.io: code exchange refused", logging.KeyErr, err, logging.KeySource, "itch-io", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.ItchIOCodeRejected)
	case errors.Is(err, storefront.ErrItchIOSignInFailed):
		slog.WarnContext(c.Request().Context(), "itch.io: sign-in failed", logging.KeyErr, err, logging.KeySource, "itch-io", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.ItchIOUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "itch.io: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "itch-io", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist itch.io connection")
	}
	return c.JSON(http.StatusOK, connectedResponse(username))
}

// HandleMicrosoftStoreLoginStart is POST
// /sync/microsoft-store/connection/login: it asks Microsoft for a sign-in
// code and returns the code, the address to enter it at, the attempt id to
// finish with, and how often and for how long to ask.
func (h *SyncHandler) HandleMicrosoftStoreLoginStart(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	signIn, err := h.connections.StartMicrosoftStoreSignIn(c.Request().Context(), userID)
	switch {
	case errors.Is(err, storefront.ErrMicrosoftStoreSignInFailed):
		slog.WarnContext(c.Request().Context(), "microsoft store: start sign-in failed", logging.KeyErr, err, logging.KeySource, "microsoft-store", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.MicrosoftStoreUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "microsoft store: seal sign-in attempt failed", logging.KeyErr, err, logging.KeySource, "microsoft-store", logging.Cat(logging.CategoryAuth))
		return apierror.New(apierror.MicrosoftStoreStartBroken)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"attempt_id":       signIn.AttemptID,
		"user_code":        signIn.UserCode,
		"verification_uri": signIn.VerificationURI,
		"expires_in":       int(signIn.ExpiresIn.Seconds()),
		"interval":         int(signIn.Interval.Seconds()),
	})
}

// HandleMicrosoftStoreConnect is PUT /sync/microsoft-store/connection: it
// asks Microsoft whether the user has entered the code. It answers 202 while
// they have not, and stores the sign-in and answers 200 once they have.
func (h *SyncHandler) HandleMicrosoftStoreConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	var body struct {
		AttemptID string `json:"attempt_id"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	}
	gamertag, err := h.connections.ConnectMicrosoftStore(c.Request().Context(), userID, body.AttemptID)
	switch {
	case errors.Is(err, storefront.ErrMicrosoftStoreAttemptIDMissing):
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	case errors.Is(err, storefront.ErrMicrosoftStorePending):
		return c.JSON(http.StatusAccepted, map[string]bool{"pending": true})
	case errors.Is(err, storefront.ErrMicrosoftStoreAttemptUnusable):
		return apierror.New(apierror.MicrosoftStoreAttemptUnusable)
	case errors.Is(err, storefront.ErrMicrosoftStoreDeclined):
		return apierror.New(apierror.MicrosoftStoreDeclined)
	case errors.Is(err, storefront.ErrMicrosoftStoreNoXboxProfile):
		return apierror.New(apierror.MicrosoftStoreNoXboxProfile)
	case errors.Is(err, storefront.ErrMicrosoftStoreSignInFailed):
		slog.WarnContext(c.Request().Context(), "microsoft store: sign-in failed", logging.KeyErr, err, logging.KeySource, "microsoft-store", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.MicrosoftStoreUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "microsoft store: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "microsoft-store", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Microsoft Store connection")
	}
	return c.JSON(http.StatusOK, connectedResponse(gamertag))
}

// HandleNintendoEShopLoginStart is POST
// /sync/nintendo-eshop/connection/login: it starts a Nintendo sign-in and
// returns Nintendo's page to open and the attempt id to finish it with. It
// calls nothing at Nintendo.
func (h *SyncHandler) HandleNintendoEShopLoginStart(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	signIn, err := h.connections.StartNintendoEShopSignIn(userID)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "nintendo eshop: start sign-in failed", logging.KeyErr, err, logging.KeySource, "nintendo-eshop", logging.Cat(logging.CategoryAuth))
		return apierror.New(apierror.NintendoEShopStartBroken)
	}
	return c.JSON(http.StatusOK, map[string]string{
		"attempt_id": signIn.AttemptID,
		"login_url":  signIn.LoginURL,
	})
}

// HandleNintendoEShopConnect is PUT /sync/nintendo-eshop/connection: it
// finishes the sign-in with the link the user copied from Nintendo's "Select
// this person" button and stores the session token.
func (h *SyncHandler) HandleNintendoEShopConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	var body struct {
		AttemptID string `json:"attempt_id"`
		Link      string `json:"link"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.NintendoEShopLinkRequired)
	}
	err := h.connections.ConnectNintendoEShop(c.Request().Context(), userID, body.AttemptID, body.Link)
	switch {
	case errors.Is(err, storefront.ErrNintendoEShopAttemptIDMissing):
		return echo.NewHTTPError(http.StatusBadRequest, "attempt_id is required")
	case errors.Is(err, storefront.ErrNintendoEShopLinkMissing):
		return apierror.New(apierror.NintendoEShopLinkRequired)
	case errors.Is(err, storefront.ErrNintendoEShopNotASignInLink):
		return apierror.New(apierror.NintendoEShopNotASignInLink)
	case errors.Is(err, storefront.ErrNintendoEShopAttemptUnusable):
		return apierror.New(apierror.NintendoEShopAttemptUnusable)
	case errors.Is(err, storefront.ErrNintendoEShopCodeRejected):
		// Nintendo's answer is logged, not echoed (#1528).
		slog.WarnContext(c.Request().Context(), "nintendo eshop: code exchange refused", logging.KeyErr, err, logging.KeySource, "nintendo-eshop", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.NintendoEShopLinkRejected)
	case errors.Is(err, storefront.ErrNintendoEShopSignInFailed):
		slog.WarnContext(c.Request().Context(), "nintendo eshop: sign-in failed", logging.KeyErr, err, logging.KeySource, "nintendo-eshop", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.NintendoEShopUnreachable)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "nintendo eshop: persist storefront credentials failed", logging.KeyErr, err, logging.KeySource, "nintendo-eshop", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist Nintendo eShop connection")
	}
	return c.JSON(http.StatusOK, connectedResponse(""))
}

func (h *SyncHandler) HandleListIgnored(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	// One row per set of editions, its representative, as the storefront list
	// shows it (ADR 0007, #1438).
	key := externalgame.EditionKey("eg")
	var games []models.ExternalGame
	err := h.db.NewRaw(
		`SELECT DISTINCT ON (`+key+`) eg.*
		FROM external_games eg
		WHERE eg.user_id = ? AND eg.is_skipped
		ORDER BY `+key+`, `+syncRepresentativeOrder("eg"),
		userID,
	).Scan(c.Request().Context(), &games)
	if err != nil {
		slog.ErrorContext(c.Request().Context(), "sync: list ignored failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list ignored games")
	}
	if games == nil {
		games = []models.ExternalGame{}
	}
	return c.JSON(http.StatusOK, games)
}

func (h *SyncHandler) HandleListExternalGames(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()

	// One entry per set of editions (#1449), from externalGameListQuery.
	var games []externalGameResponse
	err = h.db.NewRaw(externalGameListQuery,
		userID, sf, userID,
	).Scan(ctx, &games)
	if err != nil {
		return dbError(ctx, "sync: list external games", err)
	}
	if games == nil {
		games = []externalGameResponse{}
	}
	for i := range games {
		if games[i].PlatformsCSV != "" {
			games[i].Platforms = strings.Split(games[i].PlatformsCSV, ",")
		} else {
			games[i].Platforms = []string{}
		}
		games[i].StoreURL, games[i].StoreSearchURL = storefront.Links(games[i].Storefront, games[i].StoreLink, games[i].Title)
		if err := json.Unmarshal(games[i].EditionsJSON, &games[i].Editions); err != nil {
			slog.ErrorContext(ctx, "sync: list external games: decode editions", logging.KeyErr, err, logging.KeyExternalGameID, games[i].ID, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to list external games")
		}
		for j := range games[i].Editions {
			e := &games[i].Editions[j]
			if e.StoreLink != nil {
				if url, ok := storefront.StoreURL(games[i].Storefront, *e.StoreLink); ok {
					e.StoreURL = &url
				}
				e.StoreLink = nil
			}
		}
	}
	return c.JSON(http.StatusOK, games)
}

// externalGameListQuery lists a storefront's External games, one entry per set
// of editions (externalgame.EditionKey). Parameters: user id, storefront, and
// the user id again for the library entries.
//
// The sets come from syncEditionSets, shared with the review badge. The entry
// is the set's representative; a set with an edition in flight is hidden. Its
// platforms are those of all editions. failed_job_item_id is the newest
// item of the first retryable edition, only while the entry shows as failed.
// editions_json lists every edition of the set in id order, each with its own
// platforms and store link (#1452).
//
// The orphan fields are per set, matching rematch's orphan check: links of any
// edition, "other" meaning outside the set; with the set on several user
// games, the smallest count among them (zero: at least one would be orphaned),
// and the user game the representative's own links are on, else the lowest id.
// The links are the user's own: the lookup names the user rather than trusting
// that only their library entries link to their External games.
var externalGameListQuery = syncEditionSets(`eg.user_id = ? AND eg.storefront = ?`) + `
	SELECT r.id, r.storefront, r.external_id, r.title, r.resolved_igdb_id, r.is_skipped,
	       s.is_available, r.is_subscription,
	       COALESCE(fl.has_user_game, false) AS has_user_game, fl.user_game_id,
	       g.title AS igdb_title,
	       COALESCE(fl.other_count, 0) AS user_game_other_platform_count,
	       CASE
	           WHEN r.is_skipped THEN 'skipped'
	           WHEN s.failed THEN 'failed'
	           ELSE r.state
	       END AS sync_status,
	       CASE WHEN NOT r.is_skipped THEN s.retry_item_id END AS failed_job_item_id,
	       COALESCE(
	           (SELECT string_agg(DISTINCT egp.platform, ',' ORDER BY egp.platform)
	            FROM external_game_platforms egp
	            WHERE egp.external_game_id = ANY(s.ids)),
	           '') AS platforms_csv,
	       r.store_link,
	       (SELECT json_agg(json_build_object(
	                   'id', e.id,
	                   'external_id', e.external_id,
	                   'platforms', COALESCE(
	                       (SELECT json_agg(egp.platform ORDER BY egp.platform)
	                        FROM external_game_platforms egp
	                        WHERE egp.external_game_id = e.id),
	                       '[]'::json),
	                   'store_link', e.store_link,
	                   'is_available', e.is_available)
	               ORDER BY e.id)
	        FROM edition_rows e WHERE e.rep_id = s.rep_id) AS editions_json
	FROM edition_sets s
	JOIN edition_rows r ON r.id = s.rep_id
	LEFT JOIN games g ON g.id = r.resolved_igdb_id
	LEFT JOIN LATERAL (
		SELECT true AS has_user_game,
		       COALESCE(MIN(ug_id) FILTER (WHERE own), MIN(ug_id)) AS user_game_id,
		       MIN(others) AS other_count
		FROM (
			SELECT l.user_game_id AS ug_id,
			       bool_or(l.external_game_id = r.id) AS own,
			       (SELECT COUNT(*) FROM user_game_platforms o
			        WHERE o.user_game_id = l.user_game_id
			          AND (o.external_game_id IS NULL OR o.external_game_id <> ALL(s.ids))
			       ) AS others
			FROM user_game_platforms l
			JOIN user_games ug ON ug.id = l.user_game_id AND ug.user_id = ?
			WHERE l.external_game_id = ANY(s.ids)
			GROUP BY l.user_game_id
		) per_user_game
		HAVING COUNT(*) > 0
	) fl ON true
	WHERE ` + syncSetListed + `
	ORDER BY r.title ASC, r.id`

// HandleResetSyncData handles DELETE /api/sync/:storefront/data.
// It cancels any active sync job for the storefront, then deletes all
// external_games and user_game_platforms rows for the user+storefront,
// and resets last_synced_at. Credentials are not affected.
func (h *SyncHandler) HandleResetSyncData(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	reqCtx := c.Request().Context()
	ctx := context.WithoutCancel(reqCtx)

	// Cancel the storefront's active syncs through the module first. A
	// dispatch still running notices at its next batch: its writes are
	// conditional on the Job being active, so it cannot put back the games
	// deleted below.
	var activeJobs []string
	if err := h.db.NewRaw(
		`SELECT id FROM jobs WHERE user_id = ? AND source = ? AND job_type = ? AND status IN (?)`,
		userID, sf, models.JobTypeSync, bun.List(models.ActiveJobStatuses()),
	).Scan(reqCtx, &activeJobs); err != nil {
		logDBError(reqCtx, "sync: find active jobs failed", err, logging.KeySource, sf)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to cancel active job")
	}
	for _, jobID := range activeJobs {
		jobCtx := logging.WithJobID(reqCtx, jobID)
		if err := h.lc.Cancel(context.WithoutCancel(jobCtx), jobID); err != nil && !errors.Is(err, joblifecycle.ErrJobNotActive) && !errors.Is(err, joblifecycle.ErrGone) {
			slog.ErrorContext(jobCtx, "sync: cancel active job failed", logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to cancel active job")
		}
	}

	if err := h.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := usergame.RemoveStorefrontPlatforms(ctx, tx, userID, sf); err != nil {
			return err
		}
		if err := externalgame.DeleteForStorefront(ctx, tx, userID, sf); err != nil {
			return err
		}
		if err := dlcimport.DeleteForStorefront(ctx, tx, userID, sf); err != nil {
			return err
		}
		_, err := tx.NewRaw(
			`UPDATE user_sync_configs SET last_synced_at = NULL, updated_at = now()
			 WHERE user_id = ? AND storefront = ?`,
			userID, sf,
		).Exec(ctx)
		return err
	}); err != nil {
		return dbWriteError(c.Request().Context(), "failed to reset sync data", "sync: reset sync data failed", err, logging.KeySource, sf)
	}

	return c.NoContent(http.StatusNoContent)
}

// HandleRetryFailedExternalGames retries every External game of the
// storefront whose newest item failed by the view's rule (it failed, nothing
// wrote the game since, and its Job is active or completed), each edition of a
// set on its own. Items are retried through the module per Job,
// newest Job first: a Job that cannot be retried (failed or cancelled, or
// refused because another sync is active, including one this request has just
// reopened) is left as it is. It answers 204 either way.
func (h *SyncHandler) HandleRetryFailedExternalGames(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)
	sf, err := storefrontParam(c)
	if err != nil {
		return err
	}
	reqCtx := c.Request().Context()

	var rows []struct {
		ItemID string `bun:"item_id"`
		JobID  string `bun:"job_id"`
	}
	if err := h.db.NewRaw(`
		SELECT ni.id AS item_id, ni.job_id
		FROM external_games eg
		`+syncNewestItemJoin+`
		WHERE eg.user_id = ? AND eg.storefront = ? AND NOT eg.is_skipped
		  AND `+syncRetryable+`
		ORDER BY nj.created_at DESC, nj.id, ni.id`,
		userID, sf,
	).Scan(reqCtx, &rows); err != nil {
		logDBError(reqCtx, "sync: retry-failed: find items", err, logging.KeySource, sf)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to retry failed items")
	}
	var order []string
	byJob := map[string][]string{}
	for _, r := range rows {
		if _, ok := byJob[r.JobID]; !ok {
			order = append(order, r.JobID)
		}
		byJob[r.JobID] = append(byJob[r.JobID], r.ItemID)
	}
	for _, jobID := range order {
		jobCtx := logging.WithJobID(reqCtx, jobID)
		_, err := h.lc.Retry(context.WithoutCancel(jobCtx), jobID, byJob[jobID])
		switch {
		case err == nil, errors.Is(err, joblifecycle.ErrNotRetryable), errors.Is(err, joblifecycle.ErrDuplicateActive),
			errors.Is(err, joblifecycle.ErrJobNotActive), errors.Is(err, joblifecycle.ErrGone):
		default:
			slog.ErrorContext(jobCtx, "sync: retry-failed", logging.KeySource, sf, logging.KeyErr, err, logging.Cat(logging.CategoryDB))
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to retry failed items")
		}
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *SyncHandler) HandleGOGConnect(c *echo.Context) error {
	userID := auth.UserIDFromContext(c)

	var body struct {
		AuthCode string `json:"auth_code"`
	}
	if err := c.Bind(&body); err != nil {
		return apierror.New(apierror.AuthCodeRequired)
	}

	username, err := h.connections.ConnectGOG(c.Request().Context(), userID, body.AuthCode)
	switch {
	case errors.Is(err, storefront.ErrGOGAuthCodeMissing):
		return apierror.New(apierror.AuthCodeRequired)
	case errors.Is(err, storefront.ErrInvalidGOGAuthCode):
		return codedOrBadRequest(err)
	case errors.Is(err, storefront.ErrGOGSignInFailed):
		// GOG's answer is logged, not echoed (#1528).
		slog.WarnContext(c.Request().Context(), "gog: code exchange failed", logging.KeyErr, err, logging.KeySource, "gog", logging.Cat(logging.CategoryExternalAPI))
		return apierror.New(apierror.GOGSignInFailed)
	case err != nil:
		slog.ErrorContext(c.Request().Context(), "gog: persist credentials failed", logging.KeyErr, err, logging.KeySource, "gog", logging.Cat(logging.CategoryDB))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to persist GOG connection")
	}

	return c.JSON(http.StatusOK, connectedResponse(username))
}
