// Package api is the HTTP layer: the Echo route handlers, one file and one
// Handler type per domain, wired together in router.go.
//
// New builds the Echo instance. Every response first gets the security headers,
// with no setting (security_headers.go); requests then pass the observability
// middleware and the request gates in order:
//
//  1. database unavailable or restore failed: everything goes to /db-error;
//  2. migrations pending: everything goes to /migrate, except /migrate and
//     /api/migrate themselves;
//  3. setup pending: everything goes to /setup, except /setup,
//     /api/auth/setup and /api/migrate;
//  4. maintenance mode during a restore (internal/middleware).
//
// /health, /metrics, /static/app.css and the help at /help/ pass every gate,
// and the brand icons every gate but the first; the script of each standalone page passes the gate
// that shows that page. An API request a gate stops gets a JSON state answer
// instead of a redirect. The tests in router_test.go pin what each gate lets
// through.
//
// A request's client address (c.RealIP, recorded on a session and counted by
// the login attempt limit) is the address its connection comes from, unless
// that is one of TRUSTED_PROXIES: then it is read from X-Forwarded-For
// (clientAddressExtractor). The server warns once when an unlisted peer sends
// a forwarding header.
//
// registerRoutes then mounts the route zones:
//
//   - migration zone (/migrate, /api/migrate): reachable whenever the database
//     is (gate 1 still applies).
//   - help (/help/): the guides this install was built with (docs.FS, ADR
//     0016), no auth, in every state, under its own Content-Security-Policy
//     that allows the pages' inline scripts by hash (help.go).
//   - setup zone (/api/auth/setup): no auth, for creating the first admin or
//     restoring a backup while no user exists.
//   - API zone: auth.AuthMiddleware where a route needs a user, plus
//     AdminMiddleware for the admin routes.
//   - cover upload links (/api/cover-uploads/:token): no auth middleware; the
//     signed token in the path is the sign-in, for one game and a few minutes
//     (cover_link.go), and the request log leaves it out.
//   - /api/mcp: a Bearer API key only (auth.APIKeyMiddleware, never the
//     session cookie), behind an Origin check (the Origin host must equal the
//     Host or be in CORS_ORIGINS). Not registered at all when MCP_ENABLED is
//     false.
//
// Handlers translate between HTTP and the modules that own the data and never
// own a rule themselves: a change to data another module owns is a call to
// that module (usergame errors map to statuses in httpError). A failed database
// read is answered with dbError, which logs a client that went away at Debug
// rather than as a database failure; a failed write with dbWriteError, which
// always logs at Error.
package api
