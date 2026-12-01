// Package api is the HTTP layer: the Echo route handlers, one file and one
// Handler type per domain (games, user games, pools, tags, sync, import,
// export, jobs, backups, notifications, admin, auth, setup, MCP), wired
// together in router.go.
//
// New builds the Echo instance. Requests pass the observability middleware,
// then the request gates in order: database unavailable or restore failed
// (to /db-error), migrations pending (to /migrate), setup pending (to /setup),
// then maintenance mode during a restore (internal/middleware). Each gate lets
// through only its own pages, /health, /metrics and the static assets it
// needs; an API request it stops gets a JSON state answer instead of a
// redirect. registerRoutes then mounts the route zones: migration and setup
// routes, public auth, and the groups behind auth.AuthMiddleware (with
// AdminMiddleware for the admin routes). /api/mcp is behind APIKeyMiddleware
// and an Origin check, and is not registered when MCP is disabled.
//
// Echo v5 does not sort routes: register a static path before a parameterised
// one that would match it (GET /sync/steam/status before GET /sync/:id), or
// the parameterised route answers it.
//
// Handlers translate between HTTP and the modules that own the data and never
// own a rule themselves: a change to data another module owns is a call to
// that module (usergame errors map to statuses in httpError). A failed database
// read is answered with dbError, which logs a client that went away at Debug
// rather than as a database failure; a failed write with dbWriteError, which
// always logs at Error.
package api
