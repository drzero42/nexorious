# Nexorious Library Interchange Format

**Status:** specification (source of truth), implemented as of #828. This
document defines what export produces and import accepts.

This document is the authoritative reference for the **Nexorious JSON
import/export format** (`version` `2.1`). It serves two audiences:

- **Developers** learning what the format looks like and why it is shaped this
  way.
- **Future agents** treating this file as the source of truth when bringing the
  export and import code into compliance.

For the unrelated one-off Darkadia CSV migration, see
[`darkadia-import.md`](./darkadia-import.md). This document covers only the
native Nexorious JSON format.

## Purpose and scope

The interchange format exists to **move a user's library between Nexorious
instances or users without losing user-owned data.** It is deliberately *not* a
full backup — comprehensive, byte-for-byte backups are handled by the separate
backup system. This format carries the user's curation, not the application's
internal state.

The guiding principle:

> **A game's identity in the file is its IGDB ID plus a human-readable title.
> Everything else about the game (cover art, description, genre, developer,
> publisher, release date, ratings, HowLongToBeat, …) is metadata owned by IGDB
> and is re-hydrated from `igdb_id` on import.** The file carries only the IGDB
> ID, the title, and the data the *user* has added.

Consequences of that principle:

- The file never contains IGDB-sourced game metadata. It would be redundant,
  stale, and bloated.
