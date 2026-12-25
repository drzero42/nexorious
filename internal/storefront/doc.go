// Package storefront owns a user's Connection to a storefront: the stored
// sign-in in user_sync_configs.storefront_credentials (ADR 0010).
//
// The stored value is the interface between "connect" and "sync". This
// package defines it once per storefront and is the one place it is
// encrypted and decrypted. guard_test.go fails on a string literal naming the
// column in non-test code outside this package.
//
// The stored shapes:
//
//   - Steam, PlayStation Store, GOG, Humble Bundle, itch.io, the Microsoft
//     Store and the Nintendo eShop store a typed value
//     (SteamCredentials and friends). Connect stores it, and every reader
//     decodes it, through that one type, so a field connect starts storing
//     survives a sync's refresh. Unknown fields in older rows are ignored on
//     decode.
//   - Epic Games Store and Amazon Games store an opaque value the service
//     package owns: legendary's sign-in files and nile's user data. This
//     package stores and loads them unchanged. Which of legendary's files are
//     the sign-in is the Epic package's call (SplitSnapshot): user.json alone.
//
// legendary's per-game metadata cache is kept apart from the sign-in, in
// epic_metadata_cache (epic_metadata_cache.go), unencrypted, one row per file:
// it is public catalog data and on a large library tens of megabytes. This
// package is its only writer (guard_test.go). A sync loads it, and writes the
// files a run changed in statements of a bounded size; disconnecting removes
// it, reconnecting keeps it, and the admin reset removes every user's
// (DeleteAllEpicMetadataCaches). An Epic sign-in stored before #1722 holds
// legendary's whole directory: the first sync moves its metadata files into
// the cache, replacing rows of the same name, before legendary runs, and then
// stores the sign-in as user.json alone.
//
// The admin reset deletes every user's sync config row, and every Connection
// stored on it with it (DeleteAllSyncConfigs).
//
// Connections connects, reports and disconnects a Connection, reaching the
// storefronts through the service clients it is built with (Clients), so
// tests stand fakes in for the third parties. There is no common connect
// operation: each storefront's flow differs (a key and an id, a token, a
// cookie, an auth code, a two-step sign-in), so each gets its own, which
// validates its input and returns typed errors, never HTTP ones (ConnectSteam,
// ConnectPlayStationStore, ConnectGOG, ConnectHumbleBundle,
// ConnectEpicGamesStore, Amazon's StartAmazonGamesSignIn then
// ConnectAmazonGames, itch.io's StartItchIOSignIn then ConnectItchIO, and the
// Microsoft Store's StartMicrosoftStoreSignIn then ConnectMicrosoftStore, and
// the Nintendo eShop's StartNintendoEShopSignIn then ConnectNintendoEShop).
// What is the same for every storefront is shared:
// Status reports a Connection with its account's display name, decoded from
// the stored sign-in, and Disconnect removes it. CredentialsFlagged gives the
// credentials error from a sync config row already read, without a query, a
// decode or a log line, so the sync config routes report it for every
// storefront at the cost of their one query.
//
// The registry knows which storefronts this server cannot reach: Epic Games
// Store without legendary, Amazon Games without nile. Disabled reports it;
// Status then reports only whether a sign-in is stored, so it can be
// removed. A sync may start only for a storefront that is reachable and has a
// sign-in stored: CanSync checks that for the sync route, and Schedulable
// returns the scheduler's rows that pass it, read without their sign-ins. Two
// storefronts tear down more on disconnect, best effort:
// DisconnectEpicGamesStore removes the legendary files older versions left on
// disk, and DisconnectAmazonGames signs the removed sign-in's device out of
// Amazon in the background.
//
// Steam's Connection may hold a second, optional sign-in, the store sign-in
// (steam_store.go, #2081): the refresh token its Owned extras are read with.
// AddSteamStoreSignIn verifies it, requires the connected Steam account, and
// adds it; RemoveSteamStoreSignIn removes it alone; reconnecting the same
// account keeps it. A sync that finds it refused sets credentials_error like
// any refused sign-in, though its games were read, and SteamCredentials
// records that the error is about it, so Status can say which one to replace.
//
// Amazon's sign-in takes two requests. The values nile needs to finish it
// never reach the browser in the clear: they travel in the attempt id,
// encrypted with the server's key, marked as an Amazon sign-in attempt, bound
// to the user who started it and valid for 15 minutes, so a start and a
// finish may reach different servers.
//
// itch.io's sign-in takes two requests too: the PKCE verifier travels in the
// attempt id the same way, bound to the user and valid for 15 minutes, and
// starting calls nothing at itch.io. Its token never expires and is never
// refreshed, and disconnecting does not revoke it: every Nexorious connected
// to the same itch.io account holds the same token (ADR 0017).
//
// The Microsoft Store's sign-in has the user enter a code at Microsoft, with
// nothing to bring back: starting asks Microsoft for the code, the device
// code that goes with it travels in the attempt id the same way, and
// ConnectMicrosoftStore is called again and again, answering
// ErrMicrosoftStorePending until the code is entered. Microsoft replaces the
// refresh token on every use, so a sync stores the new one before it reads
// the library.
//
// The Nintendo eShop's sign-in takes two requests as itch.io's does: the
// PKCE verifier travels in the attempt id, and starting calls nothing at
// Nintendo. The user brings back the link of Nintendo's "Select this person"
// button, which holds the code. The session token lasts two years and is
// never replaced or revoked, and the Connection has no account name: the
// sign-in gives none without another request.
//
// Below that, Connections stores and loads the stored sign-in. Store also
// clears credentials_error, so a reconnect heals a sign-in a sync found
// expired. Load hands back the sign-in decrypted.
//
// The package also owns a Connection's health (health.go): whether a sync
// flagged its stored sign-in (credentials_error), whether the store is in an
// outage, and whether its scheduled syncs back off. Health is derived from
// the store's failed sync Jobs since its last successful fetch
// (last_fetched_at), with no state of its own. The sync worker records a
// fetch (RecordFetch) or a credentials failure (RecordCredentialsFailure)
// inside its own transaction, and asks whether an outage was already notified
// (OutageAlreadyNotified); the scheduler asks whether to back off (Backoff).
// The two rules differ on purpose: back-off counts credentials failures, the
// outage rule does not, since those send their own notice. A credentials
// failure is recognised by its Job's error code. guard_test.go fails on a
// string literal naming last_fetched_at, or credentials_error other than as
// the bare JSON key, in non-test code outside this package.
//
// A registry holds one definition per storefront, in the order the sync API
// lists them (Slugs). Through it, Connections.AdapterFactory builds a
// storefront's library adapter from a stored Connection.
// A missing, undecryptable or undecodable sign-in gives
// storefrontadapter.ErrCredentials. A sign-in the sync refreshed (GOG's and
// the Microsoft Store's refresh token, Epic's user.json, Amazon's user data)
// is saved only while the
// stored ciphertext is still the one the sync last read or wrote, in one
// UPDATE, so a reconnect or disconnect during the sync wins. That UPDATE, and
// the one that flags a credentials failure, compare a SHA-256 hash of the
// ciphertext that the database computes, so no query sends a stored
// ciphertext back. A credentials
// failure from the adapter is returned as a
// storefrontadapter.CredentialsErrorFor bound to that same ciphertext.
//
// A definition may also give the storefront store links: how to build a
// product-page URL from one (StoreURL) and how to build the resolver the
// store-link enrichment worker uses (Connections.StoreLinkResolverFactory).
// Steam, PlayStation Store, Epic and GOG have both; StoreLinkStorefronts
// lists them. itch.io and the Microsoft Store have a URL but no resolver:
// their store link is what their sync stores (itch.io's page URL, the Store's
// product id), so the enrichment never selects them. The PlayStation
// Store resolver signs in with the user's stored token; the others need no
// sign-in. The resolvers themselves live in
// internal/services/storelink. A PlayStation Store sync resolves a game's
// concept through the same resolver, once, when its Store link holds none
// (#2122): the concept is both its Store link and its Store ID.
// An Epic Games Store game with no store link gets a Store search link
// instead (Links): the store's search for the game's own title,
// since Epic's product mapping covers only part of its catalog.
//
// A definition may name the IGDB external game source of the storefront's
// Store IDs (IGDBSource), and mark them loose (LooseStoreIDs): the
// PlayStation Store's concepts, whose one game counts only for a game the
// store's names for the copy name (externalgame.RecordStoreIDLookup).
//
// The package imports the storefront service packages, storefrontadapter,
// storelink, crypto, models and externalgame (to read a game's stored Store
// link); it imports neither internal/api,
// internal/worker/tasks nor internal/joblifecycle (guard_test.go).
package storefront
