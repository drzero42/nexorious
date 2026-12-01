// Package igdb is the client for IGDB, the game database every library entry is
// matched to and enriched from. It authenticates with Twitch client
// credentials (AuthManager, refreshing the token on a 401), waits on a
// ratelimit.Limiter before every request and retries 429s with backoff.
//
// SearchGames finds match candidates (scoped to IGDB platform IDs when given,
// falling back to an unscoped search when that finds nothing); GetGameByID and
// FetchFullMetadata fetch a game, the latter with time to beat; and
// DownloadCoverArt stores a cover under the storage path. Without credentials
// the client is still built but every call returns ErrIGDBNotConfigured, and
// Status reports whether IGDB is usable (IsAuthError tells rejected
// credentials from transient failures).
package igdb
