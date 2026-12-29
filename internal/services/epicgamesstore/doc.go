// Package epicgamesstore is the Epic Games Store storefront, read through
// go-epicgames, a client for Epic's own services. It needs nothing installed
// and nothing configured.
//
// The sign-in is Epic's own (SignIn), which the caller stores encrypted. A
// connect exchanges an authorization code for one. A sync renews it when its
// access token is about to run out, or when Epic refuses the token early, and
// hands the renewed one to the caller to store before it goes on. A stored
// sign-in without a refresh token, or one Epic no longer renews, is a
// credentials failure. The package has no database access.
//
// The library is what the account can install on Windows, as Epic's launcher
// lists it, without Unreal Engine content (the namespace `ue`). The store's
// library list says what each of those is, in a handful of requests: its
// title, its categories, the game it belongs to when it is DLC, and how many
// achievements it has. Whatever that list leaves out, or all of it when the
// store fails, is asked of the catalog, a request per namespace, and a thing
// the catalog has no item for is left out. A sync that could not learn what
// every thing is fails, and never hands on a partial library.
//
// A thing with a main game is an Owned extra of that game (the adapter's
// GetOwnedExtras), and dropped when the game is not in the library. A mod is
// left out. The library also leaves out the entries Epic's catalog categories
// mark as not a game: `software` (apps) and `digitalextras` (extras such as
// soundtracks), even beside `games`; their DLC is still read as Owned extras.
// Epic tags some extras only as games, so every entry kept is handed on
// marked NotAGame when its name says it is not a game
// (storefrontadapter.NotAGameByName), for the sync to skip when IGDB has no
// match for it. When the library fetch did not complete, GetOwnedExtras
// returns an error, never a partial list.
//
// Epic keeps a player's achievements per namespace. A sync asks for the
// player's unlocked count in every namespace with a game that has
// achievements, some fifty namespaces a request. A game whose namespace Epic
// did not answer for, or has no record for, is handed on without counts, so
// it keeps those last stored. These requests never fail the sync.
//
// IGDB records an Epic game under its base-game offer, and an offer's items
// do not name the game's catalog item. So a sync asks Epic's catalog for each
// namespace's offers, and gives a game the namespace's one active base-game
// offer when the game is the namespace's one game in the library, otherwise
// the one whose title is the game's (store_ids.go). A beta, soundtrack or
// other season sharing a game's namespace so gets none. The lookups never
// fail the sync: a game they find no offer for keeps the one an earlier sync
// stored, or is matched by title.
//
// go-epicgames paces the requests and waits out a rate limit for a while; one
// it could not wait out fails the sync with storefrontadapter.ErrRateLimited
// when the library itself could not be read, and a failed name lookup there
// with storefrontadapter.ErrNameLookup.
package epicgamesstore