- **Import requires IGDB to be configured.** Because the game record is
  re-hydrated from IGDB by ID, an import with no IGDB client cannot construct a
  usable game and is rejected with a clear error (mirroring the Darkadia
  importer's hard IGDB requirement). `title` is retained only as a
  human-readable label and disambiguation aid; it is not a substitute for IGDB
  metadata.

## Document structure

A library export is a single JSON document with a minimal envelope, a flat
array of game entries and the user's pools.

```json
{
  "format": "nexorious-library",
  "version": "2.1",
  "exported_at": "2026-06-05T14:30:45Z",
  "games": [
    {
      "igdb_id": 1234,
      "title": "Hollow Knight",
      "play_status": "completed",
      "personal_rating": 5,
      "is_loved": true,
      "is_wishlisted": false,
      "personal_notes": "One of the best metroidvanias ever made.",
      "created_at": "2025-01-02T10:00:00Z",
      "updated_at": "2025-06-01T12:00:00Z",
      "platforms": [
        {
          "platform": "pc-windows",
          "storefront": "steam",
          "ownership_status": "owned",
          "acquired_date": "2024-12-25",
          "hours_played": 42.5,
          "is_available": true
        }
      ],
      "tags": [
        { "name": "metroidvania", "color": "#7C3AED" }
      ]
    }
  ],
  "pools": [
    {
      "name": "Backlog",
      "color": "#7C3AED",
      "position": 0,
      "filter": { "filters": [{ "is_loved": true }] },
      "games": [
        { "igdb_id": 1234, "position": 0 }
      ]
    }
  ]
}
```

### Envelope

The envelope is intentionally minimal. Everything that was derivable,
instance-specific, or vestigial in the older `1.2` format has been removed.

| Field         | Type   | Required | Notes                                                                 |
|---------------|--------|----------|-----------------------------------------------------------------------|
| `format`      | string | no       | Constant `"nexorious-library"`. Always exported. Import accepts a file without it, and rejects any other value. |
| `version`     | string | yes      | `"2.1"` on export; import also accepts `"2.0"`. See [Versioning](#versioning). |
| `exported_at` | string | yes      | RFC 3339 timestamp (UTC) of when the file was produced. Informational. |
| `games`       | array  | yes      | Array of [game entries](#game-entry). Import rejects a file where it is missing or empty. |
| `pools`       | array  | no       | Array of [pool entries](#pool-entry). Added in `2.1`.                  |

Removed from the previous (`1.2`) envelope and **not** present in `2.x`:

- `user_id` — instance/user-specific; ignored on import; a privacy leak in a
  portable file.
- `total_games`, `total_wishlist` — derivable from the arrays.
- `export_stats` — fully derivable; belongs in the UI, not the interchange file.
- `wishlist` — a dead field (always empty; no wishlist feature exists).

### Game entry

| Field             | Type           | Required | Notes                                                                                 |
|-------------------|----------------|----------|---------------------------------------------------------------------------------------|
| `igdb_id`         | integer        | **yes**  | Non-zero IGDB game ID. The canonical game identity; used to re-hydrate metadata. On import an entry without one is matched by `title`. |
| `title`           | string         | **yes**  | Human-readable label / disambiguation aid. Not a metadata source.                     |
| `play_status`     | string \| null | no       | One of the [play status values](#play-status-values). Omitted/null = unset.            |
| `personal_rating` | integer \| null| no       | **Integer 1–5.** Omitted/null = unrated; out of range imports as unrated.              |
| `is_loved`        | boolean        | no       | Defaults to `false` when absent.                                                       |
| `is_wishlisted`   | boolean        | no       | On the user's wishlist. Defaults to `false` when absent. Added in `2.1`.               |
| `personal_notes`  | string \| null | no       | The user's notes as HTML; cleaned to the notes editor's formatting when imported.     |
| `created_at`      | string \| null | no       | RFC 3339. When the user added the game. Preserved on import for new games.             |
| `updated_at`      | string \| null | no       | RFC 3339. Last user modification. Preserved on import for new games.                   |
| `platforms`       | array          | no       | Array of [platform entries](#platform-entry). May be empty/absent.                     |
| `tags`            | array          | no       | Array of [tag entries](#tag-entry). May be empty/absent.                               |
| `price_tracking`  | object         | no       | The [price tracking](#price-tracking) of a wishlisted game. Absent when it has none.   |

Removed from the previous (`1.2`) game entry and **not** present in `2.x`:

- `release_year` — IGDB-sourced (re-hydrated from `igdb_id`). It was also the
  source of a real round-trip bug: export wrote `release_year` (an integer)
  while import only read `release_date` (an RFC 3339 string), so the value was
  silently dropped on re-import.
- game-level `hours_played` — redundant. Per-platform `hours_played` is the
  source of truth; the game-level total is derivable by summation.
- `description`, `genre`, `developer`, `publisher`, `cover_art_url`,
  `rating_average` — IGDB-sourced metadata that the old import accepted as a
  fallback but the old export never actually produced. Re-hydrated from IGDB.
- custom covers — an image is a file, not a field, so the user sets it again
  after an import. A backup includes them.

### Platform entry

A platform entry records that the user owns the game on a given
`(platform, storefront)` combination, plus the user-supplied facts about that
copy.

| Field              | Type            | Required | Notes                                                                              |
|--------------------|-----------------|----------|------------------------------------------------------------------------------------|
| `platform`         | string          | **yes**  | Canonical platform slug (e.g. `pc-windows`). Must exist in destination seed data.   |
| `storefront`       | string \| null  | no       | Canonical storefront slug (e.g. `steam`). See handling of unknown values below.     |
| `ownership_status` | string \| null  | no       | One of the [ownership status values](#ownership-status-values). Default `owned`; an invalid value imports as `owned`. |
| `acquired_date`    | string \| null  | no       | Date-only `YYYY-MM-DD`. When the user acquired this copy.                            |
| `hours_played`     | number \| null  | no       | Hours played on this platform (float).                                              |
| `is_available`     | boolean         | no       | Whether the copy is still available to the user. Defaults to `true` when absent. Added in `2.1`. |

Slug resolution on import:

- **Unknown `platform`** → the platform entry is skipped (the destination must be
  seeded with the platform first).
- **Unknown or null `storefront`** → the entry is stored with a null storefront
  rather than being rejected.

Removed from the previous (`1.2`) platform entry and **not** present in `2.x`:

- `platform_id` / `storefront_id` — pure duplicates of the slug (`platform_id`
  equalled `platform_name`, `storefront_id` equalled `storefront_name`). The
  format now uses a single canonical key each: `platform` and `storefront`.
- `store_game_id`, `store_url` — denormalized store-linkage fields that were only
  ever written by the manual import path and never by sync. Store linkage
  authoritatively lives in the `external_games` table (the sync domain), not on
  the ownership record. These columns have been dropped from the schema
  (issue #827).
- `external_game_id` — a foreign key into the *per-instance* `external_games`
  table. Its value is meaningless on a different instance/user, so it must never
  be serialized. Sync re-establishes this link automatically (see
  [Relationship to sync](#relationship-to-sync)).
- `sync_from_source` — instance-local provenance with no meaning on the
  destination.

### Tag entry

| Field   | Type           | Required | Notes                                         |
|---------|----------------|----------|-----------------------------------------------|
| `name`  | string         | **yes**  | Tag name. Matched case-insensitively.          |
| `color` | string \| null | no       | Hex color (e.g. `#7C3AED`).                    |

On import, tags are **found-or-created per importing user**, matched
case-insensitively by `name` after surrounding whitespace is trimmed. A name
that is empty after trimming or longer than 100 characters is skipped; the rest
of the game still imports. The `color` is applied only when a new tag is
created; an existing tag's color is left untouched.

### Price tracking

What the user set up to follow a wishlisted game's price. It is optional in
version `2.1`: a release from before it ignores it.

```json
"price_tracking": {
  "wanted_platforms": ["pc-windows"],
  "target": {
    "min_discount": 50,
    "platforms": ["pc-windows"],
    "storefronts": ["steam", "gog"],
    "sellers": [
      { "seller": "gog", "outcome": "not_found", "igdb_product_ids": [] },
      { "seller": "steam", "outcome": "found", "igdb_product_ids": ["1145350"] }
    ],
    "listings": [
      {
        "seller": "steam",
        "product_id": "1145350",
        "title": "Hades II",
        "url": "https://store.steampowered.com/app/1145350/",
        "platforms": ["pc-windows", "mac"],
        "max_price": { "amount": 1999, "currency": "EUR" }
      }
    ]
  }
}
```

| Field                | Type   | Notes                                                                                |
|----------------------|--------|--------------------------------------------------------------------------------------|
| `wanted_platforms`   | array  | Platform slugs the user chose for this game. Absent when it follows their defaults.   |
| `wanted_storefronts` | array  | Storefront slugs the user chose for this game. Absent when it follows their defaults. |
| `target`             | object | Absent when the game isn't tracked.                                                   |

`target`:

| Field          | Type    | Notes                                                                                        |
|----------------|---------|----------------------------------------------------------------------------------------------|
| `min_discount` | integer | The minimum discount in percent, 1–100.                                                       |
| `platforms`    | array   | Platform slugs the game is tracked for, chosen for it or from the user's defaults.            |
| `storefronts`  | array   | Storefront slugs the game is tracked on, chosen for it or from the user's defaults.           |
| `sellers`      | array   | What was found at each `seller`: the `outcome` (`found`, `not_found` or `unanswered`; absent where it wasn't looked for) and the products IGDB names there (`igdb_product_ids`). |
| `listings`     | array   | The products followed: `seller`, the seller's own `product_id`, `title`, `url`, the `platforms` it is for, and `max_price`, absent for none: an `amount` in hundredths of its `currency` (ISO 4217). |

The file holds no prices, no state of a listing, when it was checked or what the
user was told of. It holds no settings either: not the price tracking defaults,
the check frequency or the deal region.

On import, a value that is not valid is left out with a warning, and never fails
the game:

- an unknown platform, or a storefront Nexorious can't follow prices on;
- anything of an unknown `seller`, and an unknown `outcome`;
- a listing without a `product_id`, `title` or known platform, or whose `url`
  isn't `https`;
- a `max_price` below 0 or without a currency.

An invalid `min_discount` becomes the importing user's default, as do the
`platforms` or `storefronts` of `target` when none of them is left.

### Pool entry

A pool entry is one of the user's Play Planning pools. Added in `2.1`.

| Field      | Type           | Required | Notes                                                                       |
|------------|----------------|----------|-----------------------------------------------------------------------------|
| `name`     | string         | **yes**  | Pool name. On import, a pool with the same name is reused.                   |
| `color`    | string \| null | no       | Hex color. Applied only when the pool is created.                            |
| `position` | integer        | no       | The pool's order in the source library. Not used on import.                 |
| `filter`   | object         | no       | The pool's filter. An invalid filter is dropped and the pool created without it. |
| `games`    | array          | no       | The pool's members: `igdb_id` (integer) and `position` (integer \| null). A null `position` is a Candidate; a set one is queued in that order. Members added to a pool that already exists join it as Candidates. |

## Enumerations

These values are the canonical enums defined in
[`internal/enum/enum.go`](../internal/enum/enum.go). Importers must validate
against them; exporters only ever emit them.

### Play status values

`not_started`, `in_progress`, `completed`, `mastered`, `dominated`, `shelved`,
`dropped`, `not_interested`, `replay`

### Ownership status values

`owned`, `borrowed`, `rented`, `subscription`, `no_longer_owned`

## Date and number formats

- **Timestamps** (`exported_at`, `created_at`, `updated_at`): RFC 3339 in UTC,
  e.g. `2026-06-05T14:30:45Z`.
- **Dates** (`acquired_date`): date-only `YYYY-MM-DD`, e.g. `2024-12-25`.
- **`personal_rating`**: integer in the inclusive range 1–5.
- **`hours_played`**: non-negative number (float allowed), e.g. `42.5`.

## Import semantics

Import is **non-destructive and additive (merge)**. The goal is "move a library
without losing data," not "replace the destination library."

Per game entry:

1. **Matching.** An IGDB client must be configured, or the whole import is
   rejected up front. An entry with a non-zero `igdb_id` is matched by it. An
   entry without one is matched by `title`, as a CSV row is: a confident match
   imports, anything else waits for review.
2. **Game record.** The game is re-hydrated from IGDB by its id (cover art,
   metadata, etc.). `title` from the file is used only as a label/fallback for
   display and matching; it does not override IGDB.
3. **Existing user game.** If the importing user already owns the game
   (`user_id` + `game_id`), the existing `user_games` row's user fields
   (`play_status`, `personal_rating`, `is_loved`, `personal_notes`) are **left
   unchanged** — they are never overwritten by an import.
4. **New user game.** If the user does not yet own the game, a new `user_games`
   row is created with the file's user fields, preserving `created_at` /
   `updated_at` when present (otherwise stamped at import time).
5. **Platforms.** Merged by `(platform, storefront)`. Existing pairs are left
   as-is; new pairs are inserted. Unknown platforms are skipped; unknown
   storefronts are stored as null.
6. **Tags.** Merged by name (case-insensitive), found-or-created per user, then
   linked to the game if not already linked.
7. **Price tracking.** Restored for a game that is on the user's wishlist after
   the steps above, if it isn't tracked and has no platforms or storefronts
   chosen for it. Otherwise what is there is left unchanged. A game in the
   library gets none. Neither IGDB nor a seller is asked for products.

Unknown/extra fields in the input are ignored (forward tolerance). Missing
optional fields take their documented defaults.

The whole file is rejected up front, and nothing is imported, when no game
entry is usable: every entry is malformed, or has neither `igdb_id` nor
`title`. An unusable entry among usable ones is left out and counted in the
upload response's `skipped_count`. An entry repeating an earlier entry's
`igdb_id` is merged into that entry: the earlier entry's fields win, and the
repeat adds the platform entries and tags the earlier one lacks. Its price
tracking is ignored.

These per-field rules are the same for every Import source (CSV, vglist and
this format); each logs a warning when it changes a value.

**Pools** are applied once, when the import first completes,
after every game in it has been imported or has failed. Each pool is found or
created by name, and its games that are in your library are added to it;
existing pools keep their settings. Pools are not applied again when failed
items are retried and the import completes a second time, so a pool you
deleted in the meantime is not recreated. The cost: a game that only imports
on a retry is not added to its pools, and if applying the pools keeps failing
they are not applied at all (the server logs an error).

**Prices** are looked up after the import, when it has restored listings and
price tracking is switched on for the server, whatever the user's check
frequency. A restored listing that is already on target is not notified, as for
any first price in a deal region. A maximum price in another currency than the
listing's price is kept but ignored until the user sets a new one.

## Relationship to sync

Dropping store-linkage and sync-state fields is safe because storefront sync is
self-healing:

- Sync reconciles `user_game_platforms` rows purely on the
  `(user_game_id, platform, storefront)` tuple — it does not match on
  `store_game_id` or `external_game_id`.
- On the first sync run after an import, sync performs an unconditional update
  that **backfills `external_game_id`** to the correct local `external_games`
  row for any matching platform entry, with no duplicate rows (guaranteed by a
  unique index plus `ON CONFLICT DO NOTHING`).

So an imported library that records only `(platform, storefront, ownership,
acquired_date, hours)` is fully re-linked to the destination instance's
storefront records on the next sync, without carrying any instance-local
identifiers in the file. See [`sync.md`](./sync.md) § "Manually added games".

## CSV export and import

Alongside the JSON interchange format, Nexorious can export a **CSV** file and
import a user-mapped CSV. CSV is a **human-oriented convenience format**: it is
*not* governed by this specification and flattens per-platform data into
semicolon-joined cells with a game-level `hours_played` total for readability.
Its columns are `title`, `igdb_id`, `play_status`, `personal_rating`,
`is_loved`, `hours_played`, `personal_notes`, `platforms`, `tags`, `created_at`,
and `updated_at` (the `release_year` column was removed — release info is
IGDB-sourced).

CSV re-import is **partial, not lossless**: per-platform detail and storefront
links are flattened on export and cannot be fully reconstructed. The one piece
that does round-trip cleanly is game identity — mapping the exported `igdb_id`
column on import hydrates each game directly from IGDB and skips title matching.
For moving a full library between instances, use the JSON format, which
round-trips losslessly.

## Versioning

- The current version is **`2.1`**; export always writes it. `2.1` added
  `is_wishlisted`, `is_available` and `pools`. `price_tracking` came later, without
  a new version: older releases ignore it, and a file without it imports as before.
- Import **accepts `version` `"2.0"` and `"2.1"`**. Each field is read when it
  is present, whatever the version. A `2.0` file has none of the fields `2.1`
  added, so its games are not wishlisted, its copies are available, and no
  pools are created.
- Import rejects any other version, and names a `1.x` file's version in its
  error message. The legacy `1.2` format is intentionally unsupported:
  it carried different (and partly broken) fields, and durable backups are the
  backup system's responsibility, not this format's.
- Future backward-incompatible changes increment the major version. An optional
  field that older releases can ignore needs no new version.

## Differences from the legacy 1.2 format (summary)

| Area      | `1.2` (legacy)                                                                 | `2.1` (this spec)                                  |
|-----------|-------------------------------------------------------------------------------|----------------------------------------------------|
| Envelope  | `export_version`, `export_date`, `user_id`, `total_games`, `total_wishlist`, `export_stats`, `games`, `wishlist` | `format`, `version`, `exported_at`, `games`, `pools` |
| Game id   | `igdb_id` + `title` + IGDB metadata fields                                     | `igdb_id` + `title` only (IGDB re-hydrated)         |
| Release   | `release_year` (broken round-trip vs. import's `release_date`)                 | removed (IGDB-sourced)                              |
| Hours     | game-level `hours_played` **and** per-platform                                 | per-platform only                                  |
| Rating    | exported int, imported float (drift)                                           | integer 1–5                                        |
| Platform  | `platform_id`+`platform_name`, `storefront_id`+`storefront_name`, `store_game_id`, `store_url`, `is_available`, … | `platform`, `storefront`, `ownership_status`, `acquired_date`, `hours_played`, `is_available` |
| Tags      | `name`, `color`                                                                | `name`, `color` (unchanged)                        |

## Related issues

- **#827** — dropped the denormalized `store_game_id` and `store_url` columns from
  `user_game_platforms` (schema change implied by this format).
