package api

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/uptrace/bun"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	riverdatabasesql "github.com/riverqueue/river/riverdriver/riverdatabasesql"

	"github.com/drzero42/nexorious/docs"
	"github.com/drzero42/nexorious/internal/apierror"
	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/backup"
	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	maint "github.com/drzero42/nexorious/internal/middleware"
	migrate "github.com/drzero42/nexorious/internal/migrate"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	amazongamessvc "github.com/drzero42/nexorious/internal/services/amazongames"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
	gogsvc "github.com/drzero42/nexorious/internal/services/gog"
	humblesvc "github.com/drzero42/nexorious/internal/services/humble"
	"github.com/drzero42/nexorious/internal/services/igdb"
	itchiosvc "github.com/drzero42/nexorious/internal/services/itchio"
	microsoftstoresvc "github.com/drzero42/nexorious/internal/services/microsoftstore"
	nintendoeshopsvc "github.com/drzero42/nexorious/internal/services/nintendoeshop"
	playstationstoresvc "github.com/drzero42/nexorious/internal/services/playstationstore"
	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/updatecheck"
	"github.com/drzero42/nexorious/internal/storefront"
	"github.com/drzero42/nexorious/internal/worker/tasks"
	"github.com/drzero42/nexorious/ui"
)

// appStateJSON responds to an /api/* request that is blocked by an app-state
// gate (DB unavailable, migrations pending, or setup required) with a
// machine-readable 503 instead of a 302 to an HTML page. A running SPA follows
// redirects transparently and would otherwise try to JSON.parse the HTML target
// (see issue #771); the JSON body lets the client detect the state and perform a
// hard navigation to the appropriate page.
func appStateJSON(c *echo.Context, appState string) error {
	return c.JSON(http.StatusServiceUnavailable, map[string]string{"app_state": appState})
}

// registerObservabilityMiddleware wires the panic/request-id/request-logging
// middleware in the order the JSON logging pipeline depends on. Extracted from
// New so tests can exercise the exact production ordering (issue #943).
//
// Ordering (outermost → innermost): PanicLogger → RequestID → RequestLogger →
// Recover. RequestLogger sits OUTSIDE Recover so a handler panic — which Recover
// converts into a *middleware.PanicStackError and returns up the chain — still
// reaches RequestLogger, which emits the "request" access-log line with a
// resolved 500 status. PanicLogger, outermost, then sees that same error
// (RequestLogger returns it) and emits the distinct category=panic line. With
// Recover outermost (the old order) the panic unwound past RequestLogger before
// becoming an error, so panicking requests produced no access-log line at all.
// RequestID stays outside RequestLogger so request_id is in ctx when it logs.
func registerObservabilityMiddleware(e *echo.Echo) {
	e.Use(PanicLogger())
	e.Use(RequestIDMiddleware())
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus:    true,
		LogURI:       true,
		LogMethod:    true,
		LogLatency:   true,
		LogRoutePath: true,
		HandleError:  true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			// request_id (and user_id on authenticated routes) are injected from
			// the request context by logging.ContextHandler — do NOT pass them as
			// explicit attrs here or the JSON line carries the key twice. The level
			// is chosen by status + route so asset/poll noise lands at Debug.
			ctx := c.Request().Context()
			uri := v.URI
			// The rest of the URI is the link's token, which is a secret. By path,
			// not route: a GET of a link lands on the SPA's catch-all.
			if strings.HasPrefix(c.Request().URL.Path, coverUploadPrefix) {
				uri = coverUploadRoute
			}
			attrs := []any{
				"method", v.Method,
				"uri", uri,
				logging.KeyRoute, v.RoutePath,
				logging.KeyStatus, v.Status,
				logging.KeyDurationMS, v.Latency.Milliseconds(),
			}
			if v.Error != nil {
				attrs = append(attrs, logging.KeyErr, v.Error)
			}
			slog.Log(ctx, requestLogLevel(v.Status, v.RoutePath), "request", attrs...)
			return nil
		},
	}))
	e.Use(middleware.Recover())
}

// New creates and configures the Echo instance with all middleware and routes.
// The caller is responsible for configuring the global slog logger before calling New.
// Option configures New.
type Option func(*options)

type options struct {
	riverClient  *river.Client[pgx.Tx]
	lifecycle    *joblifecycle.Module
	notifySender notify.Sender
	pushSender   notify.PushSender
	vapidStore   *notify.VAPIDStore
	steamClient  *steamsvc.Client
	prices       *pricetracking.Module
}

