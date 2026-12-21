// Package playstationstore is the PlayStation Store storefront: a client for
// Sony's APIs signed in with a user's NPSSO token, and the library Adapter.
//
// The purchased-titles GraphQL query is the library: ownership and
// subscription status come only from it, and play history only adds playtime
// to titles already owned. Trophy progress (earned of defined, every grade
// together) is asked per owned title and never fails a sync: a title it
// could not be read for is sent without counts, keeping the stored ones.
// GetOwnedExtras reads the account's Owned extras, its active add-on
// entitlements on PS4 and PS5, from the entitlements API; which of them are
// DLC is internal/dlcimport's to decide. ErrPSNGraphQLSchemaChanged means Sony's persisted
// query no longer answers and the code needs updating. ResolveConceptID maps
// a title to its store concept for store links.
package playstationstore
