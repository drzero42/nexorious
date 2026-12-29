// Package jobdiff owns a Job's Diff: the record of what a Job did, what it
// wrote to the library and what it saw in the storefront (the changes table).
// It is the only non-test code that reads or writes that table; guard_test.go
// fails on SQL naming it elsewhere.
//
// A Diff lists each game once (ADR 0007). Each part of that rule is kept
// where it can be decided:
//
//   - Recording. A sync, a Match, a Skip and an import record what they did
//     through RecordLibraryWrite, RecordSkipped, RecordRemoved and
//     RecordImport. Each takes the caller's transaction, so a row commits with
//     the item's outcome.
//   - Removed is decided when it is written: RecordRemoved writes no row while
//     another game that counts as the same game (externalgame.SameGame) is
//     still available, so a game is listed as removed once, by the sync that
//     takes its last available edition away. Whether another edition is still
//     available is state at sweep time, gone when the Diff is read.
//   - Skipped is decided when it is written too: RecordSkipped writes no
//     second row for an edition (externalgame.SameEdition) of a game the Job
//     already lists as skipped. The table has no unique constraint, so two
//     editions recorded at the same moment can still both write a row; that
//     rare double line is accepted.
//   - Reading. Lines returns a Job's lines, for the jobs API and for the
//     sync.diff notification alike. Library rows (added, updated, status
//     changed, already in library) are merged per library entry, whatever the
//     Job's kind: an entry is listed in the first list that applies of added,
//     updated, status changed and already in library, under the library
//     entry's title, and a status change shows the highest old and the
//     highest new ownership of its rows. A row whose library entry was deleted
//     is its own line, under its own title. Removed and skipped rows are
//     listed as written.
//
// EntryTitles gives other readers the title Lines shows a library entry under,
// so an import's item list and its Diff name a game alike.
//
// DeleteOlderThan deletes the rows past the retention period; the scheduler's
// periodic clean-up calls it. Deleting a Job deletes its Diff through the
// foreign key.
//
// The package may import internal/externalgame, and internal/usergame for the
// results it records. It imports neither internal/joblifecycle,
// internal/worker/tasks nor internal/api.
package jobdiff