// WithRiverClient gives the handlers the working River client.
func WithRiverClient(rc *river.Client[pgx.Tx]) Option {
	return func(o *options) { o.riverClient = rc }
}

// WithLifecycle gives the handlers the process's Job lifecycle module. Without
// it New builds one on db (tests).
func WithLifecycle(lc *joblifecycle.Module) Option {
	return func(o *options) { o.lifecycle = lc }
}

// WithNotifySender gives the notification test endpoints the process's
// sender, the one the notify worker sends with. Without it New builds one that
// refuses local addresses (notify.BlockLocal), never one that allows all.
func WithNotifySender(s notify.Sender) Option {
	return func(o *options) { o.notifySender = s }
}

// WithPushSender gives the push channel test endpoint the process's push
// sender, the one the notify worker pushes with. Without it New builds one that
// refuses local addresses (notify.BlockLocal).
func WithPushSender(s notify.PushSender) Option {
	return func(o *options) { o.pushSender = s }
}

// WithVAPIDStore gives the push endpoints the process's VAPID key store.
// Without it New builds one on db.
func WithVAPIDStore(s *notify.VAPIDStore) Option {
	return func(o *options) { o.vapidStore = s }
}

// WithSteamClient gives the sync handlers the process's Steam client, the one
// the sync workers use, so they share its rate limit. Without it New builds one
// with its own limiter at the default rate.
func WithSteamClient(c *steamsvc.Client) Option {
	return func(o *options) { o.steamClient = c }
}

// WithPriceTracking gives the handlers the process's price tracking module, the
// one the Price check worker uses, so they share the Sellers' rate limits.
// Without it New builds one with limiters of its own.
func WithPriceTracking(m *pricetracking.Module) Option {
	return func(o *options) { o.prices = m }
}

// newDefaultLifecycle builds a lifecycle module on db with the registered
// kinds, for callers that did not pass the process's own.
func newDefaultLifecycle(db *bun.DB) *joblifecycle.Module {
	if db == nil {
		return nil
	}
	txc, err := river.NewClient(riverdatabasesql.New(db.DB), &river.Config{})
	if err != nil {
		panic("api: insert-only river client: " + err.Error())
	}
	lc := joblifecycle.New(db, txc)
	tasks.RegisterLifecycleKinds(lc)
	return lc
}

