// Package decision is the one owner of a user's Decision on an External game:
// Match, Skip and Unskip (ADR 0014). The state half of a Decision, the editions
// lock and what each Decision changes on the set, stays in internal/externalgame
// (ADR 0009); this module adds the Job glue around it. The sync handlers bind
// the request, call Module and answer its errors.
//
// Match and Skip find the active sync Jobs with an open item (pending: a sync
// never leaves an item waiting on the user, #2101) of the games the Decision
// changes: every edition of the
// given game, or with only-this-edition the game alone, whose own items are
// then the only ones that count (#1452). They act on every such Job, each in
// that Job's lifecycle transaction, which locks the Job row before the
// editions, as a sync worker does, so the two cannot deadlock. There the
// Decision is applied through externalgame, the changed games' open items are
// returned for the lifecycle to end (CompleteItems for Match, SkipItems for
// Skip) and their Diff rows are written. A Job that ended meanwhile is passed
// over; when no Job took the Decision, it is applied in a plain transaction
// and no item is touched. Each Job commits on its own: a Decision spans no
// single transaction across Jobs, so if two Jobs of one storefront were ever
// active at once, the later one's Diff may miss the 'added' row.
//
// Match refuses with ErrStillWorking while the given game's own item in one
// of those Jobs is pending: the sync is not done with it. It checks with a
// plain read before entering any Job, so a refusal leaves every Job as it was,
// and again under the lock in each. Skip has no such refusal: the item ends
// skipped and the lifecycle cancels the River job that owns it.
//
// The Diff rules: Match writes one 'added' row per Job when the Decision
// created the user game, carried by the first item written, even when the
// edition whose write created it has no open item in that Job. Skip writes
// the 'skipped' row only for the given game's own item, never for its
// editions'.
//
// Unskip touches no items and enters no Job: clearing a skip leaves nothing a
// sync is waiting on, and an unskipped game that is not matched is Unmatched
// until the user or the next sync matches it. It goes through this
// module only so the three Decisions share one entry point.
//
// A Decision starts no River job (ADR 0002). After commit, Match and Unskip
// queue the metadata fetch (igdbgame.QueueFetch) of the game they wrote, and
// the DLC check of the user's games matched to it that have Owned extras
// (dlcimport.QueueForMatch), neither of which is Job work. The IGDB title for a new games row is an input
// (externalgame.MatchRequest.IGDBTitle) the caller looks up first: the module
// never calls IGDB, so no lock is held while IGDB answers.
//
// The module returns sentinels, never HTTP errors: ErrStillWorking, and
// externalgame's ErrNotFound, ErrEditionsChanged and ErrOrphanActionRequired
// unchanged. It marks them with joblifecycle.Abort inside a lifecycle
// transaction, so a refusal is not logged as a failed transition.
//
// Settle, the match worker giving a confident match to the same-title games
// the sync left Unmatched (ADR 0008), stays outside the module. It is not a
// user's Decision: it runs inside a sync's own work, one savepoint per game
// and best effort, so it keeps using CompleteItems' Job transaction directly.
//
// guard_test.go fails on the module linking internal/api or
// internal/worker/tasks, and on non-test code outside this package and
// internal/externalgame calling externalgame.LockEditions or the lifecycle's
// SkipItems.
package decision
