// Package steam is the Steam storefront: a Steam Web API client (custom URL
// lookup, player summary, owned games, store platforms per app, achievements)
// and the library Adapter, signed in with a user's Web API key and SteamID.
//
// GetLibrary streams the owned games in batches with total playtime in hours.
// A 429 from the store while fetching an app's platforms is retried until it
// succeeds or the context ends, so no game is dropped; achievement counts are
// best effort and never fail a sync. An owned-games answer whose count does
// not add up (as with a private profile) is ErrOwnedGamesUnavailable, an
// IncompleteLibraryError, so it is never taken as an empty library.
package steam