func New(encrypter *crypto.Encrypter, cfg *config.Config, migrator *migrate.Migrator, db *bun.DB, resolvedDatabaseURL string, igdbClient *igdb.Client, backupSvc *backup.Service, version, commit string, updateState *updatecheck.State, opts ...Option) *echo.Echo {
	// Echo v5.3 groups auto-register catch-all 404 routes that run the group's
	// middleware; the empty-prefix admin group would then auth-gate "/" (the SPA).
	e := echo.NewWithConfig(echo.Config{
		NoGroupAutoRegister404Routes: true,
		IPExtractor:                  clientAddressExtractor(cfg.TrustedProxies),
	})

	var o options
	for _, opt := range opts {
		opt(&o)
	}
	rc := o.riverClient
	lifecycle := o.lifecycle
	if lifecycle == nil {
		lifecycle = newDefaultLifecycle(db)
	}
	notifySender := o.notifySender
	if notifySender == nil {
		notifySender = notify.NewShoutrrrSender(notify.BlockLocal)
	}
	vapidStore := o.vapidStore
	if vapidStore == nil {
		vapidStore = notify.NewVAPIDStore(db, encrypter)
	}
	pushSender := o.pushSender
	if pushSender == nil {
		pushSender = notify.NewWebPushSender(notify.BlockLocal, vapidStore)
	}
	steamClient := o.steamClient
	if steamClient == nil {
		steamClient = steamsvc.NewClient(steamsvc.Options{})
	}

	prices := o.prices
	if prices == nil {
		prices = pricetracking.New(db, igdbClient, seller.All(), func(_ string, rps float64, burst int) ratelimit.Limiter {
			return ratelimit.NewLocal(rps, burst)
		})
	}

	// Before every gate, so a redirect or an error carries the headers too.
	e.Pre(securityHeaders())
	registerObservabilityMiddleware(e)
	// Before every gate and handler, so no body is read past its limit.
	e.Use(bodyLimitMiddleware())

	// Gate 1: DB unavailable, a restore that did not finish or a database
	// server too old to run on — redirect everything except /db-error and its
	// script, /health, /metrics, /static/app.css and the help. Restore-failed and
	// version-unsupported must be here, not in Gate 2, which lets /migrate
	// through.
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			state := migrator.State()
			if state.StopsAtDBError() {
				path := c.Request().URL.Path
				if path == "/db-error" || path == dbErrorScriptPath || path == "/health" || path == "/metrics" || path == "/static/app.css" ||
					maint.IsHelpPath(path) {
					return next(c)
				}
				if strings.HasPrefix(path, "/api/") {
					return appStateJSON(c, state.String())
				}
				return c.Redirect(http.StatusFound,
					"/db-error?from="+url.QueryEscape(c.Request().RequestURI))
			}
			return next(c)
		}
	})

	// Gate 2: migrations pending — redirect everything except /migrate* and its script, /api/migrate*, /health, /metrics, /static/app.css, brand assets, the help
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			state := migrator.State()
			if state != migrate.AppStateReady && !state.StopsAtDBError() {
				path := c.Request().URL.Path
				if strings.HasPrefix(path, "/migrate") || path == migrateScriptPath || strings.HasPrefix(path, "/api/migrate") ||
					path == "/health" || path == "/metrics" || path == "/static/app.css" ||
					maint.IsBrandAsset(path) || maint.IsHelpPath(path) {
					return next(c)
				}
				if strings.HasPrefix(path, "/api/") {
					return appStateJSON(c, state.String())
				}
				return c.Redirect(http.StatusFound, "/migrate")
			}
			return next(c)
		}
	})

	// Gate 3: setup required — redirect everything except /setup and its script, /api/auth/setup/*, /health, /metrics, /api/migrate*, /static/app.css, brand assets, the help
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if migrator.NeedsSetup() {
				path := c.Request().URL.Path
				if path == "/setup" || path == setupScriptPath || strings.HasPrefix(path, "/api/auth/setup") ||
					path == "/health" || path == "/metrics" || strings.HasPrefix(path, "/api/migrate") ||
					path == "/static/app.css" || maint.IsBrandAsset(path) || maint.IsHelpPath(path) {
					return next(c)
				}
				if strings.HasPrefix(path, "/api/") {
					return appStateJSON(c, "needs_setup")
				}
				return c.Redirect(http.StatusFound, "/setup")
			}
			return next(c)
		}
	})

	// Gate 4: Maintenance mode — blocks most requests during restore
	e.Use(maint.MaintenanceMiddleware())

	if len(cfg.CORSOrigins) > 0 {
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins:     cfg.CORSOrigins,
			AllowCredentials: true,
			// Browser MCP clients send Mcp-Protocol-Version on /api/mcp. The
			// endpoint is stateless, so Mcp-Session-Id is never used.
			AllowHeaders: []string{"Content-Type", "Authorization", "Mcp-Protocol-Version"},
			AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		}))
	}

	mh := migrate.NewHandler(migrator, db)
	registerRoutes(e, encrypter, cfg, mh, db, migrator, resolvedDatabaseURL, igdbClient, backupSvc, version, commit, updateState, rc, lifecycle, notifySender, pushSender, vapidStore, steamClient, prices)

	return e
}

