// Package gog is the GOG storefront: the OAuth sign-in (BuildAuthURL, then
// ParseAuthCode and ExchangeCode on the code or redirect URL the user pastes
// back), the paged library client and the library Adapter.
//
// Of GOG's tokens only the refresh token is stored (with the account name). The Adapter refreshes it before every
// fetch and hands the new one, which GOG may rotate, to onNewTokens for
// storing; the access token is never persisted. GOG reports no playtime.
package gog
