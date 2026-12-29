// Package pool is the only non-test Go code that inserts, updates or deletes
// `pools` and `pool_games` rows (ADR 0012). The pools API, an Import's ending
// effect, internal/usergame and the admin reset (DeleteForAllUsers) call its
// operations; reads (a pool's detail, the list, a game's memberships,
// suggestions) stay with their callers.
//
// The module holds the rules of a pool in one place:
//
//   - Ownership: every operation on a pool first checks that it belongs to
//     the user, and answers ErrNotFound when it does not.
//   - Filter: a saved filter is validated and stored in canonical form
//     (NormalizeFilter). An absent, null or empty filter is stored as NULL; an
//     unknown key, a card with no facets or an invalid achievement range
//     is a *FilterError.
//   - Members: a game joins a pool as a Candidate (no position). Only
//     SetQueue gives positions: the listed ids, which must all be members,
//     become the Queue in order and every other member is demoted to
//     Candidate. A Finished game may be added; a pool is the plan, and
//     playing a Finished game again is a plan like any other.
//   - Finished: a game leaves every pool when its play status changes from a
//     non-Finished status to a Finished one (LeaveAllPools). The caller,
//     internal/usergame, knows the old status and detects that transition;
//     a Finished → Finished change keeps the game where the user put it.
//   - Import: an Import's pools are applied additively (ApplyImport). A pool
//     is found by name or created; an existing pool's name, color and filter
//     are never changed and the members the Import adds to it join as
//     Candidates, so its Queue is not disturbed. A new pool keeps the file's
//     Queue positions. A filter that fails validation is dropped (the pool is
//     created with none) and a warning is logged.
//
// Operations that may run inside a caller's transaction take bun.IDB. The
// module imports neither internal/api, internal/worker/tasks nor
// internal/joblifecycle; guard_test.go enforces that and the write rule.
package pool
