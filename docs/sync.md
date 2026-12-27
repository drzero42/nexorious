# Sync Process

This document is the source of truth for how Nexorious syncs a user's game library from an external storefront. It describes how the process **should** work. It is kept up to date as the process evolves and is intended for both humans and coding agents working on the sync system.

---

## Overview

Syncing imports a user's game library from an external storefront (Steam, PSN, GOG, Epic Games Store, Humble Bundle, Amazon Games, itch.io, the Microsoft Store, or the Nintendo eShop) into Nexorious. The process fetches the library, matches each game to an entry in the IGDB game database, and creates or updates the user's Nexorious library accordingly.

The sync pipeline is designed to be:

- **Consistent** — the same general process applies to all storefronts; per-storefront differences are isolated to adapter code
- **Resilient** — transient failures are retried automatically; anything the process cannot resolve on its own — whether from an API failure or an ambiguous match — is routed to the user without blocking the rest of the sync
- **Non-destructive** — ownership and playtime are never downgraded; existing data is only improved. The exceptions: a sync replaces a stored `owned` with the `subscription` its storefront reports ([ADR 0018](adr/0018-a-sync-may-lower-owned-to-subscription.md)), and a stored `owned` or `subscription` with the `no_longer_owned` it reports for a lapsed subscription title ([ADR 0020](adr/0020-a-sync-may-lower-to-no-longer-owned.md))

---

## Glossary

| Term | Meaning |
|---|---|
| **Storefront** | An external game store: Steam, PSN, GOG, Epic Games Store, Humble Bundle, Amazon Games, itch.io, the Microsoft Store (Xbox), or the Nintendo eShop |
| **ExternalGame** | A game record fetched from a storefront; persisted across sync runs |
| **ExternalGamePlatform** | A platform slug (e.g. `pc-windows`, `playstation-5`) that an ExternalGame is available on |
| **Job** | A sync run for one user and one storefront; tracks overall progress and status |
| **JobItem** | One game within a Job; tracks per-game matching progress |
| **IGDB** | The canonical game database used to identify and deduplicate games across storefronts |
| **Unmatched** | An ExternalGame's state when no sync could match it and the user has not matched or skipped it; it waits for the user without holding a Job |
| **Ownership rank** | A hierarchy that prevents ownership downgrades: `owned` > `borrowed` / `rented` > `subscription` > `no_longer_owned`. Its one exception: a sync lowers `owned` to `subscription` when its storefront reports a subscription |

---

## Data Model

The sync system reads and writes these core tables:

