// Package gog is the GOG storefront: the OAuth sign-in (ParseAuthCode and
// ExchangeCode on the code or redirect URL the user pastes back from GOG's
// login page), the paged library client and the library Adapter.
//
// Of GOG's tokens only the refresh token is stored (with the account name). The Adapter refreshes it before every
// fetch, keeps the new one, which GOG may rotate, for its next fetch and hands
// it to onNewTokens for storing; the access token is never persisted. GOG
// reports no playtime. It lists goodies collections as games, so a library
// entry whose name says it is not a game is marked NotAGame.
//
// A sync's Owned extras (the Adapter's GetOwnedExtras) are the account's owned
// DLC (docs/research/gog-owned-dlc.md). The owned product IDs come from
// embed.gog.com/user/data/games, and api.gog.com/products?ids= looks them up
// 50 at a time: a product's game_type says what it is, and a game's dlcs list
// its DLC. A DLC's parent is the owned game that lists it, never a pack. A DLC
// no owned game lists gets the game api.gog.com/v2/games/<id> says it
// requires, one call per such DLC, and is left out when GOG does not know that
// game. Any failed call fails the list.
package gog
