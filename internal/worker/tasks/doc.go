// Package tasks holds the River workers that do a Job's work: storefront sync,
// import, export, metadata refresh, store-link refresh, Price check and Track all.
//
// Every Job kind is registered with internal/joblifecycle in
// RegisterLifecycleKinds (lifecycle.go): which River kinds run its dispatch
// and its items, how to build their args, its duplicate key (whether a second
// active Job of the kind is refused, and per what) and which user its log lines
// name. A new kind is added there; TestJobKindLogLinesNameTheirUser checks the
// log scope of each.
//
// A worker asks internal/joblifecycle for every Job and item transition, and a
// refused transition ends the River job cleanly. Library writes go through
// internal/usergame, and External game writes through internal/externalgame.
//
// The pipelines, by River kind:
//
//   - sync: dispatch_sync reads the library through the storefront Adapter
//     (built by internal/storefront) and adds an item per game; igdb_match
//     matches each to IGDB or takes a same-title decision; user_game_write
//     writes the library and its change rows with the item's completion.
//     Games still without metadata then get a metadata_fetch, which has no Job.
//   - import: import_match then import_finalize, for every Import source.
//     internal/importer reads each item's game and applies the per-field
//     rules. import_item only hands a job queued before the upgrade to
//     import_match.
//   - export: export_json or export_csv, a dispatch with no items.
//   - metadata_refresh_dispatch / _item and store_link_refresh_dispatch / _item.
//   - price check: price_check_item, one per Seller, with no dispatch. The rules
//     are internal/pricetracking's; the ending effects send what it has to tell.
//   - Track all: track_all_item, one per wishlisted game that isn't tracked, with no
//     dispatch. It ends with one notification of what is already on target.
//
// PerItemJobKinds names the high fan-out kinds whose successful runs are
// logged at Debug.
package tasks
