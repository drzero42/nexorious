# An External game stores its state

The storefront list and the review badge work out an External game's status from `is_skipped`, `resolved_igdb_id`, `library_written_at`, the game's newest job item and that item's Job, through precedence rules with special cases: a later library write overrides an old failed item, and an item in review in an older Job that a retry reopened still counts. There is no list of transitions to reason about, and the status can change when nothing happens to the game: Jobs are deleted 30 days after they end, and a game whose failed item goes with its Job shows as unmatched ([#2101](https://github.com/drzero42/nexorious/issues/2101)).

We decided that an External game stores its state: **Skipped**, **Failed**, **Matched** or **Unmatched**, in that order of precedence. The database generates it (`external_games.state`) from three columns: `is_skipped`, `failed_at` and `resolved_igdb_id`. `failed_at` is the only new fact; the other two already record the user's and the sync's decisions. `internal/externalgame` is the only writer of all three (its write guard covers the table), and its package doc lists the transitions.

The state and the Job state have separate owners, and neither writes the other's. `internal/joblifecycle` keeps owning Job and item status. A sync worker that ends an item asks the lifecycle for the transition and `internal/externalgame` for the game's write, in one transaction. An item can also fail without its worker, when recovery finds that its River job gave up, so a lifecycle kind may have its own write for every failed item (`Kind.ItemFailed`), and the sync kind's makes the item's game Failed.

Whether a sync is working on a game right now is a fact about work, not about the game, so it is not a state: it keeps coming from the game's item (pending in an active Job).

## Considered options

- **Keep working the status out from the items.** Rejected. It keeps the special cases, and it loses Failed once the Job is deleted.
- **A plain `state` column that every operation writes.** Rejected. Every Match, Skip, Unskip, precedent and search result would have to set it next to the columns it already writes, and a write that forgot would leave a state that disagrees with the game's match. A generated column cannot disagree with them.
- **Keeping an earlier version able to run on the upgraded database.** An earlier version scans `SELECT eg.*` into its model, and Bun refuses a column the model does not have, so any new column on `external_games` stops it. Keeping the state in a side table and a view would avoid that. Rejected: before 1.0 Nexorious promises no such stability, and the side table would make the state harder to read and to guard for good.

## Consequences

- A game's state no longer depends on its Job: a Failed game stays Failed after the Job is deleted, until a decision, a search result or a library write changes it.
- An earlier version cannot run on the upgraded database. The release notes say not to roll back after upgrading, and to restore the pre-migration backup instead.
- A new transition is a write in `internal/externalgame` and a row in its package doc's table, with a test.
