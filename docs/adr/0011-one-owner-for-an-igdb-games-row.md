# internal/igdbgame is the only code that writes an IGDB game's row

The `games` row of an IGDB game was written from five places: adding a game by hand (`internal/api`), both Import pipelines and the metadata refresh (`internal/worker/tasks`), the External game module's stub, and the scheduler's cleanup. The mapping from IGDB metadata to the row existed three times and had drifted: the platform columns were stored comma-joined by one copy and as JSON arrays by the others, `igdb_slug` was an empty string in two copies and NULL in the third, and each copy had its own rule for `cover_art_url`. Adding a game by hand overwrote an existing row, while an Import left it alone. The stub insert was written twice.

We decided that `internal/igdbgame` is the only non-test Go code that inserts, updates or deletes a `games` row (#1678). The API, Import, the metadata refresh, the External game module and the scheduler call it. It imports none of `internal/joblifecycle`, `internal/worker/tasks` or `internal/api`, so the dependencies point one way, as with `internal/usergame` (ADR 0004) and `internal/externalgame` (ADR 0009).

The module holds the row's rules in one place:

- The platform columns hold JSON arrays. Rows in the old comma-joined format are not migrated: the periodic metadata refresh rewrites them.
- `igdb_slug` is NULL when IGDB gives none.
- `cover_art_url` holds IGDB's remote URL until a download of the current cover succeeds, then its local path; it is NULL when IGDB has no cover.
- An insert never overwrites an existing row. Only the metadata write updates one.

## Considered options

- **One shared mapping function, with the writes left where they were.** Rejected: the drift was in the writes as much as the mapping (the slug, the cover, overwrite or not), and only an owner of the writes can enforce the rules.
- **Folding the row into `internal/externalgame`.** Rejected: a games row is the shared IGDB catalogue, referenced by user games and by External games alike, and adding a game by hand has no External game.

## Consequences

- Adding a game by hand whose row already has metadata leaves the row alone and returns it, without asking IGDB. A stub is filled in from IGDB.
- Adding a game by hand needs IGDB: when IGDB is not configured or the fetch fails, the request fails and writes nothing. Only an Import falls back to a stub, because only an Import has a title for it.
- Reads stay outside the module.
- **Guard tests in `internal/igdbgame`.** One scans the non-test Go sources outside the package for SQL literals and query-builder chains that write `games`, and fails on any; it shares its scanner with the External game guard (`repotest.WriteScanner`), and has the same known gaps (ADR 0009). Another fails if the module links `internal/joblifecycle`, `internal/worker/tasks` or `internal/api`.
- **Outside the guards by design:** test files (fixtures insert `games` rows directly), backup restore, SQL migrations, and foreign-key actions.
