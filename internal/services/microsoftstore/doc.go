// Package microsoftstore is the Microsoft Store (Xbox) storefront: the
// device-code sign-in, the Xbox token chain, the account's owned games from
// the Store's Collections service, their titles and platforms from the Store's
// public catalog, and the library Adapter. Nothing here is documented by
// Microsoft for consumers; what it rests on is recorded in
// docs/research/microsoft-store-library-sync.md.
//
// Signing in is the OAuth device-code flow as xbox.com's own public client:
// StartDeviceCode asks Microsoft for a code the user enters at
// microsoft.com/link, and PollDeviceCode trades the device code for tokens
// once they have (ErrAuthorizationPending until then). Only the refresh token
// is stored. The Adapter refreshes it before every fetch and hands the new
// one, which Microsoft replaces on every use, to onNewRefreshToken for
// storing. A refresh token Microsoft refuses is a credentials failure.
//
// The access token is traded for an Xbox user token and then one XSTS token
// per relying party: xboxlive.com for the account's id and gamertag
// (Account), mp.microsoft.com for the Store. No request is signed and no
// device token is used. An account with no Xbox profile is ErrNoXboxProfile.
//
// Owned products are read from Collections to the last page before anything
// is handed on: a list that cannot be read to its end is an
// IncompleteLibraryError, never a short library. Collections holds every kind
// of product, so the list is filtered here (classify): a subscription, a
// product that is neither a game nor an add-on (listedKinds; in-game currency
// is an UnmanagedConsumable), a revoked item and a trial are left out; a
// Games with Gold grant is a subscription Copy; anything else is owned. The
// catalog then gives each product its title and platforms, and drops demos.
// A product the catalog does not know is left out. Xbox reports no playtime
// to this path.
//
// A product whose catalog entry names the game it is an add-on of
// (addOnParent) is an Owned extra, whatever Collections labels it; the
// Adapter lists those of its last fetch (GetOwnedExtras), and IGDB decides in
// internal/dlcimport which of them are DLC. A product Collections labels a
// game whose parts (BundledSkus) are all add-ons is a DLC bundle: its parts
// are Owned extras and it is no game. An edition's add-on parts are Owned
// extras too. An Owned extra's parent is the catalog's, which can be another
// edition than the one the account owns; one whose parent the catalog does
// not know is left out, and one with no platforms of its own gets its
// parent's. The add-ons Collections labels as games that the catalog does
// not mark are handed on as games marked NotAGame by their name, for the sync
// to skip when IGDB has no match.
//
// The account's play history is read once a fetch (playHistory). It serves
// the Xbox 360 purchases below and gives each owned game the achievement
// counts of the played title whose Store product ids include the game's. A
// title without a total above 0 gives none, and a title whose achievement
// block cannot be read loses only its own counts. A product id two titles
// list gets the counts of the first.
//
// Collections does not list Xbox 360 games bought digitally, so they are
// added from two more answers: the account's play history names the Xbox 360
// games it has played that the Store carries, and xbox.com's own service says
// of each whether the account owns it (productActions.owned). A game played
// from a disc is not owned, and a purchase never played on the account is not
// found. Either answer failing fails the fetch, for the same reason a short
// Collections list does. An Xbox 360 game has the Xbox 360 as its only
// platform, though the catalog lists the consoles that can run it.
package microsoftstore
