# internal/decision owns a user's Decision on an External game

A user makes a Decision on an External game through Match, Skip or Unskip. The state half of it lived in `internal/externalgame`: the editions lock and what each Decision changes on the set ([ADR 0009](0009-one-owner-for-external-games.md)). The Job glue around it lived in the sync handlers, written out twice, once for Match and once for Skip: find the active Jobs with open items, enter each one's lifecycle transaction, lock the editions, apply the Decision, pick the changed games' open items, write the Diff rows, and fall back to a plain transaction when the Job had ended. The two copies had drifted. Match acted on the first Job it found and Skip on every Job. The handlers also turned module sentinels into HTTP errors inside the transaction.

We decided that `internal/decision` is the one owner of a Decision (#1822). Its `Module` exposes `Match`, `Skip` and `Unskip`. It finds the Jobs, enters each Job's lifecycle transaction (the Job row is locked before the editions) or a plain transaction, applies the Decision through `externalgame`, returns the items to end, writes the Diff rows, and queues the metadata fetch after commit. It returns sentinels and never HTTP errors. The handlers bind the request, call the module and translate its errors. Match and Skip now both act on every active Job with an open item of the changed games. Unskip touches no items and enters no Job; it goes through the module only so the three Decisions share one entry point.

`externalgame` still imports neither `internal/joblifecycle` nor `internal/jobdiff`. The new module sits above both and below the handlers. A Decision still starts no River job ([ADR 0002](0002-rematch-and-unskip-are-not-job-work.md)).

## Considered options

- **Move Settle into the module too.** Rejected. Settle (`IGDBMatchWorker.completeSameTitleReviews`) is not a user's Decision. It runs inside a sync's own work after a confident match, writes each same-title game in its own savepoint and is best effort: a game that cannot be written stays in review without failing the others. A Decision is all or nothing and answers the user with a refusal. Settle keeps calling `CompleteItems` directly.
- **One transaction across every Job.** Rejected. The lifecycle locks one Job per transaction, and at most one sync per storefront is active: a new sync, and a Retry that reopens an older one, are both refused while another is active ([ADR 0002](0002-rematch-and-unskip-are-not-job-work.md)). Several active Jobs with open items of one game come only from a race, so each Job commits on its own. If two syncs of one storefront were ever raced, the later Job's Diff might miss the `added` row; that is accepted.
- **Keep the glue in the handlers and fix the drift.** Rejected. The copies drifted once already, and the rules, which Jobs a Decision touches and which Diff rows it writes, could not be tested without HTTP.

## Consequences

- Match checks with a plain read before entering any Job that the game's own item is not pending, and checks again under the lock in each Job. Because each Job commits on its own, a refusal from a later Job would otherwise leave the Match made in the earlier ones.
- A guard test in `internal/decision` fails if the module links `internal/api` or `internal/worker/tasks`, or if non-test code outside the module and `internal/externalgame` calls `externalgame.LockEditions` or the lifecycle's `SkipItems`, or takes either as a value. `CompleteItems` stays open to Settle.
- The IGDB title for a new games row stays an input the handler looks up before calling, so the module never calls IGDB and holds no lock while IGDB answers.
