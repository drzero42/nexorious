// Package nintendoeshop is the Nintendo eShop storefront: the Nintendo
// Account sign-in Nintendo's phone app uses, and the library Adapter, which
// reads the account's virtual game cards. Research and test results:
// docs/research/nintendo-eshop-library-sync.md.
//
// Signing in is OAuth with PKCE for client 5c38e31cd085304b. AuthorizeURL is
// opened with a fresh challenge (NewPKCE); the sign-in ends on a page whose
// "Select this person" button links to
// npf5c38e31cd085304b://auth#session_token_code=…, which a browser cannot
// open, so the user copies the link and pastes it. SessionTokenCode reads
// the code from it and ExchangeCode trades the code and the verifier for a
// session token. The session token lasts two years and is never replaced;
// nothing here revokes it.
//
// Each sync exchanges the session token for a 15-minute ID token and access
// token (a refused session token is storefrontadapter.ErrCredentials) and
// reads the cards with the getVgcs GraphQL query, the ID token as its idToken variable and
// the country from the ID token's country claim. The query needs the
// portal's API key in X-Nintendo-Savanna-Client-Id, shipped as a constant
// because the portal page is behind a bot manager. The card list answers
// error 5202 when Nintendo changes the key: ErrAPIKeyChanged, which wraps
// storefrontadapter.ErrSiteChanged.
//
// The visible and the hidden cards are read separately, so hiding a game
// never looks like removing it. Every card is read before any is handed to
// the sync. A game is owned when its card holds the game itself
// (hasReleasedApplication; a card with only add-on content is for a game
// owned on a cartridge) and is not borrowed from a family member
// (isLending, or an owner other than the user). It is one game per
// applicationId, named by the card in English, on nintendo-switch for an NX
// application and nintendo-switch-2 for an OUNCE one, or both. Where the
// game is installed never matters.
//
// Hours played come from the account's play history, read with the access
// token from the Nintendo Store app's API (app-api.znej.nintendo.com; client
// 5c38e31cd085304b is that app). An entry belongs to the owned game whose
// applicationId is its titleId; an entry with no owned game is ignored,
// since play history lists what was played, not what is owned. A game owned
// for one console gets all its entries' minutes, whichever console they were
// played on: its Copy is the version owned. A game owned for both gets its
// HAC (Switch) minutes on nintendo-switch and its BEE (Switch 2) minutes on
// nintendo-switch-2; an entry's console may also come as a display name. A
// play history that cannot be read fails the sync, and one whose answer, or
// an entry's console on a game owned for both, is not understood wraps
// storefrontadapter.ErrSiteChanged. No Switch 2 play history has been seen
// yet, so the consoles a sync sees are logged at debug level. Nintendo
// reports no achievements.
package nintendoeshop
