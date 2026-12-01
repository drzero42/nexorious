// Package igdb is the client for IGDB, the game database every library entry
// is matched to and enriched from. It is the one way the server reaches IGDB:
// it authenticates with Twitch client credentials, refreshing the token on a
// 401, waits on the shared ratelimit.Limiter before every request and retries
// 429s with backoff.
//
// Without credentials the client is still built, but every call returns
// ErrIGDBNotConfigured; Status tells callers whether IGDB is usable, and
// IsAuthError tells rejected credentials from transient failures. A platform
// scoped search falls back to an unscoped one when it finds nothing, because
// IGDB's platform tags are incomplete.
package igdb
