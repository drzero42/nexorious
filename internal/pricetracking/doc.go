// Package pricetracking owns price tracking of wishlisted games (GLOSSARY:
// Listing, Price target, Wanted Platforms, Price check): it is the only code that writes
// price_tracking_defaults, price_targets, price_target_sellers,
// price_listings, price_quotes, price_seller_outages,
// price_wanted_platforms, price_wanted_storefronts and price_tracking_switch,
// and the one place their rules live (ADR 0024).
//
// A game is tracked from Track until Stop, or until it leaves the Wishlist:
// internal/usergame calls LeaveWishlist when it acquires the game, and deleting
// the user game cascades. Track asks IGDB for the game's products and keeps
// them, so the chooser (Choices) never asks IGDB.
//
// A product is listed without asking the user when it is the only one IGDB
// names for a wanted Platform. At a Seller whose product IDs IGDB doesn't have
// (seller.Facts.IGDBSource is 0), or where IGDB answers that it knows none for
// the game, or isn't configured, and none is stored from earlier, it is the one
// the Seller's search finds with just the game's title, if it is sold in the
// user's deal region and no other product for a wanted Platform has a title that
// is or starts with the game's. Everything else the user chooses.
//
// Which products count for a game goes by whether it is DLC (dlc.go). Only a
// wishlisted DLC gets DLC products: those with just its title, or with what the
// user searched for. It is also offered the sets whose title starts so, but they
// are never listed without asking, nor keep a DLC product from being.
//
// The Platforms a game is wanted on (platforms.go) and the Storefronts it is
// wanted from (storefronts.go) can be chosen whether or not it is tracked; the
// two follow the same rules (wanted.go). Only products for a wanted Platform at
// a wanted Storefront are listed. Adding either to a tracked game looks for
// products again, IGDB's included, where no Listing is for it. FindStorefronts
// says which Storefronts have the game, for the user to choose from.
//
// The Sellers are in internal/pricetracking/seller. This package batches their
// lookups, gives each one the Client that holds its rate limit, and reuses a
// price another user's lookup fetched within the hour (quotes.go).
//
// A Storefront can have several Sellers: its own, and key sellers whose products
// redeem there. A game wanted from it is looked for at each of them, and one of
// them having it is enough for the Storefront to have it. LoadSellerNames has what
// the user knows them by (names.go).
//
// The admin's switches are in switch.go: one for all price tracking, and one, off
// until it is turned on, for the Sellers marked seller.Facts.OptIn.
//
// The rules of a Price target are in target.go: whether a Listing is on
// target, and when the user is told of it, once per sale. Check looks up one
// Seller's Listings of one user and leaves what the user is to be told on the
// Listings; TakeNotices hands it over, to be sent in the same transaction. The
// Job that calls them is in internal/worker/tasks (price_check.go), which finds
// who and what to check through schedule.go.
//
// What asks a Seller while the user waits on screen (Track, SetWantedPlatforms,
// SetWantedStorefronts, FindStorefronts, Choices, AddListings) gives up after sellerPatience; Check waits for as long
// as the rate limit takes.
//
// TrackUnattended is Track without that limit, for the Job that tracks a whole
// Wishlist (track_all.go in both packages). What it finds on target is told of by
// TakeStarted, not TakeNotices.
//
// What the Wishlist page shows of a game's prices is in wishlist.go: the best one
// (Summaries) and the filter on target (ApplyOnTarget), which is the rule of
// target.go in SQL.
//
// What a Nexorious export carries of price tracking is in saved.go: LoadSaved reads
// it, and Restore gives it to an imported game. The file's shape and the rules
// for its values are internal/importer's.
//
// It imports none of internal/joblifecycle, internal/worker/tasks,
// internal/api and internal/usergame (guard_test.go).
package pricetracking
