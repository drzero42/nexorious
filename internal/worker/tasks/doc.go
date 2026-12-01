// Package tasks holds the River workers that do a Job's work: storefront sync,
// import, export, metadata refresh and store-link refresh.
//
// Every Job kind is registered with internal/joblifecycle in
// RegisterLifecycleKinds (lifecycle.go): which River kinds run its dispatch
// and its items, how to build their args, its duplicate key (one active sync
// per user and storefront, one import per user and source, one metadata
// refresh in all) and which user its log lines name. A new kind is added
// there; TestJobKindLogLinesNameTheirUser checks the log scope of each.
//
// Workers never write jobs.status, job_items.status, dispatch_complete or
// river_job_id: they ask the module for a transition (StartDispatch, AddItems,
// MarkDispatched, EndItem, NextStage, AwaitReview), and a refused transition
// ends the River job cleanly. Library writes go through internal/usergame,
// and External game writes through internal/externalgame.
//
// The pipelines, by River kind:
//
//   - sync: dispatch_sync reads the library through the storefront Adapter
//     (built by internal/storefront) and adds an item per game; igdb_match
//     matches each to IGDB or takes a same-title decision; user_game_write
//     writes the library and its change rows with the item's completion.
//     Games still without metadata then get a metadata_fetch, which has no Job.
//   - import: import_item for a Nexorious import; import_match then
//     import_finalize for the other sources.
//   - export: export_json or export_csv, a dispatch with no items.
//   - metadata_refresh_dispatch / _item and store_link_refresh_dispatch / _item.
//
// PerItemJobKinds names the high fan-out kinds whose successful runs are
// logged at Debug.
package tasks