func registerRoutes(e *echo.Echo, encrypter *crypto.Encrypter, cfg *config.Config, mh *migrate.Handler, db *bun.DB, migrator *migrate.Migrator, resolvedDatabaseURL string, igdbClient *igdb.Client, backupSvc *backup.Service, version, commit string, updateState *updatecheck.State, riverClient *river.Client[pgx.Tx], lifecycle *joblifecycle.Module, notifySender notify.Sender, pushSender notify.PushSender, vapidStore *notify.VAPIDStore, steamClient *steamsvc.Client, prices *pricetracking.Module) {
	// Migration routes (bypass gate 2 via prefix)
	e.GET("/migrate", mh.HandleMigrateUI)
	e.GET("/api/migrate/status", mh.HandleStatus)
	e.POST("/api/migrate/run", mh.HandleRun)
	e.GET("/api/migrate/progress", mh.HandleProgress)

	// Health check — bypassed by all gates
	igdbStatus := igdbClient.Status()
	e.GET("/health", func(c *echo.Context) error {
		state := migrator.State()
		status := "ok"
		if state != migrate.AppStateReady {
			status = state.String()
		}
		body := map[string]any{
			"status":      status,
			"igdb_status": igdbStatus,
			"instance_id": instanceID,
			// Maintenance mode is switched on by a restore and only by a restore.
			"restore_in_progress": maint.IsMaintenanceMode(),
		}
		if state == migrate.AppStateDBVersionUnsupported {
			// nexctl names it: every /api route answers 503 in this state.
			body["postgres_version"] = migrator.ServerVersion().String()
		}
		return c.JSON(http.StatusOK, body)
	})

	// Prometheus metrics — unauthenticated and always-on when enabled. Mounted
	// only if the meter provider produced a handler (OTEL_METRICS_ENABLED=true).
	// Carries no secrets; labels are bounded (source/status/outcome, never user_id).
	if h := observability.MetricsHandler(); h != nil {
		e.GET("/metrics", echo.WrapHandler(h))
	} else {
		// Metrics disabled: answer 404 explicitly. The state gates allowlist
		// /metrics unconditionally, so without an own route a scrape would fall
		// through to the SPA catch-all and get index.html with 200 — masking a
		// misconfigured scrape target as a healthy one.
		e.GET("/metrics", func(c *echo.Context) error {
			return c.NoContent(http.StatusNotFound)
		})
	}

	// DB-error route (bypassed by Gate 1)
	dh := NewDBErrorHandler(resolvedDatabaseURL, migrator)
	e.GET("/db-error", dh.HandleDBError)

	// Shared stylesheet for /migrate, /db-error, /setup.
	// Must be allow-listed by every state gate (see Gate 1/2/3/4 above and the maintenance middleware).
	e.GET("/static/app.css", func(c *echo.Context) error {
		f, err := ui.SharedBox.Open("shared/app.css")
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		c.Response().Header().Set("Cache-Control", "public, max-age=3600")
		return c.Stream(http.StatusOK, "text/css; charset=utf-8", f)
	})

	// The standalone pages' scripts, each let through by the gate that shows
	// its page. They are files because the Content-Security-Policy allows no
	// inline script.
	e.GET(dbErrorScriptPath, serveScript(ui.DBErrorBox, "db-error/db-error.js"))
	e.GET(migrateScriptPath, serveScript(ui.MigrateBox, "migrate/migrate.js"))
	e.GET(setupScriptPath, serveScript(ui.SetupBox, "setup/setup.js"))

	// The help this install was built with, without a session (every gate
	// lets it through).
	helpFS, err := fs.Sub(docs.FS, "dist")
	if err != nil {
		panic(fmt.Sprintf("api: help sub-FS: %v", err))
	}
	if err := registerHelpRoutes(e, helpFS); err != nil {
		panic(fmt.Sprintf("api: help routes: %v", err))
	}

	// Setup page (bypassed by Gate 3)
	e.GET("/setup", func(c *echo.Context) error {
		if !migrator.NeedsSetup() {
			return c.Redirect(http.StatusFound, "/")
		}
		f, err := ui.SetupBox.Open("setup/index.html")
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return c.Stream(http.StatusOK, "text/html; charset=utf-8", f)
	})

	// Setup API routes (bypassed by Gate 3)
	sh := NewSetupHandler(db, cfg, migrator)
	e.POST("/api/auth/setup/admin", sh.HandleSetupAdmin)

	// Backup handler — used by both setup restore and admin routes
	bh := NewBackupHandler(backupSvc, db)
	e.POST("/api/auth/setup/restore", bh.HandleSetupRestore)
	e.GET("/api/auth/setup/backups", bh.HandleSetupListBackups)
	e.POST("/api/auth/setup/restore/disk", bh.HandleSetupRestoreFromDisk)

	// Auth routes — only registered when a DB is available.
	if db != nil {
		ah := NewAuthHandler(db, cfg, encrypter)

		// Public auth routes (no auth required)
		e.POST("/api/auth/login", ah.HandleLogin)
		e.POST("/api/auth/login/code", ah.HandleLoginCode)

		// Auth-protected auth routes
		authGroup := e.Group("/api/auth", auth.AuthMiddleware(db))
		authGroup.POST("/logout", ah.HandleLogout)
		authGroup.GET("/me", ah.HandleGetMe)
		authGroup.PUT("/change-password", ah.HandleChangePassword)
		authGroup.GET("/two-factor", ah.HandleTwoFactorStatus)
		authGroup.POST("/two-factor/setup", ah.HandleTwoFactorSetup)
		authGroup.POST("/two-factor/confirm", ah.HandleTwoFactorConfirm)
		authGroup.POST("/two-factor/disable", ah.HandleTwoFactorDisable)
		authGroup.POST("/two-factor/recovery-codes", ah.HandleNewRecoveryCodes)
		authGroup.GET("/username/check/:username", ah.HandleCheckUsername)
		authGroup.PUT("/username", ah.HandleChangeUsername)
		authGroup.GET("/sessions", ah.HandleListSessions)
		authGroup.DELETE("/sessions", ah.HandleRevokeAllOtherSessions)
		authGroup.DELETE("/sessions/:id", ah.HandleRevokeSession)
		authGroup.GET("/api-keys", ah.HandleListAPIKeys)
		authGroup.POST("/api-keys", ah.HandleCreateAPIKey)
		authGroup.DELETE("/api-keys/:id", ah.HandleRevokeAPIKey)

		// Version — auth-protected (session cookie or API key), not cached
		// (changes on every deploy). Build/version detail is reconnaissance for
		// an attacker, so it must not be readable before login (issue #1108).
		versionGroup := e.Group("/api/version", auth.AuthMiddleware(db))
		versionGroup.GET("", func(c *echo.Context) error {
			c.Response().Header().Set("Cache-Control", "no-store")
			resp := map[string]any{
				"version":              version,
				"commit":               commit,
				"update_check_enabled": cfg.UpdateCheckEnabled,
				"update_available":     false,
				"latest_version":       "",
				"release_url":          "",
			}
			if cfg.UpdateCheckEnabled && updateState != nil {
				if latest, releaseURL := updateState.Latest(); updatecheck.UpdateAvailable(version, latest) {
					resp["update_available"] = true
					resp["latest_version"] = latest
					resp["release_url"] = releaseURL
				}
			}
			return c.JSON(http.StatusOK, resp)
		})

		// Changelog — auth-protected. Owns parsing/slicing the embedded
		// CHANGELOG.md and the per-user last_seen marker (issue #1137).
		clh := NewChangelogHandler(db, version)
		changelogGroup := e.Group("/api/changelog", auth.AuthMiddleware(db))
		changelogGroup.GET("/unseen", clh.HandleUnseen) // static route before ""
		changelogGroup.GET("", clh.HandleGet)

		// Platform and storefront routes (all auth-protected)
		ph := NewPlatformsHandler(db)
		platformsGroup := e.Group("/api/platforms", auth.AuthMiddleware(db))
		platformsGroup.GET("", ph.HandleListPlatforms)
		platformsGroup.PATCH("/choices", ph.HandlePatchChoices)
		platformsGroup.GET("/simple-list", ph.HandleSimpleList)
		platformsGroup.GET("/storefronts/simple-list", ph.HandleStorefrontSimpleList)
		platformsGroup.GET("/storefronts", ph.HandleListStorefronts)
		platformsGroup.GET("/storefronts/:storefront", ph.HandleGetStorefront)
		platformsGroup.GET("/:platform/storefronts", ph.HandlePlatformStorefronts)
		platformsGroup.GET("/:platform", ph.HandleGetPlatform)

		// Tag routes (all auth-protected)
		th := NewTagsHandler(db)
		tagsGroup := e.Group("/api/tags", auth.AuthMiddleware(db))
		tagsGroup.GET("", th.HandleListTags)
		tagsGroup.POST("", th.HandleCreateTag)
		tagsGroup.PUT("/:id", th.HandleUpdateTag)
		tagsGroup.DELETE("/:id", th.HandleDeleteTag)

		// Pools routes (Play Planning, #955). Static /reorder + /memberships before /:id.
		poolsHandler := NewPoolsHandler(db)
		poolsGroup := e.Group("/api/pools", auth.AuthMiddleware(db))
		poolsGroup.GET("", poolsHandler.HandleListPools)
		poolsGroup.POST("", poolsHandler.HandleCreatePool)
		poolsGroup.POST("/reorder", poolsHandler.HandleReorderPools)
		poolsGroup.GET("/memberships", poolsHandler.HandleListGameMemberships)
		poolsGroup.GET("/:id", poolsHandler.HandleGetPool)
		poolsGroup.PUT("/:id", poolsHandler.HandleUpdatePool)
		poolsGroup.DELETE("/:id", poolsHandler.HandleDeletePool)
		poolsGroup.POST("/:id/games", poolsHandler.HandleAddPoolGame)
		poolsGroup.POST("/:id/games/bulk", poolsHandler.HandleBulkAddPoolGames)
		poolsGroup.DELETE("/:id/games/:userGameId", poolsHandler.HandleRemovePoolGame)
		poolsGroup.PUT("/:id/queue", poolsHandler.HandleSetQueue)

		// The Command menu's search (#2153)
		e.GET("/api/search", NewSearchHandler(db).HandleSearch, auth.AuthMiddleware(db))

		// Library Smells routes (#1144). Static "" before "/:checkID"; the
		// /apply, /ignore, /ignored segments are children of :checkID.
		smellsHandler := NewLibrarySmellsHandler(db)
		smellsGroup := e.Group("/api/library/smells", auth.AuthMiddleware(db))
		smellsGroup.GET("", smellsHandler.HandleSummary)
		smellsGroup.GET("/:checkID", smellsHandler.HandleList)
		smellsGroup.POST("/:checkID/apply", smellsHandler.HandleApply)
		smellsGroup.POST("/:checkID/ignore", smellsHandler.HandleIgnore)
		smellsGroup.DELETE("/:checkID/ignore", smellsHandler.HandleRestore)
		smellsGroup.GET("/:checkID/ignored", smellsHandler.HandleListIgnored)

		// Games routes (all auth-protected)
		gh := NewGamesHandler(db, igdbClient, cfg, lifecycle)
		gamesGroup := e.Group("/api/games", auth.AuthMiddleware(db))
		gamesGroup.POST("/metadata/refresh-job", gh.HandleStartMetadataRefreshJob)
		gamesGroup.POST("/store-links/refresh-job", gh.HandleStartStoreLinkRefreshJob)
		gamesGroup.POST("/search/igdb", gh.HandleSearchIGDB)
		gamesGroup.GET("/igdb/:igdb_id", gh.HandleGetIGDBGame)
		gamesGroup.GET("/igdb/:igdb_id/dlc", gh.HandleListIGDBDLC)
		gamesGroup.POST("/igdb-import", gh.HandleImportFromIGDB)

		// User Games routes (all auth-protected)
		ugh := NewUserGamesHandler(db, lifecycle, prices, cfg.StoragePath)
		userGamesGroup := e.Group("/api/user-games", auth.AuthMiddleware(db))
		userGamesGroup.GET("", ugh.HandleListUserGames)
		userGamesGroup.POST("", ugh.HandleCreateUserGame)
		userGamesGroup.DELETE("", ugh.HandleClearLibrary)
		userGamesGroup.PUT("/bulk-update", ugh.HandleBulkUpdate)
		userGamesGroup.DELETE("/bulk-delete", ugh.HandleBulkDelete)
		userGamesGroup.GET("/ids", ugh.HandleListUserGameIDs)
		userGamesGroup.GET("/filter-options", ugh.HandleFilterOptions)
		userGamesGroup.GET("/stats", ugh.HandleCollectionStats)
		userGamesGroup.GET("/:id", ugh.HandleGetUserGame)
		userGamesGroup.PUT("/:id", ugh.HandleUpdateUserGame)
		userGamesGroup.DELETE("/:id", ugh.HandleDeleteUserGame)
		userGamesGroup.PUT("/:id/progress", ugh.HandleUpdateProgress)
		userGamesGroup.PUT("/:id/tags", ugh.HandleReplaceTags)
		userGamesGroup.PUT("/:id/cover", ugh.HandleSetCustomCover)
		userGamesGroup.DELETE("/:id/cover", ugh.HandleRemoveCustomCover)
		userGamesGroup.GET("/:id/cover/:name", ugh.HandleGetCustomCover)
		coverLinks := newCoverLinkHandler(ugh, encrypter, cfg.SessionCookieSecure)
		userGamesGroup.POST("/:id/cover/upload-link", coverLinks.HandleCreateCoverLink)
		// No auth middleware: the link's signed token is the sign-in.
		e.POST(coverUploadRoute, coverLinks.HandleUploadCover)
		userGamesGroup.GET("/:id/dlc", gh.HandleGetUserGameDLC)
		userGamesGroup.GET("/:id/versions", ugh.HandleGetUserGameVersions)
		userGamesGroup.GET("/:id/platforms", ugh.HandleListPlatforms)
		userGamesGroup.POST("/:id/platforms", ugh.HandleCreatePlatform)
		userGamesGroup.POST("/:id/move-to-library", ugh.HandleMoveToLibrary)
		userGamesGroup.PUT("/:id/platforms/:platform_id", ugh.HandleUpdatePlatform)
		userGamesGroup.DELETE("/:id/platforms/:platform_id", ugh.HandleDeletePlatform)

		// Jobs routes (all auth-protected)
		jh := NewJobsHandler(db, lifecycle)
		jobsGroup := e.Group("/api/jobs", auth.AuthMiddleware(db))
		jobsGroup.GET("", jh.HandleListJobs)
		jobsGroup.GET("/pending-review-count", jh.HandlePendingReviewCount)
		jobsGroup.GET("/status/:job_type", jh.HandleJobTypeStatus)
		jobsGroup.GET("/recent", jh.HandleRecentJobs)
		jobsGroup.GET("/:id", jh.HandleGetJob)
		jobsGroup.GET("/:id/items", jh.HandleGetJobItems)
		jobsGroup.POST("/:id/cancel", jh.HandleCancelJob)
		jobsGroup.DELETE("/:id", jh.HandleDeleteJob)
		jobsGroup.POST("/:id/retry-failed", jh.HandleRetryFailed)

		// Job Items routes (all auth-protected)
		jih := NewJobItemsHandler(db, lifecycle)
		jobItemsGroup := e.Group("/api/job-items", auth.AuthMiddleware(db))
		jobItemsGroup.GET("/:id", jih.HandleGetJobItem)
		jobItemsGroup.POST("/:id/retry", jih.HandleRetryItem)
		jobItemsGroup.POST("/:id/resolve", jih.HandleResolveItem)
		jobItemsGroup.POST("/:id/skip", jih.HandleSkipItem)

		// Import routes (all auth-protected)
		imh := NewImportHandler(lifecycle, igdbClient)
		importGroup := e.Group("/api/import", auth.AuthMiddleware(db))
		importGroup.GET("/sources", imh.HandleListImportSources)
		importGroup.POST("/nexorious", imh.HandleImportNexorious)
		importGroup.POST("/csv/inspect", imh.HandleImportCSVInspect)
		importGroup.POST("/csv", imh.HandleImportCSV)
		for _, src := range importer.Sources() {
			importGroup.POST("/"+src.Slug, imh.handleImportSource(src))
		}

		// Export routes (all auth-protected)
		exh := NewExportHandler(db, lifecycle, cfg.StoragePath)
		exportGroup := e.Group("/api/export", auth.AuthMiddleware(db))
		exportGroup.POST("/json", exh.HandleExportJSON)
		exportGroup.POST("/csv", exh.HandleExportCSV)
		exportGroup.GET("/:id/download", exh.HandleDownload)

		// Admin backup routes (auth + admin required)
		adminGroup := e.Group("", auth.AuthMiddleware(db), auth.AdminMiddleware())
		adminBackups := adminGroup.Group("/api/admin/backups")
		adminBackups.GET("/config", bh.HandleGetConfig)
		adminBackups.PUT("/config", bh.HandleUpdateConfig)
		adminBackups.GET("", bh.HandleListBackups)
		adminBackups.POST("", bh.HandleCreateBackup)
		adminBackups.DELETE("/:id", bh.HandleDeleteBackup)
		adminBackups.GET("/:id/download", bh.HandleDownloadBackup)
		adminBackups.POST("/:id/restore", bh.HandleRestore)
		adminBackups.POST("/restore/upload", bh.HandleRestoreUpload)

		// Admin user management routes (auth + admin required)
		auh := NewAdminUsersHandler(db, lifecycle)
		auh.RegisterRoutes(adminGroup)

		arh := NewAdminResetHandler(db, lifecycle)
		adminGroup.POST("/api/auth/admin/reset", arh.HandleReset)

		// Admin activity / events feed (auth + admin required)
		eh := NewEventsHandler(db)
		adminGroup.GET("/api/admin/events", eh.HandleList)

		// Admin deployment warnings (auth + admin required)
		ahh := NewAdminHealthHandler(db)
		adminGroup.GET("/api/admin/health-warnings", ahh.HandleList)

		// Admin dashboard statistics (auth + admin required)
		ash := NewAdminStatisticsHandler(db)
		adminGroup.GET("/api/admin/statistics", ash.HandleGet)

		// Notifications routes (all auth-protected)
		nh := NewNotificationsHandler(db, encrypter, notifySender)
		notificationsGroup := e.Group("/api/notifications", auth.AuthMiddleware(db))
		notificationsGroup.POST("/test", nh.HandleTestURL)
		notificationsGroup.GET("/channels", nh.HandleListChannels)
		notificationsGroup.POST("/channels", nh.HandleCreateChannel)
		notificationsGroup.POST("/channels/:id/test", nh.HandleTestChannel)
		notificationsGroup.PATCH("/channels/:id", nh.HandleUpdateChannel)
		notificationsGroup.DELETE("/channels/:id", nh.HandleDeleteChannel)
		notificationsGroup.GET("/event-types", nh.HandleListEventTypes)
		notificationsGroup.GET("/subscriptions", nh.HandleListSubscriptions)
		notificationsGroup.PUT("/subscriptions", nh.HandlePutSubscriptions)
		notificationsGroup.POST("/subscriptions/reset", nh.HandleResetSubscriptions)
		pch := NewPushChannelsHandler(db, pushSender, vapidStore)
		notificationsGroup.GET("/push/key", pch.HandleGetKey)
		notificationsGroup.GET("/push/channels", pch.HandleList)
		notificationsGroup.POST("/push/channels", pch.HandleSubscribe)
		notificationsGroup.PATCH("/push/channels/:id", pch.HandleRename)
		notificationsGroup.DELETE("/push/channels/:id", pch.HandleDelete)
		notificationsGroup.POST("/push/channels/:id/test", pch.HandleTest)

		// Settings routes (all auth-protected)
		sh := NewSettingsHandler(db, lifecycle)
		settingsGroup := e.Group("/api/settings", auth.AuthMiddleware(db))
		settingsGroup.GET("", sh.HandleGet)
		settingsGroup.PATCH("", sh.HandlePatch)

		// Price tracking routes (all auth-protected)
		pth := NewPriceTrackingHandler(db, lifecycle, prices)
		pth.RegisterRoutes(e, adminGroup)

		// Sync routes (all auth-protected)
		synch := NewSyncHandler(SyncDeps{
			DB:        db,
			River:     riverClient,
			Lifecycle: lifecycle,
			Connections: storefront.NewConnections(db, encrypter, storefront.Clients{
				Steam:            steamClient,
				PlayStationStore: playstationstoresvc.NewClient(),
				Epic:             epicgamesstoresvc.NewClient(),
				GOG:              gogsvc.NewClient(),
				HumbleBundle:     humblesvc.NewClient(),
				Amazon:           amazongamessvc.NewClient(),
				ItchIO:           itchiosvc.NewClient(),
				MicrosoftStore:   microsoftstoresvc.NewClient(),
				NintendoEShop:    nintendoeshopsvc.NewClient(),
			}),
			IGDB: igdbClient,
		})
		syncGroup := e.Group("/api/sync", auth.AuthMiddleware(db))
		synch.RegisterRoutes(syncGroup)

		// MCP over Streamable HTTP. Tools dispatch their REST sub-calls back
		// into e in-process, so every sub-call runs the full middleware chain.
		registerMCPRoutes(e, db, cfg.MCPEnabled, cfg.CORSOrigins, version)
	}

	// Static cover art files from disk
	e.GET("/static/cover_art/*", func(c *echo.Context) error {
		http.StripPrefix("/static/cover_art/", http.FileServer(http.Dir(cfg.StoragePath+"/cover_art/"))).
			ServeHTTP(c.Response(), c.Request())
		return nil
	})

	// SPA catch-all — serves ui.UIBox; falls back to index.html
	spaFS, err := fs.Sub(ui.UIBox, "frontend/dist")
	if err != nil {
		panic(fmt.Sprintf("api: failed to create SPA sub-FS: %v", err))
	}
	e.GET("/*", spaHandler(spaFS))
}

