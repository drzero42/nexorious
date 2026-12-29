# internal/importer owns Import, and every source runs one pipeline

A Nexorious export ran on its own Job kind, `import_item`, with its own parsing in the worker. CSV and vglist ran on `import_match` then `import_finalize`, reading a different shape. The two paths had drifted on almost every field: an unknown platform was skipped on one and failed the item on the other, a rating was checked against 1–5 on one and passed straight through on the other, dates were parsed differently, hours went on every Copy or only the first, a repeated IGDB id rejected an export file but merged in a CSV file, and an export entry without an IGDB id failed while a CSV row without one was matched by title. The jobs API filtered the export's pools item by its key, a literal it took from the workers.

We decided that `internal/importer` owns Import (#1820): the source registry and the CSV rules (#1851), the export format (#1852), and, with #1853, a Job item's metadata and the per-field rules. Every source runs on the one import Job kind, match then finalize:

- `internal/services/importmodel` holds parsed values: dates as times, the Play status and Ownership status as enums, hours and availability per Copy, wishlist and `updated_at` per game. Each mapper parses its own format, the export mapper included (`importer.ExportGames`).
- The upload handlers build items with `importer.GameItems` / `importer.ExportItems`, and the workers read them with `importer.ReadItem`. No other code reads an item's metadata, and the jobs API no longer sends it.
- An export's games carry their IGDB id, so match hands them straight to finalize. Finalize builds the Acquire parameters with `importer.AcquireParams` and writes the Copy through `internal/usergame`.
- The pools item stays one completed item that is not a game. Only the module knows its key: the jobs API narrows to games with `importer.GameItemsOnly`, and the ending effect applies the pools with `importer.ApplyPools`.

#1821 proposed that `internal/usergame` validate a Copy's input first; it was closed as not planned, so the per-field rules live in the module, not in `usergame`.

## The per-field rules, and the options rejected for each

Each rule logs a warning when it changes a value, and none fails the item: an Import moves a library without losing it, and one bad field should not cost the rest of the game.

- **Unknown platform: the Copy is left out; the game is still imported.** Rejected: failing the item (what CSV and vglist did through Acquire): it loses the game's other fields over one Copy. Rejected: creating the platform: platforms are seed data, not user data.
- **Unknown storefront: the Copy is kept without a storefront.** Rejected: leaving the Copy out: the platform is known and the user owns the game on it; only the store is lost. Rejected: failing the item, for the reason above.
- **Rating outside 1–5, after the mapper converts its own scale: unrated.** Rejected: clamping to 1 or 5: it invents an opinion the user never gave. Rejected: failing the item. A CSV or vglist mapper caps its own scale, so in practice only an export can hand over an out-of-range rating.
- **Invalid Play status: unset**, so the column's default applies. Rejected: failing the item.
- **Invalid Ownership status in an export: owned.** Owned is what every other source imports. Rejected: failing the item; rejected: leaving the Copy out, since the user listed it as theirs.
- **A repeated IGDB id in an export merges into its first entry:** the first entry's fields win, and the repeat adds the Copies and tags the first lacks. Rejected: refusing the whole file (what the export path did): one duplicate cost the user the whole Import. Rejected: one item per entry, merged by Acquire as CSV rows are: an export's items are keyed and counted per game, and the second item would report a game the first already added.
- **An export entry without an IGDB id is matched by title**, like a CSV row. Rejected: failing the item: the title is enough to try, and review catches a bad match. An entry with neither id nor title is skipped and counted, as a CSV row without a title is.
- **An invalid value in an export's price tracking is left out**, down to one Listing or maximum price (#2200). An invalid minimum discount is the user's default, since a tracked Game must have one. Rejected: dropping the Game's price tracking over one value.

## Considered options

- **Keeping two Job kinds and copying the rules into both.** Rejected: the drift came from the two copies; one pipeline keeps one copy.
- **Putting the rules in `internal/usergame`** (#1821). Rejected for now: the remaining checks match their callers' input, and the import rules are about a file, not about a user game.
- **A database migration to a new item shape.** Rejected: the schema is unchanged, so rolling back affects only an Import running at the time.

## Consequences

- **Upgrade.** An `import_item` River job queued before the upgrade is adopted by the import Job kind; its worker hands the item to match, and `ReadItem` still reads the older metadata shapes (an export record, and the earlier importmodel shape). The adapter and the older shapes are removed one minor release later.
- **Guard tests in `internal/importer`.** One fails on the export format's name or current version as a string literal outside the module, one on the pools item's key, and one if the module links `internal/api` or `internal/worker/tasks`. Test files are not scanned.
- **Item keys.** Every game item is keyed `game_<index>`; an export's were `igdb_<id>`. Nothing reads the key but the pools filter.