| Table | Role |
|---|---|
| `user_sync_configs` | Credentials, sync frequency, and last sync timestamp per user and storefront |
| `external_games` | One row per user + storefront + game; persists across sync runs. Which games are editions of each other is not stored (see [Editions](#editions)). `store_link` (nullable) holds the product-page identifier written by store-link enrichment; `source_metadata` (jsonb, nullable) captures per-source resolution inputs (e.g. Epic's namespace) at Stage 1. `failed_at` (nullable) is set when the game's sync item fails, and `state` is generated from `is_skipped`, `failed_at` and `resolved_igdb_id` |
| `external_game_platforms` | Platform slugs and per-platform playtime for each ExternalGame |
| `jobs` | One row per sync run; tracks status and lifecycle |
| `job_items` | One row per game per sync run; tracks matching progress |
| `changes` | Changelog entries written by Stage 1 and Stage 3; backs the Sync History UI |
| `games` | IGDB master catalogue; new rows are inserted when a match is found |
| `user_games` | The user's canonical library; one row per user + IGDB game |
| `user_game_platforms` | One row per user + game + platform + storefront combination |

### Key relationships

`user_games` holds one row per user per IGDB game, regardless of how many storefronts or platforms the game was found on. Each `user_game_platforms` row points back to the specific `external_games` row that created it via `external_game_id`. This means a single `user_games` row can have multiple `user_game_platforms` rows pointing to different `external_games` rows — which is expected and correct for storefronts that create multiple ExternalGame rows for the same game.

For example, PSN creates one ExternalGame row per title ID. The PS4 and PS5 versions of the same game are separate title IDs, so they produce separate ExternalGame rows and separate `user_game_platforms` rows — but both point to the same `user_games` row.

### Playtime

Playtime is stored at the `external_game_platforms` level (`hours_played`). Stage 1 writes the correct value to each platform row as part of the upsert; Stage 3 reads from there when writing to `user_game_platforms`. The total playtime for a game in the user's library is the sum of `hours_played` across all its `user_game_platforms` rows.

Not all storefronts provide playtime. When a storefront does not provide playtime, `hours_played` is 0 for all platform rows. Playtime is never decreased — a `user_game_platforms` row's `hours_played` is only updated when the incoming value is greater than the stored value.

### Sync Changes

`changes` records what happened to a user's library during each sync run. Each row captures one event:

| Column | Type | Notes |
|---|---|---|
| `id` | TEXT | Primary key |
| `job_id` | TEXT | The sync job that produced this change; FK to `jobs` |
| `user_id` | TEXT | FK to `users` |
| `external_game_id` | TEXT | FK to `external_games`; nullable (SET NULL on delete, e.g. a reset of the storefront's sync data) |
| `user_game_id` | TEXT | FK to `user_games`; set on `added`, `already_in_library` and `status_changed`; nullable (SET NULL on delete) |
| `change_type` | TEXT | `added`, `already_in_library`, `status_changed`, `removed` or `skipped` (`updated` is written by imports only) |
| `title` | TEXT | Game title at the time of the event; denormalised for display |
| `old_status` | TEXT | Previous ownership status; only set for `status_changed` |
| `new_status` | TEXT | New ownership status; only set for `status_changed` |
| `created_at` | TIMESTAMPTZ | When the event was recorded |

Writers:
- **Stage 1** writes a `skipped` entry for a skipped game, and the availability sweep a `removed` entry for a game whose last available edition left (see below)
- **Stage 3** writes an `added` entry when the write created the `user_games` row, a `status_changed` entry per platform whose ownership the merge changed (an upgrade, or `owned` lowered to `subscription`), and otherwise an `already_in_library` entry; a skipped game gets a `skipped` entry. A Match during an active sync, and the same-title settle, write the same rows for the items they complete; a Skip during a sync writes the game's `skipped` entry

`internal/jobdiff` is the only code that reads or writes these rows (`go doc ./internal/jobdiff`); every writer above records through it.

**A game is listed once** ([ADR 0007](adr/0007-a-game-is-counted-once.md), #1443), whatever editions it has. The two places that show these rows — the recent-activity lists of the sync page (`GET /api/jobs/recent`) and the `sync.diff` notification — read them through the same `jobdiff.Lines`:
- `added`, `updated`, `already_in_library` and `status_changed` are one row per edition (or per import item), and are grouped **when read**, by `user_game_id`, for every Job kind: one line per library entry, in the first list that applies of added, updated, status changed and already in library, under the library entry's title. A merged status change shows the highest old → the highest new ownership of its rows. A row whose `user_game_id` is NULL is its own line. The `sync.diff` added line lists the platforms of every edition the Job wrote to that library entry.
- `removed` and `skipped` are one row per game **when written**. The sweep writes `removed` only when no other game that counts as the same game is still available (`externalgame.SameGame`: an edition, or a same-title game when either has no decision), so a game is listed by the sync that takes its last available edition away. A `skipped` row is not written when the Job already has one for an edition of the game. The `sync.diff` removed line lists the platforms of every edition of the set.

Old entries are pruned by a periodic maintenance job (see Maintenance).

---

## Architecture

The sync pipeline has three stages. Each stage is implemented as a River worker job in the `tasks` package. The `DispatchSyncWorker` defines a standard adapter interface; each storefront implements that interface in its own `services/` package (`services/steam`, `services/playstationstore`, `services/gog`, `services/epicgamesstore`, `services/humble`). Storefront-specific knowledge — auth, API communication, credential lifecycle — never crosses into the workers.

```mermaid
flowchart TD
    A([Trigger: manual or scheduled]) --> B

    subgraph Stage1["Stage 1 — Fetch"]
        B[DispatchSyncWorker<br/>starts the dispatch] --> C
        C[Adapter fetches library<br/>in batches of ≤10] --> D
        D[Upsert external_games<br/>+ external_game_platforms] --> D2
        D2[Look up the batch's IGDB store IDs<br/>Steam, GOG, Microsoft Store, PlayStation Store, Epic, itch.io] --> E
        E[Add the batch's job items,<br/>each with a Stage 2 job] --> F{More batches?}
        F -->|yes| C
        F -->|no| G[Availability sweep:<br/>mark missing games is_available=false]
    end

    subgraph Stage2["Stage 2 — IGDB Match"]
        H{is_skipped?} -->|yes| L
        H -->|no| K{resolved_igdb_id set?}
        K -->|yes| L[Enqueue Stage 3]
        K -->|no| SID{Store ID names<br/>one IGDB game?}
        SID -->|yes| SIDM[Match it,<br/>then settle Unmatched editions]
        SIDM --> L
        SID -->|no| I{Same-title game<br/>with a decision?}
        I -->|yes| J[Take its match and skip]
        J --> L
        I -->|no| N[Search IGDB<br/>score candidates]
        N --> O{Clear winner<br/>score ≥ 0.85?}
        O -->|yes| P[Set resolved_igdb_id<br/>on external_game,<br/>then settle Unmatched editions]
        P --> L
        O -->|no, or retries exhausted| M([Item ends:<br/>game stays Unmatched])
    end

    subgraph Stage3["Stage 3 — User Game Write"]
        S3A{is_skipped?} -->|yes| S3D[Update<br/>external_game.updated_at]
        S3A -->|no| S3B[Upsert user_games]
        S3B --> S3C[Upsert user_game_platforms<br/>per platform<br/>with ownership rank guard]
        S3C --> S3D
    end

    subgraph UserAction["User Action"]
        M --> R{User decision}
        R -->|picks IGDB match| S[Match: set the match,<br/>write the library,<br/>complete the item]
        R -->|skips game| T[Set is_skipped=true<br/>mark item skipped]
    end

    E --> H
    L --> S3A
```

Every change to the status of a sync Job or job item goes through the Job lifecycle module (`internal/joblifecycle`); [docs/job-lifecycle.md](job-lifecycle.md) is its specification. This document describes what is particular to sync.

### DispatchSyncWorker responsibilities

The `DispatchSyncWorker` is the dispatch owner of its Job.

- Starting the dispatch through the module; it is refused, and exits, when the Job is no longer active or the dispatch is already done
- Calling the adapter's batch callback and iterating until the library is fully fetched
- Upserting `external_games` and `external_game_platforms` after each batch, only while the Job is active
- Adding each batch's job items, with their Stage 2 River jobs, through the module
- Running the sweeps at the end of the fetch phase
- Marking the dispatch done, with `last_synced_at`
- Failing the Job through the module on a credential error or any other failure

### Storefront adapter responsibilities

Each adapter lives in its own `services/` package and is responsible for:

- All authentication mechanics (token refresh, CLI state management, credential expiry detection)
- Signalling credential errors to the worker
- Yielding games in batches of ≤10 via a callback

### Adapter interface

The `tasks` package defines a concrete Go interface (`StorefrontAdapter`) that every storefront adapter must implement. Each `services/` package implements this interface; the `DispatchSyncWorker` depends only on the interface, never on a concrete adapter type.

The interface requires a `GetLibrary` method that accepts a context, a batch size, and a callback. The adapter calls the callback once per batch of ≤10 games, each represented by a `GameEntry` value with the following fields:

| Field | Type | Notes |
|---|---|---|
| `ExternalID` | string | Storefront-specific game identifier |
| `Title` | string | Game name as reported by the storefront |
| `PlaytimeHours` | int | Hours played; 0 means not provided by this storefront |
| `Platforms` | []string | Platform names in storefront-specific format; resolved to canonical slugs by the worker |
| `OwnershipStatus` | string | `owned`, `subscription`, etc.; `subscription` when the game is accessed via a subscription service |
| `SourceMetadata` | map[string]string | Optional per-source inputs captured at sync time: Epic sets `{"namespace": …}` for later store-link enrichment, and the PlayStation Store the copy's title name and product name for the store-ID lookup (#2131). Persisted to `external_games.source_metadata`; an entry without any keeps the stored ones. Never used to build the link directly |

An adapter whose storefront lists the user's Owned extras (the items bought for a game) also implements `storefrontadapter.ExtraLister`: `GetOwnedExtras` returns all of them, each with its own `ExternalID`, title, platforms, ownership and its parent game's `ParentExternalID` and `ParentTitle`, or an error. See [DLC import](#dlc-import).

---

## Stage 1 — Fetch

The `DispatchSyncWorker` runs once per sync job. It:

1. Starts the dispatch
2. Calls the storefront adapter which fetches the library and yields games in batches of ≤10
3. After each batch:
   - Writes each game in a short transaction that first takes a share lock on the Job row and stops the dispatch if the Job is no longer active (a Cancel, or a reset of the storefront's sync data). In it the External game module (`externalgame.Seen`) upserts the game into `external_games` (`updated_at = now()`, `is_available = true`) and its platform rows into `external_game_platforms`, and the dispatch writes a skipped game's `skipped` change. These writes are best effort: one that fails is logged and the game is written by the next sync
   - Accumulates each game's `external_id` into an in-memory set of fetched IDs
   - For a storefront whose IDs IGDB keeps store records of (Steam, GOG, Microsoft Store, the PlayStation Store, Epic Games Store and itch.io, `storefront.IGDBSource`) and with IGDB configured, looks up the batch's IGDB store IDs (`ExternalGameEntry.IGDBStoreID`, stored as `igdb_store_id`) in IGDB's store records (`external_games`) in one request, and stores on every game of the batch, decided or not, what they name (`externalgame.RecordStoreIDLookup`): one IGDB game, no game, or several distinct games (#2121). The PlayStation Store (#2122) is marked as a storefront whose Store IDs name products loosely (`storefront.LooseStoreIDs`): there an Episode a Store ID names counts as its parent game (the season), and the one game counts only for a game the store's own names for the copy name (#2131). A concept groups every edition of a game and IGDB pins it to one of them, so the names must tell that the copy is that one. A copy has three names: its library name (the game's title), and the title name and product name the adapter reads from the game entitlement the purchased list names and sends in `SourceMetadata` (`storefrontadapter.MetaTitleName`, `MetaProductName`). The game counts when any of the three equals its title after the title search's normalising (`matching.NormalizeTitle`): "YAKUZA 3" has the title name *Yakuza 3 Remastered*, and a "Control" granted by the product *CONTROL Ultimate Edition* is *Control: Ultimate Edition*. One name is enough, and a name that differs never rules the game out. The product name is left out when the title name has every word of it and more: the title is then an extra of that product ("WipEout™ Omega Collection Digital art book", granted by *WipEout™ Omega Collection*). Otherwise the game counts only as the same game spelt differently: IGDB lists it as an original, with no version parent and no parent game, and one of the names is close to its title (the title search's fuzzy score, `matching.FuzzyConfidence`, reaches its auto-resolve threshold, 0.85) and has no word the title lacks, a Roman numeral counting as its Arabic one ("Alan Wake 2" and *Alan Wake II*, "Galak-Z" and *Galak-Z: The Dimensional*). An edition only IGDB names does not count ("Farming Simulator 19" and *Farming Simulator 19: Premium Edition*, a version of the base game), nor does one only the store names ("Invisible, Inc. Console Edition" and *Invisible, Inc.*), an extra ("The Art of Horizon Zero Dawn" and *Horizon Zero Dawn*) or another product under the same concept ("Mafia III" and *Mafia: Trilogy*). When a platform's entitlements cannot be read, its games keep the names an earlier sync stored, and a new one has only its library name. Any other game of that Store ID gets no game and goes on to precedent and the title search. Steam's, GOG's, the Microsoft Store's, Epic's and itch.io's one game counts whatever its title. This comes before the batch's items are added, so a game's result is stored before its Stage 2 runs. A game the adapter brings without an ID (an Epic game whose catalog lookup failed) keeps its stored ID and result. A failed lookup is logged and leaves each game's stored result as it was; it fails neither the sync nor any item
   - Adds a job item for every game that is not skipped, with its Stage 2 River job, in one transaction through the module. A game the Job already has an item for gets none, so a dispatch that runs again gives no item a second River job. A skipped game gets no job item, only a `skipped` change. A new game gets no decision here, also when it is an edition of a skipped game: its item takes the skip in Stage 2 (see [Editions](#editions))
   - A database error while adding the items is returned to River, which runs the dispatch again; it does not fail the sync
4. After all batches complete, the sweeps run: platform rows not seen in this fetch are removed, and every `external_games` row for this user and storefront still marked available whose `external_id` was not fetched is marked `is_available = false` (neither sweep runs for Humble Bundle for now, see [Humble Bundle](#humble-bundle)). The writes to the two tables are the External game module's (`externalgame.PrunePlatforms`, `externalgame.MarkUnavailable`); the dispatch writes the `removed` row. Each game is one transaction (Job row share lock, then the game, then the `removed` row only when this run changed it), so a sweep that runs twice writes one row. The `removed` row is written only when no other game that counts as the same game is still available (see [Sync Changes](#sync-changes)): when two editions leave, the one swept last writes it; when one stays, nothing is written.
   The sweep is skipped when the fetch returned no games at all while at least one game is still marked available for this storefront. An empty reply is far more likely a privacy setting, an upstream glitch or a changed response shape than a library that really went to zero, so the job fails instead (`sync.failed`) and nothing is marked removed. If the library really is empty, reset the storefront's sync data or disconnect it.

5. Marks the dispatch done, with `last_synced_at` and the cleared credentials flag in the same transaction. The module then evaluates completion; an empty library completes here.

The dispatch checks its context as soon as the fetch returns, whatever the fetch returned: a fetch cut off by a shutdown or a Cancel can return with a partial library and no error, or with an error that is not the storefront's answer (an authentication error from a cancelled request). Such a dispatch records nothing; it is not failed, no sweep runs and it is not marked done.

If a credential error occurs, the Job is failed (its open items cancelled) and `credentials_error` is set in the same transaction. Any `external_games` rows already upserted in this run are kept.

The dispatch has a two-hour timeout. One that exceeds it is cancelled, uses an attempt and runs again; after its last attempt recovery fails the sync.

---

## Stage 2 — IGDB Match

One `IGDBMatchWorker` job runs per game. River handles retries with exponential backoff for transient IGDB API failures.

1. **Skipped?** If `is_skipped` is true, route directly to Stage 3 — no matching is ever performed for skipped games
2. **Already resolved?** If `resolved_igdb_id` is set from a previous sync run, route directly to Stage 3. On subsequent syncs, most games will take this path
3. **Store-ID match.** With IGDB configured, if the game's stored lookup result names one IGDB game, the game is matched to that game as IGDB records it, whatever its type (edition, port, remaster, remake, DLC, bundle, episode); no version is followed to its original (`externalgame.MatchByStoreID`, #2121). It comes before precedent, so a same-title game's decision is not taken. It routes to Stage 3, then settles the same-title games this sync left Unmatched and queues the DLC check, as a confident search does. On the PlayStation Store, a game the adapter marks as not a game (an art book, a soundtrack) is never matched by its Store ID, as its concept can name the game it comes with; it goes on to step 4, and the sync's own Skip can take it (#2122). A game whose result names no game or several, or has none, goes on to step 4
4. **Precedent.** If a same-title game (same user, storefront and title) has a decision, the game takes the match and the skip of the oldest such game and routes to Stage 3 without a search (see [Editions](#editions))
5. **Search IGDB** for the game title; score each candidate using fuzzy title matching
6. **Auto-resolve** if the best candidate scores ≥ 0.85 and has a clear margin (> 0.01) over the second-best: set `resolved_igdb_id` on the `external_game` and enqueue Stage 3, then settle the same-title games this sync left Unmatched (see [Editions](#editions)). A same-title game decided during the search wins over the search result
7. **The sync's own Skip** if IGDB answered without a clear winner and the adapter marked the title as not a game by its name (see [The sync's own Skip](#the-syncs-own-skip))
8. **Unmatched** if no clear winner is found, or if IGDB API calls fail after all River retries are exhausted: the item ends `completed` with the result `{"unmatched": true}`, and the game stays Unmatched for the user to match or skip, unless the game has a decision by then (a Match by the user, or a same-title game it can take a decision from). The sync does not wait for the user; the next sync searches again for an Unmatched game still in the storefront library

### The sync's own Skip

The PlayStation Store, Microsoft Store and Epic Games Store list some extras (art books, soundtracks, add-ons) and media apps as games. Their adapters mark a title whose name says so (`ExternalGameEntry.NotAGame`, from the one name list `storefrontadapter.NotAGameByName`), and the dispatch carries the mark on the job item's `source_metadata`. The mark is a guess, so it counts only when IGDB answered and gave no clear winner: the match worker then skips the game instead of sending it to review (#2100). With no IGDB, or IGDB failing, the game goes to review as any other.

The skip is the user's Skip of the game alone: `externalgame.AutoSkip` sets `is_skipped`, and in the same lifecycle transition the item ends `skipped` with the game's `skipped` change. It skips only a game with no decision, no same-title game with a decision (precedent) and no `skip_cleared`; otherwise it writes nothing and the game goes on to step 8. Nothing records that the sync made the skip. The user's Unskip sets `skip_cleared` on the games it unskips, so the sync never skips them again.

### Title matching

Before searching, titles are normalised (trademark symbols removed, diacritics folded, common suffixes like "GOTY" expanded, etc.). Candidates are scored using a weighted combination of fuzzy matching algorithms. The auto-resolve threshold is 0.85 with a tie-breaking margin of 0.01.

### Editions

Some storefronts give the platform releases of one game separate identifiers: PSN gives the PS4 and PS5 versions of a game distinct title IDs. Each arrives as its own `external_games` row. The **editions** of an External game are the External games of the same user and storefront that have the same title, the same match (`resolved_igdb_id`) and the same skip (`is_skipped`). Nothing stores this: two games are editions for as long as they agree, and stop being editions when they differ. Every edition has its own match, its own skip and its own job item. The key is defined once, in `internal/externalgame` (`SameEdition`, `EditionKey`), and the lock, the storefront list, the review badge, the ignored list, the sync status count and the lookup of a set's open items are all built from it ([ADR 0008](adr/0008-derived-editions.md)).

Four rules make editions behave as one game:

1. **Precedent (Stage 2).** A game without a decision (unmatched and not skipped) whose store ID names no single IGDB game takes the match and the skip of the oldest same-title game that has one (`created_at`, then id), and is not searched. A game whose store ID names one IGDB game is matched to it instead (Stage 2, step 3). The copy is made once; afterwards the game stands on its own. A same-title game on another storefront decides nothing, nor does one without a decision. The other game is read `FOR SHARE`, so a Match, Skip or Unskip in progress on it is waited for. Precedent applies whenever a game has no decision, not only when it is new, so an undecided game beside a decided one takes the decision at the next sync. A new edition of a skipped game gets a job item and takes the skip when its match worker runs; its item then ends `skipped` and nothing is written. If the Job fails or is cancelled in between, the game shows as its own unmatched entry until the next sync gives it the skip.
2. **Fan-out.** Match, Skip and Unskip act on every edition of the game they are given, through any edition's id, and lock the editions in id order (see [User Interactions](#user-interactions)). With `only_this_edition=true` they act on the given edition alone (see [One edition alone](#one-edition-alone)).
3. **One row.** The storefront list, the review badge, the ignored list and the sync status count show a set of editions as one entry (see [The storefront view](#the-storefront-view)).
4. **Settle (Stage 2).** Two editions are searched with different platform filters, so one can match with confidence while the other could not. When a search matches a game with confidence, or a game is matched by its store ID, its same-title games that this sync left Unmatched without a decision (their items in the Job have ended) take that match by precedent and are written to the library, with their `changes` rows, in the Job lifecycle module's transaction for the Job. A same-title game whose item is still `pending` takes the match by precedent when its own worker runs. Settle only gives a match: when the oldest decision of the title is a skip, the game is left Unmatched. Settle is best effort: it runs after the matched edition's transition has committed, and a failure is logged and leaves the games Unmatched.

Two undecided editions searched in the same sync are both left Unmatched if neither search is confident: one entry in the list, and one Match writes both.

**Locking a game's editions** (`externalgame.LockEditions`). The game's state is read without a lock, the set is locked `FOR UPDATE` in id order by that state, and the set's ids are read again in a new statement. The lock holds when the game is in the locked set and the second read gives exactly the locked ids; otherwise the try is rolled back (it runs in a savepoint) and repeated, up to three times, after which the request is answered with 409 and a message to try again. The second read catches a decision that committed in between, and an edition a match worker added by taking precedent from a locked game while the lock waited for it. Once the set is locked, no further edition can join by precedent. Two other ways into or out of a set are not closed and are accepted: the dispatch rewrites a game's title at every sync without this lock, and another Match can move a same-title game onto the same match; either is the same as that change arriving just after the decision.

Both item workers act only on an item whose recorded River job they are, so a late or duplicate River job, or one run again after its result committed, writes nothing.

---

## Stage 3 — User Game Write

One `UserGameWorker` job runs per game, handed on by Stage 2.

1. If `is_skipped` is true: record a `skipped` change and finish the item as `skipped`, in one transaction, and stop
2. In one transaction, after the module checked that this River job still owns the item, the **library write** (`externalgame.WriteToLibrary`, shared with Match and Unskip), the item's `changes` rows and the item's completion:
   - Lock the `external_games` row (`FOR UPDATE`) and read `resolved_igdb_id` and `is_skipped` again under the lock. A writer that loaded the game before a Match committed writes that Match, never the old one; a game skipped meanwhile is handled as in step 1
   - Ensure the `games` row, then `usergame.Acquire` (`ModeUpsert`) on every row in `external_game_platforms`: one `user_games` row per user + IGDB game ID, and one `user_game_platforms` row per `(user_game_id, platform, storefront)` with `external_game_id` set. On conflict the ownership rank guard applies (never downgrade ownership status, except `owned` to `subscription` and `owned` or `subscription` to `no_longer_owned`), and `hours_played` is updated only if the incoming value is greater
   - Set `external_games.updated_at` and clear `failed_at`
   - Write `added` (new user game), `status_changed` (ownership changed) or `already_in_library` to `changes`
   - A game with no match, no platform rows, or that `Acquire` refuses fails the item. A database error is returned to River, which retries; on the last attempt the item fails with it
3. After commit, if IGDB is configured and the `games` row has no description, an immediate metadata fetch is enqueued for that game. This ensures newly added games have cover art and full IGDB data within seconds rather than waiting for the next scheduled bulk refresh. The enqueue is fire-and-forget and non-fatal — the periodic bulk refresh (see [docs/maintenance.md](maintenance.md) § "Metadata refresh") remains the safety net.

Stage 2 never overwrites a decision: its writes of `resolved_igdb_id` (a store-ID match, `externalgame.MatchByStoreID`; a confident search result, `externalgame.AutoMatch`; a decision taken by precedent) apply only while the game has none, so a Match that commits during an IGDB search wins. An item ends with its game Unmatched only in a transaction that first tries to take precedent and then reads the game `FOR SHARE` (`externalgame.MatchUnderLock`) and finds it still unmatched; otherwise the item goes on to Stage 3.

### Play Status

`user_games.play_status` defaults to `'not_started'`. Sync infers an initial status from the incoming hours:

- If total `hours_played` across all `external_game_platforms` rows for the game is **> 0**, and the current `play_status` is `'not_started'` (either because the row is new, or because it was previously unplayed), sync sets `play_status = 'in_progress'`.
- If total hours = 0, the DB default (`'not_started'`) applies and nothing is changed.

Sync can only auto-promote `not_started → in_progress`. Any other status the user has explicitly set (e.g. `'completed'`, `'on_hold'`) is never touched by sync.

Manually added games that omit `play_status` default to `'not_started'` via the DB default. The sync worker applies the same inference when it later processes that game from a storefront.

### Ownership rank guard

Ownership statuses have a fixed rank. A stored status is never replaced by one of lower rank:

```
owned  >  borrowed / rented  >  subscription  >  no_longer_owned
```

With two exceptions, both for every storefront and only for a sync:

- A sync replaces a stored `owned` with `subscription` when its storefront reports the game as a subscription. A storefront cannot add a subscription copy of a game the account paid for, so a stored `owned` it reports as a subscription was imported wrongly, and the next sync corrects it. Why: [ADR 0018](adr/0018-a-sync-may-lower-owned-to-subscription.md).
- A sync replaces a stored `owned` or `subscription` with `no_longer_owned` when its storefront reports the game as `no_longer_owned`: a title the account lost when its subscription lapsed. The PlayStation Store reports a PS Plus title with `isActive: false` that way; a bought title stays `owned` when inactive (a pre-order), and a title without the field counts as active. Why: [ADR 0020](adr/0020-a-sync-may-lower-to-no-longer-owned.md).

When several of the storefront's titles of one game write the same Copy (a bought and a PS Plus title of one game on PS5), the Copy gets the highest-ranked ownership among the titles the storefront still lists, so the result does not depend on the order they are written in. No other status is lowered: a stored `borrowed` or `rented` stays, and a `no_longer_owned` is raised by rank as before, as when a lapsed subscription is renewed. An import or a game added by hand never lowers ownership.

### Manually added games

A user may add a game to their library by hand and associate it with a platform and storefront before that storefront has ever been synced. When Stage 3 later processes the same game from a sync run, it encounters an existing `user_game_platforms` row with a matching `(user_game_id, platform, storefront)` key. The behaviour is identical to any other conflict: the ownership rank guard applies and playtime is updated only if the incoming value is higher.

Additionally, a manually added row has no `external_game_id` because it was not produced by a sync. Stage 3 fills this in: `external_game_id` is always set (or updated) to the `external_games` row that produced the platform entry, so the association is linked to the storefront record from that point forward.

---

## DLC import

The DLC a storefront says the user owns is imported outside the three stages (`internal/dlcimport`, #2076). A storefront lists Owned extras, expansions and cosmetics alike; IGDB decides which are DLC.

1. **Fetch.** After the library fetch, the dispatch reads the adapter's Owned extras, if it lists them (`ExtraLister`), and replaces the stored list (`owned_extras`) with them. Their ids count as fetched, so the sweep marks an imported DLC no longer owned unavailable, as a game. A failed read never fails the sync: the stored list stays, and so do the imported DLC. It is logged, and when the storefront refused a sign-in only the extras are read with (Steam's store sign-in), it is a [credentials error](#credential-errors) too. With the dispatch done, one `dlc_import_check` River job is queued per parent game.
2. **Parent.** The check takes the parent's IGDB game from its External game when the user owns the game at the storefront: none while that game waits for a match or is skipped. Otherwise (a disc copy, a free game, another release's title ID) it searches IGDB by the parent's title and takes a confident match (`matching.Decide`).
3. **Match.** It lists the parent's DLC on IGDB (`ListDLC` with `enum.DLCGameTypes`) and matches each Owned extra against that list only (`matching.DecideDLC`, which compares what follows the parent's name when both titles start with it, and never matches titles with different numbers). An extra that matches none is left alone: never an External game, never Unmatched.
4. **Import.** A matched extra becomes its own External game keyed by its own id (`externalgame.Seen`), matched to the DLC unless the user decided it (`externalgame.MatchDLC`, which takes no same-title precedent), and is written to the library (`externalgame.WriteMatched`), then the DLC's metadata fetch is queued. A skipped one stays skipped. The imported DLC is not listed in the sync's Diff.

Besides the dispatch, the match worker queues the check of a game it has just matched (by search or precedent), and Match and Unskip queue the check of the user's games matched to the chosen IGDB game, so a parent matched after the dispatch still gets its DLC.

## Job Lifecycle

Sync Jobs and their job items follow [docs/job-lifecycle.md](job-lifecycle.md): its states, transitions, recovery, and what happens on a shutdown or restart. A sync interrupted by a shutdown resumes at the next startup. A sync never waits on the user: it completes once its items have ended, also when it left games Unmatched, so the storefront's next sync starts on schedule.

The sync kind's ending effects are `sync.completed` (or `sync.completed_with_errors`), `sync.diff`, `sync.needs_review` and the store-link refresh for the storefront when it completes; and `sync.failed` or `sync.auth_expired` when it fails. `sync.needs_review` is sent when the sync left at least one set of editions newly Unmatched: a game the sync left Unmatched, still Unmatched, that no earlier sync left Unmatched. Its count is of sets of editions, so a game that stays Unmatched across syncs is reported once. A failed item makes its game Failed, in the item's transition (the kind's `ItemFailed`). `sync.recovered` is not an ending effect: the dispatch sends it when it marks a successful fetch, in the same transaction that writes `last_synced_at` (see [Scheduled Sync](#scheduled-sync)).

---

## User Interactions

Match and Unskip are edits to one game and its editions, not sync work ([ADR 0002](adr/0002-rematch-and-unskip-are-not-job-work.md)). They write the library in the request's own transaction, using the same library write as Stage 3, and create no Job, no job item and no River job. They are complete when the request returns. Match, Skip and Unskip act on every edition of the game, through any edition's id (see [Editions](#editions)), unless they are asked to act on one edition alone (see [One edition alone](#one-edition-alone)); a missing game is 404, and a set that kept changing while it was being locked is 409.

### Matching or rematching a game

The user searches IGDB and picks a match, for an Unmatched game, or a matched game whose match is wrong. `HandleMatchExternalGame` first looks, without a lock, for an active Job in which the game or one of its editions has an open item, preferring the Job of the game's own item. If there is one, everything below runs in the Job lifecycle module's transaction for that Job, with the Job row locked first, as a sync worker does. Steps 1 and 3 to 5 are the External game module's (`externalgame.LockEditions` and `Match` on the locked set); the handler does steps 2 and 6. In one transaction:

1. Locks the game's editions, in id order.
2. Refuses with 409 `a sync is still working on this game` while the game's **own** item is `pending` in that Job: the sync has not finished with it.
3. Removes the platform links of every edition. Every user game this leaves with no links from outside the set is orphaned, except the user game of the new match: without `orphan_action` the request is refused with 409 `orphan_action required`; `keep` keeps them, `remove` deletes them.
4. Sets the match on every edition and clears `is_skipped` on them.
5. Writes each edition to the library. One with no platform rows is not written; the match is still recorded.
6. Completes, in that Job, every open item of the set (the game's own one has ended by step 2), cancelling their River jobs. For each it writes the `changes` rows the worker would have (`added` at most once, when a write created the user game). A worker of another edition that was running is refused before it writes.

Items in a Job that is not active are left alone, and a Match outside an active sync writes no `changes` rows. The immediate metadata fetch is queued after commit.

### One edition alone

`POST /api/sync/external-games/:id/match`, `POST /api/sync/ignored/:id` and `DELETE /api/sync/ignored/:id` take the query parameter `only_this_edition=true` (#1452). The decision then applies to the External game whose id is in the path and not to its editions. Without it, or with any other value, they act on the whole set. A decision on one edition makes it differ from the others in match or skip, so it is no longer one of them and gets its own entry; deciding it back to what they have makes it one of them again. Nothing is stored about either. This is how two different games with the same title on one storefront are taken apart, and how one platform's edition of a package is skipped.

For all three the whole set is still locked in id order, only the given game is changed, and on an entry of one edition the option changes nothing.

- **Match** completes only the game's own open item; the Job lookup is the Job in which that item is open. The 409 while that item is `pending` is unchanged. Two editions on the same platform and storefront share one library link (`user_game_platforms` is unique on user game, platform and storefront), held by one of them (`external_game_id`). So, in order: if the set is matched and not skipped and the leaving edition holds a link, the staying editions are first written to the library again; the library write updates an existing link row's `external_game_id`, so a staying edition on that platform and storefront takes the row over, with its dates and hours. A staying edition without platforms takes nothing. The rewrite writes no `changes` rows. Then the orphan rule applies to the library games the leaving edition still links to (a link a staying edition holds counts as a link from outside), and the leaving edition is unlinked, matched, unskipped and written.
- **Skip** sets the skip on the given game and skips only its own open items, in each active Job that holds one. Nothing is unlinked; a staying edition takes over a link it shares with the skipped one, as in a Match, so its entry keeps showing the library game. In a set that is already skipped there is no rewrite.
- **Unskip** clears the skip on the given game and, if it is matched, writes it to the library. It touches no items.

**Limits.** A game is kept apart only while it has a decision. A game without one takes the oldest same-title decision when its item next runs (see [Editions](#editions)). So when one edition is decided alone while another has no decision, the other stays Unmatched as its own entry, until the user decides it; if its item is worked instead (it is still `pending`, a failed item is retried, or a later sync), it takes the oldest same-title decision, which may be the one just made. An Unskip of one edition alone holds if the edition is matched; if it has no match it has no decision, and it takes the skip back at the next sync while a same-title game is still skipped. A new edition that appears later takes the decision of the oldest same-title game that has one; if that is an edition the user skipped alone, the new edition is skipped too.

An edition skipped alone keeps its own library links (another platform of the same package). If the staying edition is later rematched, the old library game still has that link, so no keep-or-remove question is asked and the game stays in the library with the skipped edition's platform; the user removes it there if it is not wanted. Playtime on a shared link is not taken apart: the row holds the larger of the two editions' hours, and sync never lowers playtime, so after one edition is rematched alone the staying library game keeps that number. The user corrects it by hand.

### Skipping a game

The user Skips a game. `is_skipped` is set to `true` on every edition, by the External game module (`Skip` on the locked set). When the game or an edition has an open item in an active Job, this runs in the Job lifecycle module's transaction for each such Job: those items become `skipped`, a River job working on one is cancelled, and the game's `skipped` change is written when its own item was skipped. Otherwise only the flags are set. On future syncs the dispatch creates no job item for a skipped game and records a `skipped` change instead. A new edition of a skipped game that appears later gets an item, which takes the skip in Stage 2 and ends `skipped` (see [Editions](#editions)).

**Skip the rest** (`POST /api/sync/ignored`, body `{"ids": [...]}`) skips each listed game and its editions as its own Skip, exactly as above: one game's failure neither stops nor undoes the others, and a repeated id or a second edition of one set changes nothing. It answers 200 with `not_skipped`, the games it could not skip, each with its `id` and an API error `code` (`not_found` for a game that is not the user's or no longer exists, `game_changed`, or `internal_error`). A request takes at most 200 ids, since each is its own transaction; more is refused whole with `too_many_games`. The SPA sends the ids of the Unmatched entries it showed, so a game that becomes Unmatched after the click is not skipped, in requests of 200 one after another; when one fails it sends no more, and the games of the requests before it stay skipped.

### Unskipping a game

The user removes the skip. In one transaction `HandleUnskipGame` locks the game's editions and the External game module (`Unskip` on the locked set) clears `is_skipped` on them, sets `skip_cleared` so [the sync's own Skip](#the-syncs-own-skip) leaves them alone, and, if they are matched, writes each to the library. Editions have one match by definition. Unmatched ones are not written: the set shows as **Unmatched**, where the user can match it; the next sync matches it if it is still in the storefront library. Unskip has no Job lookup and touches no items.

**Unskip all** (`DELETE /api/sync/ignored`, body `{"ids": [...]}`) unskips each listed game as its own Unskip, exactly as above, on the game's set: an edition skipped alone is a set of its own, so only it is unskipped. One game's failure neither stops nor undoes the others, and a repeated id changes nothing. It answers 200 with `not_unskipped`, in the shape and with the codes of Skip the rest's `not_skipped`, takes at most 200 ids and refuses more whole with `too_many_games`. The SPA sends the ids of the Skipped entries it showed, so a game skipped after the click is not unskipped, in requests of 200 one after another; when one fails it sends no more, and the games of the requests before it stay unskipped. Its confirmation counts the entries with a `resolved_igdb_id` as the games written to the library at once.

### Retrying failed games

"Retry all" on a storefront retries every Failed External game whose newest item is its failed one, each edition on its own. The items are retried through the module, per Job, newest Job first. An item whose Job cannot be retried is left as it is: a `failed` or `cancelled` Job is never reopened, and a `completed` one is not reopened while another sync of the storefront is active (including one this request has just reopened). The endpoint answers 204 either way.

### The storefront view

Each External game stores its state, which `internal/externalgame` owns (ADR 0019): **Matched**, **Unmatched**, **Skipped** or **Failed**, generated from `is_skipped`, `failed_at` and `resolved_igdb_id`. `internal/joblifecycle` keeps owning Job and item status; a sync worker that ends a game's item sets the game's state in the same transaction, and a cancelled or failed Job changes no game's state.

| From | Event | To |
|---|---|---|
| (new) | A sync records the game | Unmatched |
| Unmatched, Failed | A sync matches the game by its store ID, its search finds a confident match, or the game takes a same-title game's decision (precedent, settle) | Matched or Skipped |
| Unmatched, Failed | A sync's search cannot choose, or errors on its last attempt | Unmatched |
| Unmatched, Matched | The game's sync item fails: its library write fails, or its worker gives up | Failed |
| Failed | The game is written to the library | Matched |
| Unmatched, Failed, Matched | The user's Match or Rematch | Matched |
| Unmatched, Failed, Matched | Skip | Skipped |
| Skipped | Unskip | Matched if the game has a match, otherwise Unmatched |

The External Games list shows each game's stored state as its `sync_status`: `matched`, `unmatched`, `skipped` or `failed`. Two facts come from the game's **newest** item (`ORDER BY created_at DESC, id DESC`), since they are about work, not decisions:

- A game is hidden while its newest item is `pending` in an active Job: a sync worker still acts on it. No item is left open in an ended Job.
- `failed_job_item_id` is the newest item of a Failed game while that item failed and its Job is active or `completed`, so Retry can work; it is null otherwise.

The list has **one entry per set of editions**. Each entry has an `editions` array, one element per edition in id order, with its `id`, `external_id`, `platforms`, `store_url` and `is_available`: the ids a decision on one edition alone is sent to. Each edition has its own state; the entry shows as failed, or is hidden as in flight, when any edition does, and otherwise shows its representative's state. The entry is its representative: the oldest edition still in the storefront library, else the oldest. It is available when any edition is, and its platforms are those of all editions. `failed_job_item_id` is the newest item of the first retryable edition, only while the entry shows as failed; retrying it leaves a second failed edition showing as failed, and "Retry all" retries them all.

The orphan fields (`has_user_game`, `user_game_id`, `user_game_other_platform_count`) are per set, with the same definition as the rematch's orphan check: links of any edition, "other" meaning outside the set. The pending-review badge counts sync games per set of editions: a set counts when its entry is listed as Unmatched (its representative is Unmatched, no edition failed and none is in flight). `GET /api/sync/ignored` returns one row per skipped set, its representative by the same rule, and the sync status's `external_game_count` counts the sets with an available edition. Job progress and the `sync.completed_with_errors` count are numbers of Job items, one per edition; `sync.needs_review` counts sets of editions, as the list shows them; the sync change lists and the `sync.diff` notification show a game once (see [Sync Changes](#sync-changes)).

---

## Credential Errors

All storefronts expose credential problems through a unified `credentials_error` flag in their status response. Each storefront detects errors differently, but all surface them the same way to the worker:

| Storefront | Detection mechanism |
|---|---|
| **Steam** | Decryption failure of `storefront_credentials`, API key rejected by the Steam API, or the optional store sign-in refused or run out, which does not fail the sync |
| **PSN** | Authentication failure when exchanging the NPSSO token for an access token (token expires approximately every 2 months) |
| **GOG** | OAuth2 refresh token failure (refresh token expired or revoked) |
| **Epic** | Decryption failure of `storefront_credentials`, the stored sign-in's `user.json` has no refresh token, or Legendary CLI reports that Epic refused the stored sign-in |
| **Humble Bundle** | Decryption failure of `storefront_credentials`; a stored sign-in that is not an `ory_session_…` cookie (one stored before Humble's new site, a bare `_simpleauth_sess` value), refused without calling Humble; or Humble rejects the session: the library page or a purchase page answers with a redirect to the login page, or the library list answers `not_authenticated`. The session expires 90 days after sign-in and must be re-pasted |
| **Amazon Games** | Decryption failure of `storefront_credentials`, or nile reports Amazon refused the refresh token (a 4xx on token refresh) or finds no signed-in user |
| **itch.io** | Decryption failure of `storefront_credentials`, or any 403 from itch.io: a token the user revoked (`403 {"errors":["invalid key"]}`) and a missing scope both answer it |
| **Microsoft Store** | Decryption failure of `storefront_credentials`, or Microsoft refuses the refresh token (a 400 or 401 from the token endpoint): it was unused for 90 days, the user changed their password, or they removed the access |
| **Nintendo eShop** | Decryption failure of `storefront_credentials`, or Nintendo refuses the session token (a 400, 401 or 403 from the token endpoint) |

When a credential error occurs mid-sync, the job is marked `failed` and all pending job_items are cancelled.

Steam's store sign-in is the exception. Only the Owned extras are read with it, so when Steam refuses it the games are synced and the job completes, and the flag and the expiry notification are written as the dispatch is marked done, by the same rules as below. The stored Connection records that the error is about the store sign-in, so the connection status answers `store_sign_in: "refused"` and the card asks for that one, not the API key. Replacing or removing it clears the flag. While Steam cannot be asked, a refused store sign-in stays refused. A refusal of the other of the two sign-ins notifies even when the flag is already set.

The flag does not hold syncs back: a storefront with `credentials_error` is still synced by schedule, under the backoff in [Scheduled Sync](#scheduled-sync), and the user can still sync it by hand. A successful fetch clears the flag, unless Steam refused the store sign-in in it. Reconnecting is how the user normally fixes a credentials error, but it is not a precondition for syncing.

A credentials error belongs to the stored sign-in the sync read or last wrote. `credentials_error` is set, and the expiry notification sent, only when that sign-in is still stored, checked in the same `UPDATE` that sets the flag (by a SHA-256 hash of the stored ciphertext, which the database computes), so reconnecting while a sync runs never gets the new sign-in marked expired. This holds for every storefront, both for a failure while building the adapter (no stored sign-in, or one that does not decrypt) and for a failure during the fetch. The flag and its notification are saved in one transaction, so neither is left without the other, and both are written before the job is marked failed, so a page that refreshes the connection when it sees the job end already finds it. The other way round holds too: a GOG token, Epic sign-in or Amazon Games user data the sync refreshed is saved only while the stored sign-in is still the one the sync read or last wrote, so a reconnect is never overwritten by the older sign-in.

Credentials are stored encrypted at rest in `user_sync_configs.storefront_credentials`. Decryption happens in memory during Stage 1 only; plaintext is never persisted. On decryption failure, the encrypted bytes are left untouched in the database — they are never cleared.

---

## Store-Link Enrichment

The game details page renders each storefront a game is associated with as a deep-link to that game's product page on that store. The link target is resolved by a dedicated background worker, decoupled from the sync pipeline so sync never blocks on per-game store lookups.

### Storage & URL model

A single `external_games.store_link` column holds whatever a store needs to build its product URL — always the same column for every storefront, holding a slug or an ID depending on the store. A pure URL-builder in the API layer (`internal/api/store_url.go`, `buildStoreURL`) turns `(storefront, store_link)` into the product URL when serving the game details endpoint, reading only `store_link`. URL formats live in code, so a store changing its scheme is a code fix, not a re-sync. A storefront is rendered as a link iff the builder returns a URL; otherwise it stays a plain label.

| Storefront | `store_link` holds | URL |
|---|---|---|
| `steam` | appid | `https://store.steampowered.com/app/{store_link}/` |
| `gog` | product slug | `https://www.gog.com/game/{store_link}` |
| `epic-games-store` | product slug | `https://store.epicgames.com/en-US/p/{store_link}` |
| `playstation-store` | concept ID | `https://store.playstation.com/en-us/concept/{store_link}` |
| `humble-bundle` | — (always null) | no link |
| `amazon-games` | — (always null) | no link |
| `itch-io` | the game's page URL, set by the sync | `{store_link}`, when it is an `https` address on `itch.io` or a subdomain |
| `microsoft-store` | product id, set by the sync | `https://www.microsoft.com/store/productId/{store_link}`, when it is 12 letters and digits |
| `nintendo-eshop` | — (always null) | no link |

### Ownership: enrichment writes resolved links, itch.io's sync writes its own

`store_link` is written by the enrichment worker, through the External game module (`externalgame.SetStoreLink`), for the storefronts it resolves. The exceptions are itch.io and the Microsoft Store, and a PlayStation Store game whose sync resolved its concept as its Store ID (see [PSN](#psn)). itch.io's page URL comes with the library and cannot be built from the game id, and the Microsoft Store's product id is its link, so each adapter passes it on the entry (`ExternalGameEntry.StoreLink`) and the sync upsert (Stage 1) stores it. The upsert never clears a link: an entry without one keeps the stored link, so a re-sync can never null a resolved link. Neither has a resolver, so the enrichment never selects their rows, a forced run included. Sync's only contribution is capturing resolution *inputs*: the Epic adapter records its `namespace` into `external_games.source_metadata` (Epic's `productmapping` is keyed by namespace, which is not derivable from `external_id` alone). The other stores resolve from `external_id` directly.

### Workers

Modelled on the metadata-refresh pattern (a dispatch + item worker pair, in `internal/worker/tasks/store_link_refresh.go`):

- **`StoreLinkRefreshDispatchWorker`** selects the distinct `(user, storefront)` groups needing work from `external_games` (restricted to the resolvable storefronts), creates a `jobs` row plus **one `job_item` per group**, and enqueues a per-group item job. A scoped active-job guard prevents a duplicate pass for the same scope (a Steam sync finishing never blocks a GOG enrichment).
  - `Force = false` (incremental): only rows where `store_link IS NULL`.
  - `Force = true`: re-resolves every row from upstream (the "fix stale/broken links" pass).
- **`StoreLinkRefreshItemWorker`** resolves the rows for its one `(user, storefront)` group, amortising shared setup once per group (Epic's `productmapping` fetch; PSN authentication). Resolution is **best-effort**: a failed or empty lookup leaves `store_link` null and never fails the job. Per-storefront resolvers live in `internal/services/storelink` (Steam copies the appid; GOG hits the public `api.gog.com/products/{id}`; Epic looks up the captured namespace in `productmapping`; PSN resolves a concept ID via the catalog API using the user's NPSSO).

### Triggers

Enrichment is **event-driven, never periodic**:

- **Sync completion** — when a sync job completes, its ending effect queues a **scoped, incremental** dispatch (`Force = false`) for that job's storefront only. New/changed games get links shortly after their sync.
- **Admin maintenance** — `POST /api/games/store-links/refresh-job` (admin-only; the "Refresh store links" button on the maintenance page) enqueues a **global, forced** dispatch (`Force = true`) that re-resolves every resolvable row from upstream.

Storefront associations created outside sync (e.g. CSV import onto non-sync stores) have no resolver and render no link. Existing rows show no link until their storefront re-syncs (or an admin runs the manual refresh); there is no migration-time backfill.

---

## Scheduled Sync

A periodic worker checks `user_sync_configs` for all users where the sync frequency is not `manual` and the last sync was more than the configured interval ago (hourly / daily / weekly). For each, it creates a Job and enqueues a Stage 1 run — provided no active job already exists for that user and storefront. All six storefronts support scheduled sync.

A sync starts only for a storefront that can be synced: one this server can reach (Epic Games Store needs legendary, Amazon Games needs nile) with a sign-in stored. The scheduler skips any other and keeps its frequency, so its scheduled syncs resume once the tool is back or the storefront is connected again; a storefront that becomes disabled sends no notice, as disabled is a state of the server, shown on the sync pages. `POST /api/sync/:storefront` refuses the same storefronts without creating a Job: a disabled one with its connect route's error (`epic_not_configured`, `amazon_not_installed`, 503), checked first, and one with no stored sign-in with `storefront_not_connected` (409). A stored sign-in a sync flagged, or one that does not decrypt, is still synced (see [Credential Errors](#credential-errors)).

After a failed sync the next scheduled one waits: 15 minutes after the newest failure, doubled for each further failure since the last successful fetch (manual and credential failures count too), and never longer than the sync interval. A failed lookup of that history never holds a sync back.

Only the first failure since the last successful fetch sends `sync.failed`; later ones are logged and stay quiet, whatever their message, so one outage sends one notice. Credential failures are not counted for this, since they send their own notice (see [Credential errors](#credential-errors)) only on the change into the error state.

The first successful fetch after such an outage sends `sync.recovered`, so the user learns the outage is over. Both rules measure the outage from the store's last successful fetch, which Reset sync data leaves alone: a reset neither hides a new outage nor reports the end of one that was never notified. A store that failed only for its credentials sent no `sync.failed`, and either the user's reconnect or a sync the storefront accepts again ended it, so its recovery sends nothing.

---

## Maintenance

Maintenance tasks that support the sync system, such as sync history pruning, are documented in [docs/maintenance.md](maintenance.md). Interrupted sync work is recovered by the Job lifecycle module's recovery rule (see [docs/job-lifecycle.md](job-lifecycle.md#recovery)).

An admin can also trigger a global store-link refresh (re-resolving every storefront product link from upstream) from the maintenance page; see [Store-Link Enrichment](#store-link-enrichment).

---

## Storefront Adapters

All adapters implement the same interface. The differences below are the only places where storefront-specific knowledge lives.

### Steam

- **Auth:** API key + Steam ID; static credentials, no refresh needed. Optionally a store sign-in too, a refresh token that lasts about 200 days and is not replaced on use, for the Owned extras alone
- **Library fetch:** A single API call returns the full library. The adapter then makes one AppDetails API call per game to resolve platform availability, and chunks the enriched results into batches of ≤10 before yielding them via the callback. The batching is adapter-side; the Steam API itself is not paginated
- **Rate limiting:** A token bucket enforces a minimum delay between AppDetails calls. On a 429 response, the adapter backs off and retries. Rate limiting is handled consistently with the shared library's backoff interface
- **Platforms:** `pc-windows`, `mac`, `pc-linux` as reported by AppDetails; all supported platforms are recorded as separate `external_game_platforms` rows
- **Playtime:** Provided as a single total across all platforms. The adapter assigns this value to the `hours_played` of the highest-priority platform row in the order `pc-windows` → `mac` → `pc-linux`; all other platform rows for the same game receive 0
- **Achievements:** For games with playtime > 0 the adapter fetches per-game achievement stats and records `achievements_unlocked` and `achievements_total` on the `user_game_platforms` row; games with no playtime or no achievement schema leave both fields null
- **Store link:** `store_link` is the appid (the same value as `external_id`); enrichment copies it directly, no API call
- **Owned extras:** none without the store sign-in. With it, each sync gets a new store session (`POST login.steampowered.com/jwt/finalizelogin`, then the store's `login/settoken`), reads every owned app ID from the store's `dynamicstore/userdata/`, and asks `IStoreBrowseService/GetItems` (100 apps a call, no sign-in) about those the library fetch did not list. An extra is one with a `parent_appid`, its parent; an app the store has no record of is not. A list with none of the library's games is a failed read, since a dead session answers with an empty one. Research: [docs/research/steam-library-sync.md](research/steam-library-sync.md#rules-for-the-steam-owned-extras)

### PSN

- **Auth:** NPSSO token exchanged for an access token; token expiry is detected and surfaced as a credential error
- **Library fetch:** Paginated API; the adapter re-chunks pages into batches of ≤10 for the callback
- **Rate limiting:** No published hard limit; the adapter applies a conservative request delay between pages
- **Platforms:** Derived from the `category` field in the API response — `ps4_game` maps to `playstation-4`, `ps5_native_game` maps to `playstation-5`. PSN creates one ExternalGame row per title ID, so the PS4 and PS5 versions of the same game appear as two separate ExternalGame rows, each with their own platform and playtime
- **Playtime:** Provided per title ID as an ISO 8601 duration string, parsed to hours
- **Achievements:** trophy progress, read per owned title ID from the trophy API's title → trophy-list mapping (`GET /api/trophy/v1/users/me/titles/trophyTitles?npTitleIds=…`, at most 5 title IDs a request, Sony's limit). The unlocked count is the earned trophies of every grade added together, platinum included, and the total the defined ones; Sony's summary of a trophy list already counts its DLC groups. A title with several trophy lists (a collection) adds them up, and a list two title IDs share counts for each. A title with no trophy list, or none earned, gets no counts. A request naming a title ID Sony does not know fails as a whole with a 404 carrying Sony's error code 2240525, and is asked again one title at a time; any other 404 is a failed request. A failed request's titles keep their stored counts. The remaining titles are not asked after a 429, a 401 or 403, or 3 failed requests in a row, and a warning is logged. Trophies never fail the sync
- **Owned extras:** the account's active add-on entitlements, read from the entitlements API (`GET /api/entitlement/v2/users/me/internal/entitlements?fields=titleMeta,gameMeta,rewardMeta`, 500 a page by `offset`). An extra is an add-on content or licence package (`gameMeta.packageType` `PS4AC`/`PS4AL` for PS4, `PSAC`/`PSAL` for PS5); themes and avatars (`PS4MISC`), consumables such as a season pass (`PSCONS`), tracking records and games are not. Its parent is `titleMeta`; `rewardMeta.rewardServiceType` 2 marks one that came with PS Plus, a subscription. Research: [docs/research/playstation-store-library-sync.md](research/playstation-store-library-sync.md#add-ons)
- **Not games:** a PS5 title is left out when every `PSGD` entitlement with its title ID (`GET …/entitlements?fields=titleMeta,gameMeta,rewardMeta&gameMetaPackageType=PSGD`) says `isGame: false`, as a digital content viewer does; one without `isGame` is kept, and when the entitlements cannot be read none is left out. A title whose name says it is not a game (`storefrontadapter.NotAGameByName`) is marked `NotAGame` and skipped by the sync when IGDB has no match for it (see [The sync's own Skip](#the-syncs-own-skip)). Research: [docs/research/playstation-store-library-sync.md](research/playstation-store-library-sync.md#games-extras-and-apps)
- **Store link:** `store_link` is a store concept ID, resolved from the title ID via the catalog API (`GET /api/catalog/v2/titles/{titleId}/concepts`) using the user's NPSSO. Titles with no resolvable concept stay null
- **Store ID:** the game's concept, looked up under IGDB's source 36 ("Playstation Store US"); the External id stays the title ID, and one concept can be the Store ID of several of the user's games. Before the sync sees a batch, `internal/storefront` gives each game its concept (#2122): a game whose `store_link` already holds one reuses it, any other gets one catalog call through the store-link resolver, which sets its Store ID and its `store_link`, so the enrichment no longer needs to. A later sync neither resolves it again nor clears it. A concept that cannot be resolved (a catalog error, or none for the title) is logged and leaves the game without a Store ID for that sync: it goes to precedent and the title search, fails no item, and is tried again next sync. A concept names products loosely, so its one game counts only for a game the store's own names for the copy name: its library name, title name or product name (see [Stage 1](#stage-1--fetch))

### GOG

- **Auth:** OAuth2; the adapter refreshes the access token using the stored refresh token before each fetch and saves the new tokens back to `user_sync_configs`
- **Library fetch:** Paginated API; the adapter re-chunks pages into batches of ≤10
- **Rate limiting:** Conservative request delay between pages
- **Platforms:** Reported per entry; mapped to canonical slugs
- **Playtime:** Not provided by the GOG API; always 0
- **Store link:** `store_link` is the product slug; enrichment resolves it from the numeric product id via the public `GET https://api.gog.com/products/{id}` endpoint (no auth — separate from the OAuth library fetch)

### Epic Games Store

- **Prerequisites:** Requires the `LEGENDARY_WORK_DIR` environment variable to be set to a writable directory. If unset, Epic sync is disabled entirely — no sync starts, and the connection endpoint reports `disabled`, with a sign-in stored earlier still reported as `connected` so it can be removed
- **Auth:** Managed by the Legendary CLI. Each sign-in and sync runs in its own fresh directory under `LEGENDARY_WORK_DIR`, removed when it finishes (one left behind by a crash is removed at the next startup once it is over three hours old, longer than a sync may run). A sync restores the encrypted sign-in (`user.json`) from `user_sync_configs.storefront_credentials` and legendary's per-game metadata cache (`metadata/`) from the `epic_metadata_cache` table into it, runs the CLI, then stores the metadata files that were added, rewritten or removed, in statements of at most 25 files each, and re-encrypts `user.json` back to `storefront_credentials` — only if the stored sign-in is still the one the sync loaded, so a disconnect or reconnect during the sync wins, and only while the captured `user.json` still holds a refresh token. Legendary deletes that file when Epic refuses the sign-in, so a refused sign-in stays stored and the next sync asks Epic again. The cache is public catalog data, so it is not encrypted, and it is kept out of the sign-in because on a large library it runs to tens of megabytes. No other file legendary writes is kept: it refetches `assets.json` and rebuilds `entitlements.json` and `aliases.json` on every sync. A sign-in stored by an earlier version holds legendary's whole directory; the first sync after upgrading moves its metadata into the cache before legendary runs and stores `user.json` alone. The cache write does not depend on the stored sign-in: disconnecting removes the cache, reconnecting keeps it. Legendary is not run for a stored sign-in whose `user.json` has no refresh token
- **Library fetch:** `legendary list-installed --check-updates` fetches the asset list without fetching any game's metadata, then `legendary list --json` runs once per batch of at most 25 games whose metadata legendary would fetch (none yet, a changed build, or — from legendary 0.21 — no achievements data). The other games get placeholder metadata in the session directory for the run, and every game gets a placeholder sidecar when its own is out of date, since Nexorious does not use sidecars. Placeholders are removed before the session is captured, and a session they could not be removed from stores neither its sign-in nor its cache, even when the sync fails, so a first sync or the achievements backfill after upgrading legendary takes several runs and a later sync usually one. The runs start 7 s apart: each opens its own connections to Epic and looks up a host name for every one, about 70 DNS queries, and back to back they overwhelmed a resolver that allows 1000 queries a minute (#2180). The last run's output is the library. legendary lists a DLC only nested in its game's `dlcs` array, never as a game of its own. Each legendary run is given a config file outside its config directory that turns off legendary's update check, so a server that cannot reach `api.legendary.gl` does not wait on it in every run
- **Owned extras:** each entry of a game's `dlcs` in the same `legendary list --json` output, keyed by its own `app_name`, with that game as its parent; no other legendary run. `--include-non-installable` is not passed, so unlock-only DLC is not listed (why: `go doc ./internal/services/epicgamesstore`), and legendary drops a DLC whose game it does not list. When the library fetch did not complete, `GetOwnedExtras` returns an error, never a partial list. See [DLC import](#dlc-import)
- **Achievements:** from legendary 0.21, each library entry carries the game's `achievements.total_achievements`; Epic's null and 0 both mean the game has none, and it gets no counts. The player's unlocked count costs one `legendary achievements <app> --json` run per namespace (achievements belong to a namespace, which several games can share) that has a game with a total above 0 and achievement definitions; the run is given such a game, and every game in the namespace gets the unlocked count against its own total. A namespace is answered only when its key is in legendary's `achievements.json` after the run, whatever the exit code: a null record (Epic has none for the player) gives no counts, like an unplayed Steam game, and a record with 0 unlocked gives "0 of Y". The runs go in a shuffled order, with the same sidecar placeholders as the list runs. Games that need no run reach the library as soon as it is listed, the others as their run finishes, in batches of ≤10. A failed run's games keep their stored counts. The runs end early, and the remaining games are written without counts, on a rate limit that outlasts its retries, after 3 failed runs in a row, or 15 minutes before the sync dispatch would time out; the sync still succeeds. A sign-in Epic refuses during a run ends the sync as a credentials failure, and the games not yet written are not written. The sign-in and the changed cache files are stored after the library is listed and again after the last run; `achievements.json` is never stored
- **Rate limiting:** legendary fetches a run's metadata on 16 threads with no throttling, which the batches keep short. A run that Epic answers with a 429 is waited out (10 s, 30 s, 60 s) and retried, keeping what it fetched; after that, or after 8 retries in one sync (list and achievements runs together), a list run fails the sync with a reason saying Epic is rate-limiting, and an achievements run ends the achievements runs. A warning is logged when legendary fetches more games in a run than its batch
- **Failed DNS lookups:** a list run that ends because one of Epic's servers could not be looked up fails the sync, without a retry, with a reason that says so; legendary's output goes to the log only. What the sync fetched is kept, so the next one goes on from there. In an achievements run it is a failed run like any other
- **Platforms:** Epic does not expose per-game platform data; all entries are `pc-windows`
- **Playtime:** Not provided; always 0
- **Not games:** an entry whose `metadata.categories` include `software` (an app, such as the Humble App) or `digitalextras` (an extra such as an art book or a soundtrack, even when it is in `games` too) is left out of the library, though its `dlcs` are still Owned extras; `applications` is on every entry and marks nothing, and an entry with no categories, such as one with placeholder metadata, is kept. A title whose name says it is not a game (`storefrontadapter.NotAGameByName`) is marked `NotAGame` and skipped by the sync when IGDB has no match for it (see [The sync's own Skip](#the-syncs-own-skip)), since Epic tags some extras only as games. Research: [docs/research/epic-games-store-library-sync.md](research/epic-games-store-library-sync.md#games-extras-and-apps)
- **Store ID:** the ID IGDB records for an Epic game (its source 26) is the game's base-game offer, which legendary does not know. After the library is listed, the adapter asks Epic's catalog for the offers of each namespace (`GET https://catalog-public-service-prod06.ol.epicgames.com/catalog/api/shared/namespace/{namespace}/offers`, with the access token in the session's `user.json`), one request per namespace, before any game is written. Only active `BASE_GAME` offers count. A game that is the only game of the library in its namespace takes the namespace's offer when there is one; a game that shares its namespace (a beta, a soundtrack, another season), or whose namespace has several, takes the offer whose title is its own, ignoring case, and none when no one offer has it. The offer's items do not name the game's catalog item, so they cannot tie the two. A namespace Epic does not answer brings its games without a store ID, so each keeps the one an earlier sync stored, and one with none is matched by title; the lookups end, leaving the rest the same way, on a rate limit, a refused token, 3 failed lookups in a row, or 15 minutes before the sync dispatch would time out. None of these fails the sync (#2123).
- **Store link:** `store_link` is the product slug. The adapter captures each entry's `namespace` into `source_metadata` at Stage 1; enrichment looks that namespace up in the public `productmapping` dictionary (`GET https://store-content-ipv4.ak.epicgames.com/api/content/productmapping`, fetched once per group). Namespaces absent from the mapping stay null

### Humble Bundle

- **Auth:** The `ory_session_…` cookie of Humble's login service (`auth.humblebundle.com`), pasted by the user as `name=value` (programmatic login is gated by reCAPTCHA + 2FA, so server-side login is not viable). A pasted cookie header holding it among others is accepted; the pair is what is stored. It is verified on save with `GET https://auth.humblebundle.com/sessions/whoami` and stored encrypted; expiry is surfaced as a credential error and prompts a re-paste
- **Library fetch:** Humble's site has no public API; the adapter reads what the library page reads. It finds the id of the `filterUserLibrary` server action in the library page's scripts (the id changes when Humble deploys), lists the Purchased tab with it (`POST /home/library`, `Next-Action: <id>`, pages of 1000), then reads the detail page (`GET /home/library/<productEntitlementId>`, `RSC: 1`) of every purchase with a DRM-free item. The whole library is read before anything is written; any request that fails fails the sync. Requests carry a `nexorious` User-Agent, as Humble's Cloudflare refuses Go's default one
- **Changed site:** A missing action id, an unknown action id (`409`, `x-nextjs-action-not-found`), a list answer without `results`, or a detail page without `userLibraryItem` and without a login redirect fails the sync with `humble_site_changed`: Humble changed its site, and syncing works again once Nexorious is updated
- **DRM-free only:** Only games the user can download directly from Humble are imported. An item of type `download_drm_free` is a game iff its entitlement on the detail page has a download whose platform is in the whitelist `{windows, mac, linux, android}` with a non-empty `downloadStruct[0].url.web`, and its `contentId` is not in the not-a-game blocklist (the Uplay launcher, engine samples, asset packs and design documents, which nothing in Humble's data tells apart from a game). Ebooks, audio, video and items without downloads are excluded by absence of a game-platform download. **Third-party keys (`keys[]`) are never read**, so Steam-key-only titles are not imported
- **External ID:** The item's `contentId`, which is the old site's subproduct `machine_name`, so games synced before the move keep their External game. A game in several purchases is one entry with the union of their platforms
- **No sweep:** Humble is still moving order history to its new site, so a library can be partial. A Humble sync runs neither sweep: a game it did not see keeps its state, and a game it saw keeps the platforms only a purchase not yet moved lists (#1688 turns the sweep back on)
- **Rate limiting:** Conservative request delay (5 req/sec) between API calls
- **Platforms:** Mapped in-adapter — `windows`→`pc-windows`, `mac`→`mac`, `linux`→`pc-linux`, `android`→`android` (union across an entitlement's qualifying downloads). PC and Android editions are separate items (distinct `contentId`, shared or different title); the adapter emits both and the pipeline collapses them into one library entry with the union of platforms
- **Playtime:** Not provided by Humble; always 0
- **Store link:** none — there is no reliable public per-game store URL for the items ingested; `store_link` stays null and no link is rendered

### Amazon Games

- **Prerequisites:** The `nile` CLI (v1.2.0 or newer, from [imLinguin/nile](https://github.com/imLinguin/nile), the Amazon Games client Heroic uses) on the server's `PATH`. It is bundled in the container image. Without it Amazon sync is disabled: no sync starts, and the connection endpoint reports `disabled`
- **Auth:** Two steps. `POST /api/sync/amazon-games/connection/login` runs `nile auth --login --non-interactive`, which generates a device serial, client id and PKCE code verifier, and returns only the Amazon sign-in URL and an `attempt_id`: those three values, the user id and an expiry 15 minutes out, encrypted with the server's `DB_ENCRYPTION_KEY` (`crypto.Encrypter`), so nothing is kept server-side and any replica sharing the key can finish the sign-in, before or after a restart. The user signs in and pastes the amazon.com address they land on (or the bare `openid.oa2.authorization_code`) to `PUT /api/sync/amazon-games/connection`, which decrypts the attempt, checks it belongs to the caller and has not expired, runs `nile register` and stores nile's user data (device registration and tokens) encrypted in `storefront_credentials`. An attempt that does not decrypt, belongs to another user or has expired is a 409. Starting again does not cancel an earlier attempt; whichever finishes last is the stored sign-in
- **Disconnect:** `DELETE /api/sync/amazon-games/connection` removes the stored sign-in and returns, then runs `nile auth --logout` with the removed sign-in in a temporary `NILE_CONFIG_PATH` (20-second limit) to deregister that device from the Amazon account. The sign-out is best effort: a failure is logged at warn and the disconnect has still succeeded. Without nile on the server the connection endpoint still reports a stored sign-in (`connected` with `disabled`), so it can be removed
- **Library fetch:** For every nile call the adapter rebuilds nile's account files (`current_user.json` and the encrypted `<md5(user_id)>.enc`) in a fresh temporary `NILE_CONFIG_PATH`, runs `nile library sync --force`, reads `library.json`, and deletes the directory. nile reads every page of entitlements before it writes `library.json`, so the adapter delivers batches only once the whole library is read: a failure on any page fails the sync before Stage 1 sees anything, and nothing is marked removed. Each entitlement's Amazon product id is the `external_id`; duplicates are dropped; an entitlement with no title is sent as `Amazon product <id>` so it stays Unmatched
- **Token refresh:** nile refreshes an expired access token itself. The adapter persists the user data nile leaves behind before delivering any batch, even when the fetch then fails, and only onto the connection the sync loaded: if the user reconnected meanwhile, the new sign-in wins
- **Platforms:** All entries are `pc-windows`
- **Playtime:** Not provided; always 0
- **Matching:** Title-based. IGDB's store records for Amazon product ids (its source 23, "Amazon ADG") link to Luna, and it is not known whether a library's product ids are among them, so the storefront has no IGDB source. Research: [docs/research/amazon-games-library-sync.md](research/amazon-games-library-sync.md)
- **Store link:** none; `store_link` stays null

### itch.io

- **Auth:** Nexorious's shared OAuth app ([ADR 0017](adr/0017-one-shared-itch-io-oauth-app.md)): the authorization code flow with PKCE and the out-of-band redirect `urn:ietf:wg:oauth:2.0:oob`, scopes `profile:owned` and `profile:me`, and a client id that is a constant in the code (no secret, no setting). `POST /api/sync/itch-io/connection/login` makes a PKCE verifier and returns the `https://itch.io/user/oauth` URL for its challenge and an `attempt_id`: the verifier, the user id and an expiry 15 minutes out, encrypted with `DB_ENCRYPTION_KEY`, as for Amazon. It calls nothing at itch.io. The user approves, itch.io shows a code (single use, valid for 10 minutes), and the user pastes it to `PUT /api/sync/itch-io/connection` with the `attempt_id`, which exchanges it at `https://api.itch.io/oauth/token`, reads the username from `GET /profile`, and stores both encrypted. The token does not expire and there is no refresh token, so nothing is refreshed
- **Disconnect:** `DELETE /api/sync/itch-io/connection` deletes the stored token and does **not** revoke it at itch.io: itch.io issues one token per account per app, so every Nexorious connected to the same itch.io account holds the same token, and revoking it would disconnect them all. The card points the user to itch.io's API keys page to remove access
- **Client:** itch.io's own Go client, `github.com/itchio/go-itchio`, on the traced `http.Client`
- **Library fetch:** `GET https://api.itch.io/profile/owned-keys`, 500 a page, paged until a page comes back empty: `"owned_keys": {}`, an object, which is also the answer for an empty library. Each page is a batch. These are the games the itch.io library shows: purchases, gifts, and games claimed from a bundle or a 100%-off sale. Bundle games not yet claimed, free games downloaded without paying, and collections are not read
- **External ID:** itch.io's game id. A user can hold several keys for one game; it is one External game
- **Not games:** only entries whose `classification` is `game`; tools, comics, books, soundtracks and asset packs are left out
- **Platforms:** Windows → `pc-windows`, macOS → `mac`, Linux → `pc-linux`, from the download platforms itch.io reports; a game of `type` `html` also gets `web-browser`. One with neither gets the default, `pc-windows`
- **Playtime and achievements:** none; itch.io has neither
- **Store ID:** itch.io's game id, the External id, looked up under IGDB's source 30 ("Itchio"). Many itch.io games are not in IGDB: one whose Store ID names no game goes on to precedent and the title search, and can only be skipped when that finds nothing. Research: [docs/research/itchio-library-sync.md](research/itchio-library-sync.md#igdbs-itchio-records-2026-12-25)
- **Store link:** the game's page URL from the API (`https://<developer>.itch.io/<game>`), stored by the sync (see [Ownership](#ownership-enrichment-writes-resolved-links-itchios-sync-writes-its-own))

### Microsoft Store (Xbox)

Microsoft documents none of this for consumers. What it rests on, and what was measured on real accounts, is in [docs/research/microsoft-store-library-sync.md](research/microsoft-store-library-sync.md).

- **Auth:** the OAuth device-code flow as xbox.com's own public client (`1f907974-e22b-4810-a9de-d9647380c97e`, no secret), scope `XboxLive.signin offline_access`. `POST /api/sync/microsoft-store/connection/login` asks `login.microsoftonline.com/consumers/oauth2/v2.0/devicecode` for a code and returns it with Microsoft's sign-in address, the polling interval and an `attempt_id`: the device code, the user id and an expiry 15 minutes out, encrypted with `DB_ENCRYPTION_KEY`, as for Amazon. The user enters the code at Microsoft. The client polls `PUT /api/sync/microsoft-store/connection` with the `attempt_id`, which answers `202 {"pending": true}` until the code is entered, then trades the device code for tokens, reads the gamertag, and stores the refresh token and gamertag encrypted. An account with no Xbox profile is refused
- **Tokens:** every fetch refreshes first. Microsoft replaces the refresh token on each use, so the new one is stored before the library is read. A refresh token lasts 90 days unused. The access token is traded for an Xbox user token (`user.auth.xboxlive.com`), then for one XSTS token per relying party: `http://xboxlive.com` (the account's id and gamertag, and play history) and `http://mp.microsoft.com/` (the Store). No request is signed and no device token is used
- **Disconnect:** `DELETE /api/sync/microsoft-store/connection` deletes the stored token and does not revoke it at Microsoft
- **Library fetch:** `POST https://collections.mp.microsoft.com/v7.0/collections/query`, 100 a page, paged by `continuationToken` to the end before anything is stored; a list that cannot be read to its end fails the sync. Left out: subscriptions (product ids starting `CFQ7TTC0`), products that are not games, items that are not `Active`, and trials. An item with `licensingRequired: true` is a Games with Gold grant and is stored with ownership `subscription`; anything else is `owned`. Game Pass games are not in the list
- **Xbox 360 purchases:** Collections does not list them. Play history (`titlehub.xboxlive.com`, `titlehistory/decoration/detail,achievement`, one request a sync, shared with achievements) names the games played on an Xbox 360 that the Store carries, and xbox.com's own service (`emerald.xboxservices.com/xboxcomfd/productActions/{id}`, one request a game, with an `MS-CV` header) says of each whether the account owns it: it offers `Install` and neither `BuyToOwn` nor `NotSoldSeparately`. A game played from a disc is not owned and is left out; a purchase never played on the account is not found. Either service failing fails the sync, so a missing answer is never taken for games the account no longer has
- **Titles and platforms:** the Store's public catalog, `GET https://displaycatalog.mp.microsoft.com/v7.0/products`, 20 products a request, market `US`, language `en-US`. Each catalog batch is a batch. Demos are left out. An add-on Collections labels as a game is marked `NotAGame` by its title (add-on, DLC, soundtrack, season pass and the like) and skipped by the sync when IGDB has no match for it (see [The sync's own Skip](#the-syncs-own-skip)). A product the catalog does not know is left out and counted in a warning
- **External ID:** the Store product id
- **Platforms:** a Windows package or the Play Anywhere mark → `pc-windows`; `XboxConsoleGenCompatible` `ConsoleGen8` → `xbox-one`, `ConsoleGen9` → `xbox-series`; a console package with no generation named → `xbox-one`. A bundle with no packages of its own gets the platforms of the products in it. An Xbox 360 game (package family name starting `Xbox360BackwardCompatibil.`) gets `xbox-360` alone
- **Playtime:** none
- **Achievements:** from the same play history request. A played title's `achievement.currentAchievements` of `totalAchievements` goes to every owned game whose product id (upper-cased) is among the title's `detail.availabilities`, for every device, not only the Xbox 360; a product id two titles list gets the counts of the first. A total of 0 or none, an unlocked count outside 0 to the total, a game not in play history, or an `achievement` block that cannot be read gives no counts, and the stored ones stay. The block is decoded per title, so it never fails the read
- **Matching:** Title-based
- **Store link:** the product id, stored by the sync, as for itch.io; there is no resolver

### Nintendo eShop

Nintendo documents none of this. What it rests on, and what was tested with a real account, is in [docs/research/nintendo-eshop-library-sync.md](research/nintendo-eshop-library-sync.md).

- **Auth:** OAuth with PKCE as Nintendo's own phone app for Nintendo Accounts (client `5c38e31cd085304b`, no secret), `response_type=session_token_code`. `POST /api/sync/nintendo-eshop/connection/login` returns Nintendo's sign-in address and an `attempt_id`: the PKCE verifier, the user id and an expiry 15 minutes out, encrypted with `DB_ENCRYPTION_KEY`, as for itch.io; it calls nothing at Nintendo. The sign-in ends on a page whose **Select this person** button links to `npf5c38e31cd085304b://auth#session_token_code=…`, which a browser cannot open, so the user copies the link and pastes it, or the Browser helper takes the link of the button the user clicks. `PUT /api/sync/nintendo-eshop/connection` with the `attempt_id` and the `link` exchanges the code for a session token and stores it encrypted
- **Tokens:** the session token lasts two years and is not replaced when used. Every fetch exchanges it for a 15-minute ID token (`accounts.nintendo.com/connect/1.0.0/api/token`)
- **Disconnect:** `DELETE /api/sync/nintendo-eshop/connection` deletes the stored token and does not revoke it at Nintendo
- **Library fetch:** the account's virtual game cards, through the `getVgcs` GraphQL query at `wb.lp1.savanna.srv.nintendo.net/graphql`: the ID token as the `idToken` variable, the country from the ID token's `country` claim, language `en`, 300 cards a page. The query needs the Virtual Game Cards portal's API key in `X-Nintendo-Savanna-Client-Id`, shipped as a constant: Nexorious never fetches the portal page. The visible and the hidden cards are read separately, so hiding a game never looks like removing it, and every card is read before anything is stored
- **Ownership:** a card that holds the game itself (`hasReleasedApplication`) and is not borrowed from a family member (`isLending`, or `ownerNaId` other than `userNaId`). A card with only add-on content is for a game owned on a cartridge and is left out. Which console the game is loaded on (`insertedNsDeviceId`) is ignored
- **External ID:** the card's `applicationId`, one game per id
- **Platforms:** an NX application → `nintendo-switch`, an OUNCE application → `nintendo-switch-2`, both → both
- **Changed API key:** when Nintendo stops accepting the API key, the card list answers `No API key found` (error 5202). The sync fails with the failure code `nintendo_api_key_changed`; it works again once Nexorious ships the new key
- **Playtime and achievements:** none. Play history, read with the same session token, could add playtime later
- **Matching:** Title-based, on the card's English title
- **Store link:** none

---

## User Interface

The sync UI has two levels: a hub page that shows all storefronts at a glance, and a per-storefront detail page where the user can configure, monitor, and act on sync results.

### Navigation

The global navigation shows a pending-review badge. Its sync part counts the Unmatched sets of editions across all storefronts (`GET /api/jobs/pending-review-count`). Tapping it navigates to the sync hub page.

### Sync Hub Page

A grid of storefront cards — one per supported storefront. Each card shows:

- Platform name and icon; the name links to that storefront's detail page
- Connection status (Connected / Sign-in error / Not connected / Unavailable on this server)
- Last synced timestamp
- Count of games currently available on that storefront: the sets of editions with an edition that is `is_available = true`, including skipped games; shown as a simple number (e.g. "482 games")
- Unmatched count badge; clicking it navigates to that storefront's detail page, anchoring to the Unmatched list (`#needs-review`) where possible
- A Sync Now button to trigger a manual sync without navigating into the detail page; disabled for a storefront that is not connected or that this server cannot sync

### Platform Detail Page

#### Header

The storefront name and a connection status badge. The badge is one of: **Connected**, **Sign-in error**, **Not connected**, or **Unavailable on this server** (the storefront is disabled here: no sync is offered, and a sign-in stored earlier can still be removed). Clicking the badge toggles the Connection & Settings section open or closed.

#### Connection & Settings Section

Collapsible. Collapsed by default when the connection is working; expanded by default when the status is Sign-in error, Not connected or Unavailable on this server.

Contains:
- Storefront-specific credential input (e.g. API key for Steam, NPSSO token for PSN, OAuth flow for GOG and Epic, an Amazon sign-in for Amazon Games, a pasted itch.io code, a code to enter at Microsoft for the Microsoft Store, a pasted link for the Nintendo eShop)
- Sync frequency setting (Manual / Hourly / Daily / Weekly)
- Disconnect action

#### Progress Box

Shown only while a sync job is active. Displays:

- Total number of Job items so far, one per edition; during Stage 1 this count grows as items are added; once Stage 1 completes it is fixed for that run
- Live counts per state: matched, skipped, failed, and still processing

When the job reaches a terminal state the progress box collapses to a single summary line showing the outcome and timestamp, or disappears entirely.

Games that are currently in-flight (their newest item is being processed by Stage 2 or Stage 3) do not appear in the External Games section — only the counts in the progress box reflect their existence until they settle into a stable state.

#### External Games Section

A permanent view of all external games for this storefront, organised into four groups (see [The storefront view](#the-storefront-view) for the rules). Only games in stable states are shown here.

| Group | Condition | Default | Actions |
|---|---|---|---|
| **Unmatched** | State Unmatched: no sync could match it, it was unskipped before it was ever matched, or a sync stopped before reaching it | Expanded | Pick IGDB match, Skip; Skip the rest |
| **Failed** | State Failed: its sync item failed | Expanded | Retry (per game), Retry All |
| **Matched** | `resolved_igdb_id` set | Collapsed | Change match; Skip on entries of more than one edition |
| **Skipped** | `is_skipped = true` | Collapsed | Unskip; Unskip all |

On an entry of more than one edition, each action can apply to all editions (the default) or one alone (see [One edition alone](#one-edition-alone)): the match dialog offers the choice above the search, which it then scopes by the chosen edition's id, and Skip and Unskip ask in a small dialog before they act. Each edition is listed with its platforms, the storefront's id and its store link. Where a decision on one edition will not last (an unmatched edition unskipped alone, or one of several undecided editions skipped alone), the dialog says so. A Match is always sent first without `orphan_action`, and the keep-or-remove question is asked only when the server answers 409 `orphan_action required`: only the server knows that a rematch onto the game already matched unlinks nothing, and which edition keeps a shared link. The list's orphan fields are not used for it. Entries of one edition show no choice. A row whose title another entry of the list also has shows its platforms and its representative's storefront id under the title.

The Unmatched group comes first, at the `#needs-review` anchor the storefront card's badge links to: these games wait for the user to match or skip them. Its hint says why a game is there and that the next sync tries to match it.

The **Matched** group displays the external game title alongside a **Platform** column showing the platforms associated with that external game (sourced from `external_game_platforms`). Each platform is rendered as its canonical slug (e.g. `pc-windows`, `playstation-5`). When an external game has multiple platforms, all are shown in the same row.

#### Sync History

A log of past sync runs for this storefront. Each entry shows:

- Timestamp and outcome (`completed` or `failed`)
- A summary: counts of games added, removed, and status-changed for that run
- An expandable changelog: the individual game titles behind those counts, grouped by change type (added, removed, status changed)

The changelog is collapsed by default — the summary counts are visible immediately. Expanding reveals the per-game detail. The history does not reproduce the full per-game processing trace — it is a human-readable record of what changed in the user's library as a result of each sync run.
