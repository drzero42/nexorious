// Package playstationstore is the PlayStation Store storefront: a client for
// Sony's APIs signed in with a user's NPSSO token, and the library Adapter.
//
// The purchased-titles GraphQL query is the library: ownership and
// subscription status come only from it, and play history only adds playtime
// to titles already owned. The list has no type field, so two rules tell
// games from the extras and media apps in it (#2100): a PS5 title whose game
// entitlements all say isGame false is left out (best effort: when the
// PS5 entitlements cannot be read, none is), and a title whose name says it is
// not a game is handed on marked NotAGame, for the sync to skip when IGDB has
// no match. The same read of the game entitlements, on PS4 and PS5, gives
// each title the store's other names for the copy (#2131): the title name and
// the name of the product that granted it, sent in SourceMetadata, from the
// entitlement the purchased list names. Trophy progress (earned of defined, every grade
// together) is asked per owned title and never fails a sync: a title it
// could not be read for is sent without counts, keeping the stored ones.
// GetOwnedExtras reads the account's Owned extras, its active add-on
// entitlements on PS4 and PS5, from the entitlements API; which of them are
// DLC is internal/dlcimport's to decide. ErrPSNGraphQLSchemaChanged means Sony's persisted
// query no longer answers and the code needs updating. ResolveConceptID maps
// a title to its store concept for store links.
package playstationstore
