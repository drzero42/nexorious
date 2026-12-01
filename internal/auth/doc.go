// Package auth authenticates requests: a session cookie or a Bearer API key.
//
// AuthMiddleware tries the session cookie first, then the API key;
// APIKeyMiddleware accepts only the key and never reads the cookie, which is
// what keeps /api/mcp safe from a DNS-rebound page carrying the user's cookie.
// Both load the user (an inactive user is refused) and put its id, admin flag
// and the credential's scope on the context (UserIDFromContext,
// IsAdminFromContext, ScopeFromContext). AdminMiddleware follows them on admin
// routes. Sessions and keys are stored only as SHA-256 hashes (HashToken);
// passwords are bcrypt at BcryptCost.
//
// An API key is read- or write-scoped; a session is always write. A read-scoped
// key may only use non-mutating methods, with three exemptions listed in
// scope.go: POST routes that only read (readOnlyMutatingRoutes), routes whose
// handler checks the scope itself (selfScopedRoutes, /api/mcp) and a key
// revoking itself. A missing or unknown scope counts as read. TestScopeAllowsRequest
// and TestIsSelfRevoke pin the rule.
//
// The package queries with raw SQL (db.NewRaw), not Bun models, to keep auth
// isolated from the model layer.
package auth
