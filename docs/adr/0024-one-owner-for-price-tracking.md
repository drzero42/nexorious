# internal/pricetracking is the only code that writes price tracking

A tracked game's Listings and Price target are changed from many sides: the API (starting, choosing products, changing the target), the Price check worker, a change of Deal region, an import, and acquiring or removing the game. Whether the user is notified depends on all of them, because a price they are looking at counts as notified. Rules kept at each caller would drift, as they did for pools (ADR 0012).

We decided that `internal/pricetracking` is the only non-test Go code that writes `price_tracking_defaults`, `price_targets`, `price_target_sellers`, `price_listings`, `price_quotes`, `price_seller_outages`, `price_wanted_platforms`, `price_wanted_storefronts` and `price_tracking_switch` (#2189). It imports none of `internal/usergame`, `internal/joblifecycle`, `internal/worker/tasks` or `internal/api`, so the dependencies point one way.

- **A game is tracked while it is on the Wishlist.** `internal/usergame` calls `LeaveWishlist` in the transaction that takes a game off the Wishlist; deleting the user game cascades.
- **The wanted Platforms and wanted Storefronts belong to the wishlisted game, not to its Price target**, since the user can choose them before tracking it, and they stay when tracking stops. Only a choice is stored; without one the game follows the user's default. A tracked game also keeps the Platforms and Storefronts it is tracked for, so a changed default leaves it alone.
- **Which Storefronts have a game is looked up when the user wants to choose**, not stored: a game can arrive at one later. Where a tracked game was found before isn't asked again.
- **Each product says which Platforms it is for**, and each Seller which it sells for. Only products for a wanted Platform are proposed or listed, and a Seller with none of them is not asked.
- **DLC products are only for DLC.** Each product says whether it is DLC. A game that IGDB doesn't type as DLC or Expansion is never offered one, even when IGDB names it, and can't be given one, so its DLC doesn't keep it from being followed without asking. A wishlisted DLC is offered the DLC products with exactly its title, since stores don't tell cosmetics from other DLC, and the sets whose title starts with it. It is followed without asking only on a DLC product, which a set beside it doesn't prevent. In a search the user types, their words take the place of the title. No game is offered a demo or soundtrack, which IGDB can name too. Listings from before the rule stay.
- **Sellers only report.** A Seller (`internal/pricetracking/seller`) answers with a product's state and price. The module computes the discount, decides whether the target is met, batches, limits and reuses. Adding a Seller changes none of that.
- **One notification per sale.** Each Listing keeps the lowest price the user was told of. It is told of again only for a lower one, until it goes off target. The first price in a Deal region, a price on screen and a target the user just changed count as told.
- **What to tell is stored on the Listing** until `TakeNotices` hands it over in the transaction that sends it. A Price check has one Job item per Seller and sends one notification, so no single item can send it; and a sale that ends before the notification goes out is dropped from it.
- **Track all tells of what it finds on target**, as the user doesn't see it. Those prices count as told, but the Listings carry a mark of their own until the Job completes, which a Price check in the meantime doesn't send. A cancelled one sends nothing.
- **Whether a Game is on target is decided twice**, in Go for what is shown and in SQL for the Wishlist's filter, which is paginated. One test holds the two together.
- **A Seller's outage is told of once per user**, and its end once. A Seller that didn't answer the user's last check has a row in `price_seller_outages`. An outage the user saw through a check they asked for counts as told.
- **A fetched price is reused for an hour** for other users in the same Deal region, since it is public. A user's own check is never answered with the price they already have.
- **The admin's switch keeps everything.** Off, the module has nothing to check, so no check starts, and the API refuses the rest. The Listings and Price targets stay for when it is on again. A second switch, off until the admin turns it on, does the same for Humble Bundle's Sellers alone (ADR 0023).

## Considered options

- **A row in the notifications' own tables instead of a mark on the Listing.** Rejected: it would have to be withdrawn when the sale ends or the user looks at the price, which only this module knows.
- **Asking IGDB for a game's products whenever the chooser opens.** Rejected: IGDB is asked when products are looked for, which is when tracking starts, when a tracked game is wanted on a Platform or from a Storefront it has no Listing for, and when the user chooses its Storefronts. The products are stored when it is tracked, so opening the chooser again costs no lookup.

## Consequences

- A Gone Listing is not looked up again. If a Seller withdraws a product and brings it back, the user has to add it again.
- **Guard tests in `internal/pricetracking`** scan the non-test Go sources outside the package for writes to its tables and check what it links, with the known gaps of ADR 0009. Outside the guards by design: test files, backup restore, SQL migrations and foreign-key actions.
