// Package humble is the Humble Bundle storefront, read through
// go-humblebundle, a client for the pages of Humble's site that hold a
// player's library.
//
// The sign-in is the ory_session_… cookie of Humble's login service, as its
// name=value pair. A stored sign-in of another form, such as one from before
// Humble moved its login, is a credentials failure without a call to Humble,
// as is a session Humble rejects.
//
// The library is the Purchased list and the page of every purchase with a
// DRM-free item, read whole before any of it is handed on: a request that
// fails fails the sync. Only games the user can download from Humble are
// imported, never ebooks, audio, video, or a game Humble gives only a key to
// another store for. A game is one contentId, with the platforms of every
// purchase it came with.
//
// The Vault of a Humble Choice membership is read too, from the library page.
// Its games are subscription games, named without the Vault's title suffix;
// one that was also bought is the owned game and no more. A Vault tab with no
// games fails the sync as a changed site: only a player without the tab has
// an empty Vault.
//
// go-humblebundle paces the requests and waits out a rate limit for a while;
// one it could not wait out fails the sync with
// storefrontadapter.ErrRateLimited, and an answer it cannot read, because
// Humble changed its site, with storefrontadapter.ErrSiteChanged.
package humble
