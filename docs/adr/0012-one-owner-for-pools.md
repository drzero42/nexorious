# internal/pool is the only code that writes pools

The writes to `pools` and `pool_games` came from three places. The pools handlers in `internal/api` held the Queue and Candidate rules and the filter validation, and each checked a pool's ownership itself. An Import's ending effect in `internal/worker/tasks` inserted pools and members with its own SQL. `internal/usergame` deleted a game's memberships after a play-status write. The copies had drifted. An Import stored the file's filter without validating it, and gave the members it added to a pool the user already had the file's Queue positions, which could repeat positions already in that Queue. The status write removed a game from its pools whenever the **new** status was Finished, so changing Completed to Mastered also removed a Finished game the user had added to a pool on purpose.

We decided that `internal/pool` is the only non-test Go code that inserts, updates or deletes `pools` or `pool_games` rows (#1681). The pools API, the Import and `internal/usergame` call it. It imports none of `internal/joblifecycle`, `internal/worker/tasks` or `internal/api`, so the dependencies point one way, as with ADRs 0004, 0009 and 0011.

The module holds a pool's rules in one place:

- **Ownership.** Every operation on a pool checks that it is the user's, and answers "not found" when it is not.
- **Filter.** A saved filter is validated and stored in canonical form. An absent, null or empty filter is stored as NULL; an unknown key or a card with no facets is refused.
- **Members.** A game joins as a Candidate. Only setting the Queue gives positions: the listed games, which must all be members, become the Queue in order, and every other member is demoted to Candidate.
- **Finished.** A game leaves every pool when its play status **changes** from a non-Finished status to a Finished one. A Finished → Finished change, and writing the status the game already has, keep its memberships. A pool is the plan, and Replay is starting it: a user who adds a Completed game to a pool plans to play it again, and correcting Completed to Mastered must not throw that plan away. `internal/usergame` knows the old status, so it detects the change and calls the module inside its transaction. Adding a Finished game to a pool is allowed; Suggestions still leave Finished games out.
- **Import.** An Import's pools are applied additively, each pool in its own transaction. A pool is found by name or created. An existing pool's name, color and filter are never changed, and the members the Import adds to it join as Candidates, so the user's Queue keeps its positions. A pool the Import creates keeps the file's positions. A filter that fails validation is dropped with a warning: the pool is created with no filter and still gets its members.

## Considered options

- **Validating the Import's filter and leaving the writes where they were.** Rejected: the drift was in the Queue positions and the Finished rule as much as in the filter, and only an owner of the writes can keep the rules in one place.
- **Refusing an Import pool whose filter is invalid.** Rejected: the members are the user's curation and are worth more than the filter; dropping only the filter keeps them.
- **Keeping the Finished rule on the new status** ("a Finished game leaves every pool"). Rejected: it makes a Finished game in a pool impossible to keep, so planning a replay of a Completed game fails the first time its status is corrected.
- **Folding pools into `internal/usergame`.** Rejected: a pool is a plan over the library, not part of a user game, and most of its writes (create, rename, reorder, the Queue) touch no user game.

## Consequences

- **Reads stay outside the module:** a pool's detail, the list, a game's memberships, the suggestion query and the export.
- **Guard tests in `internal/pool`.** One scans the non-test Go sources outside the package for SQL literals and query-builder chains that write `pools` or `pool_games`, and fails on any; it shares its scanner with the External game guard (`repotest.WriteScanner`) and has the same known gaps (ADR 0009): a builder chain split across variables or run on a typed variable, a table named through a placeholder, and SQL built at run time. Another fails if the module links `internal/joblifecycle`, `internal/worker/tasks` or `internal/api`.
- **Outside the guards by design:** test files (fixtures insert pools and members directly), backup restore, SQL migrations, and foreign-key actions: deleting a pool, a user game or a user cascades to its memberships.
