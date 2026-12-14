// Package auth authenticates requests: a session cookie or a Bearer API key.
//
// AuthMiddleware tries the session cookie first, then the API key;
// APIKeyMiddleware accepts only the key and never reads the cookie, which is
// what keeps /api/mcp safe from a DNS-rebound page carrying the user's cookie.
// Both refuse an inactive user and record the user and the credential's scope
// on the context for handlers to read. Sessions and keys are stored only as
// SHA-256 hashes; passwords are bcrypt at BcryptCost.
//
// The package also owns the password length rule: at least MinPasswordLen
// characters and at most MaxPasswordLen bytes, bcrypt's limit. Every path that
// sets a password checks it with CheckPasswordLen and maps the result to its
// own error code.
//
// It owns the username rule too: surrounding whitespace trimmed, then
// MinUsernameLen to MaxUsernameLen bytes. Every path that sets a username, and
// the availability check, checks it with CheckUsername and stores or looks up
// the trimmed name. Login is the exception: it matches the username exactly as
// sent.
//
// An API key is read- or write-scoped; a session is always write. A read-scoped
// key may only use non-mutating methods, except for the routes listed in
// scope.go (a POST that only reads, a route whose handler checks the scope
// itself, a key revoking itself). A missing or unknown scope counts as read.
// TestScopeAllowsRequest and TestIsSelfRevoke pin the rule.
//
// The package queries with raw SQL, not Bun models, to keep auth isolated
// from the model layer.
package auth
