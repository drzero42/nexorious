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
//
// The Web API key cannot list owned DLC, so the Adapter's Owned extras
// (GetOwnedExtras) come from the store, with an optional second sign-in, the
// store sign-in: the refresh token in the steamRefresh_steam cookie of
// login.steampowered.com. It is close to full access to the account, and is
// used only for this. Each list gets a store session from it in two requests
// (RenewStoreSession); the token is not replaced by that, and the session is
// not kept. The store's userdata then names every owned app, and the store's
// app records, which need no sign-in, give the title, the platforms and the
// base game of each app the library lacks. An app with a base game is an
// Owned extra of it, whatever its type: IGDB decides what is DLC. A dead
// session answers with empty lists, so a list with none of the library's games
// is a failure, as is any failed call; a refused store sign-in is
// storefrontadapter.ErrExtrasCredentials. The research behind it is
// docs/research/steam-library-sync.md.
package steam
