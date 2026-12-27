// Package epicgamesstore is the Epic Games Store storefront, driven through
// the legendary CLI as a subprocess (LEGENDARY_WORK_DIR; without it the
// client is not Configured).
//
// legendary keeps its sign-in in files. A sign-in and a sync each run
// legendary in a fresh private session directory that is removed afterwards,
// so credential files never outlive the operation. This package decides which
// of legendary's files are kept between operations (cache.go, SplitSnapshot):
// the sign-in (user.json), which the caller stores encrypted, and legendary's
// per-game metadata cache (metadata/), which the caller stores apart, since
// it is public catalog data and on a large library tens of megabytes. Every
// other file is dropped. A sign-in starts empty and returns the new sign-in; a
// sync restores the stored sign-in and cache, captures the session again,
// since legendary may refresh the sign-in, and hands back the sign-in and the
// cache files that changed (CacheChanges). A sync whose sign-in has no refresh
// token is a credentials failure, and such a sign-in captured by a sync is
// never stored, since storing it would lose the sign-in for good. The package
// has no database access.
//
// legendary fetches every game whose metadata it finds out of date in one
// burst that Epic rate-limits, and has no option to bound it. So a sync lists
// the library in runs of at most metadataBatchSize fetches, giving every
// other game placeholder metadata for the run (batch.go). Every run opens its
// connections anew, each with its DNS lookups, so the runs start
// defaultBatchInterval apart to stay under a home DNS server's query limit
// (#2180). A run that ends on a failed lookup fails the sync with
// storefrontadapter.ErrNameLookup. A placeholder lives
// only in the session directory: it is removed before the session is
// captured, and a capture it could not be removed from is never stored,
// neither its sign-in nor its cache. This
// relies on how legendary decides what to fetch; a run that fetches more than
// its batch logs a warning.
//
// The library leaves out the entries Epic's catalog categories mark as not a
// game: `software` (apps) and `digitalextras` (extras such as soundtracks),
// even beside `games`; their DLC is still read as Owned extras. An entry with
// no categories, such as one with placeholder metadata, is kept. Epic tags
// some extras only as games, so every entry kept is handed on marked NotAGame
// when its name says it is not a game (storefrontadapter.NotAGameByName), for
// the sync to skip when IGDB has no match for it.
//
// Epic keeps a player's achievements per namespace and answers for one
// namespace at a time, so after the library is listed a sync runs `legendary
// achievements` once per namespace with achievements, in a shuffled order
// (achievements.go), emitting each run's games as it finishes. Only the
// namespace's key in legendary's achievements.json says Epic answered. The
// runs have no time limit of their own: they end early, and the sync still
// succeeds, on a lasting rate limit, a run of failures or the sync's deadline
// drawing near, while a sign-in Epic refuses ends the sync as a credentials
// failure.
//
// A sync's Owned extras (the adapter's GetOwnedExtras) come from the same
// `legendary list --json` output as its games, never another run: legendary
// lists each game's DLC only nested in that game's "dlcs", so an extra's parent
// is the game it is nested under. The sync does not pass
// --include-non-installable, so unlock-only DLC is not imported: the flag
// would list games with nothing to install, fetch their metadata outside the
// batches that keep Epic from rate-limiting the sync (#1702), and still miss
// most unlock-only DLC, which legendary adds only to games that already list
// an installable one. A DLC of a game legendary does not list is dropped by
// legendary. When the library fetch did not complete, GetOwnedExtras returns
// an error, never a partial list.
//
// IGDB records an Epic game under its base-game offer, which legendary does
// not know, and an offer's items do not name the game's catalog item. So
// after the library is listed a sync asks Epic's catalog for each
// namespace's offers with the session's access token, and gives a game the
// namespace's one active base-game offer when the game is the namespace's one
// game in the library, otherwise the one whose title is the game's
// (store_ids.go). A beta, soundtrack or other season sharing a game's
// namespace so gets none. The lookups never fail the sync: a game they find
// no offer for keeps the one an earlier sync stored, or is matched by title.
//
// Every run reads a config file outside legendary's config directory, which
// turns its update check off. A sync may run for almost the whole sync
// dispatch timeout, so StaleSessionAge is longer than that.
package epicgamesstore
