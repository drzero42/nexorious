# Epic Games Store library sync: research

What the Epic Games Store sync read from `legendary list --json` when it listed the library
through the legendary CLI; it now reads Epic's services directly, and the catalog categories
below are the same there. [Games, extras and apps](#games-extras-and-apps) covers telling the games in
the library from the apps and extras listed with them.

Markers used below:

- **[tested]**: observed with the real account.
- **[code]**: verified by reading Nexorious' source.
- **[docs]**: stated in Epic's developer documentation at the linked page.

## Games, extras and apps

`legendary list --json` lists apps and digital extras next to the games, and the sync took
every entry that is not DLC as a game. Before
[#2104](https://github.com/drzero42/nexorious/issues/2104), the ones IGDB could not match waited
in Pending review. Checked 2026-12-23 against one real library of 562 entries.

### What the categories say

Each entry carries Epic's catalog categories in `metadata.categories`, a list of
`{"path": …}` objects **[tested]**.

| Title | Categories |
|---|---|
| Humble (the Humble App) | `public`, `software`, `applications` |
| RPG in a Box (a game-making tool) | `software`, `applications` |
| Death Stranding Content | `public`, `digitalextras`, `games`, `applications` |
| Q.U.B.E. 2 Soundtrack | `games`, `applications` |

All **[tested]**. Each category, and what it marks:

- **`applications`:** on **every** entry, games included, so it marks nothing **[tested]**.
- **`software`:** marks an app. Only Humble and RPG in a Box carry it **[tested]**.
- **`digitalextras`:** marks a Digital Extra. Epic's developer docs describe it as an offer type
  for additional media such as a soundtrack or an art book, and note it may not be launchable
  like a standard application
  ([Manage Offers](https://dev.epicgames.com/docs/epic-games-store/store-presence/manage-offers),
  [Upload Digital Extras](https://dev.epicgames.com/docs/epic-games-store/publishing-tools/uploading-binaries/upload-digital-extras))
  **[docs]**. Only Death Stranding Content carries it, beside `games` **[tested]**.
- **`games`:** apart from the two `software` titles, every entry carries it **[tested]**.

Epic does not apply `digitalextras` consistently: Q.U.B.E. 2 Soundtrack is tagged only
`games, applications` **[tested]**, so the categories alone do not catch every extra.

An entry with placeholder metadata (`"metadata": {}`, written while the sync lists the library
in batches, `internal/services/epicgamesstore/batch.go`) has no categories **[code]**.

### The two rules

The Epic Games Store sync applies the two rules of the PlayStation Store and Microsoft Store
syncs ([PlayStation research](playstation-store-library-sync.md#the-two-rules)):

- **Epic says a title is not a game: it is left out.** An entry whose categories include
  `software` or `digitalextras` is never stored as a game; the DLC nested under it is still
  read as Owned extras. A title stored by an earlier sync and now left out is listed once
  under "Removed from storefront". This removes RPG in a Box, which IGDB matches; it is a
  tool, not a game. An entry with no categories, such as one with placeholder metadata, is
  kept: missing data never leaves a title out.
- **The name says a title is not a game: it is skipped, but only when the sync finds no IGDB
  match for it.** This catches Q.U.B.E. 2 Soundtrack. The word list is the PlayStation one.
