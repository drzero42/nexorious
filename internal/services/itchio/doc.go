// Package itchio is the itch.io storefront: the OAuth sign-in through
// Nexorious's shared OAuth app, the account's username, and the library
// Adapter, all through itch.io's own client, github.com/itchio/go-itchio, on
// our traced http.Client.
//
// Signing in is the authorization code flow with PKCE and the out-of-band
// redirect (ADR 0017): AuthorizeURL is opened with a fresh code challenge
// (NewPKCE), itch.io shows the user a code, and ExchangeCode trades the pasted
// code and the verifier for a token. The token does not expire and has no
// refresh token; nothing here revokes it.
//
// The Adapter lists GET /profile/owned-keys, paged until a page comes back
// empty ("owned_keys": {}, an object). A user may hold several keys for one
// game: the game is listed once, by itch.io's game id. Only pages whose
// classification is game are listed. A game's platforms are the download
// platforms itch.io reports (Windows, macOS, Linux), plus Web browser for a
// game of type html; one with none gets the sync's default. Its store link is
// the page URL itch.io returns, kept only when it is an https itch.io address
// (PageURL). Any 403 from itch.io is a credentials failure: a revoked token
// and a missing scope both answer it. itch.io reports no playtime and no
// achievements.
package itchio