// The paths the standalone pages load their scripts from.
const (
	dbErrorScriptPath = "/static/db-error.js"
	migrateScriptPath = "/static/migrate.js"
	setupScriptPath   = "/static/setup.js"
)

// serveScript serves the embedded JavaScript file name from box.
func serveScript(box fs.FS, name string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		f, err := box.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.Stream(http.StatusOK, "text/javascript; charset=utf-8", f)
	}
}

// spaHandler serves the built SPA in fsys, and its index.html for any path
// that is not a file in it.
func spaHandler(fsys fs.FS) echo.HandlerFunc {
	fileServer := http.FileServer(http.FS(fsys))
	return func(c *echo.Context) error {
		path := c.Request().URL.Path
		// Never serve the SPA shell for unmatched API routes — return a JSON
		// 404 instead. Otherwise a mistyped or trailing-slash API path (e.g.
		// "/api/jobs/" vs the registered "/api/jobs") silently returns
		// index.html with a 200, which clients then fail to parse as JSON.
		if strings.HasPrefix(path, "/api/") {
			return apierror.New(apierror.NotFound)
		}
		if _, err := fs.Stat(fsys, strings.TrimPrefix(path, "/")); err != nil {
			// File not found → serve index.html for SPA routing
			c.Request().URL.Path = "/"
		} else if strings.HasSuffix(path, ".webmanifest") {
			// Not in Go's MIME table: the file server would sniff text/plain.
			c.Response().Header().Set("Content-Type", "application/manifest+json")
		}
		fileServer.ServeHTTP(c.Response(), c.Request())
		return nil
	}
}
