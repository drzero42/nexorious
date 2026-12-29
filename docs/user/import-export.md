---
sidebar:
  order: 7
---

# Importing and exporting

The **Import / Export** page moves whole collections in and out.

**Exporting** gives you two formats. JSON is the complete picture — every game with its platforms, tags, notes, and ratings, and the [price tracking](price-tracking.md) of your wishlist — and is the one to use for a backup or to move to another Nexorious instance. CSV is a flatter, spreadsheet-friendly summary. Both download as a dated file. Neither includes your [custom covers](library.md#custom-covers).

**Importing** comes in a few flavours. Every one of them matches your games to IGDB, so each needs IGDB configured on the server, and some games may be **Unmatched** afterwards, waiting for you to match or skip them on the Import / Export page. Unlike a storefront sync, an import stays open until you have, and a new import from the same source waits for it.

- **Nexorious JSON or CSV** — restore or merge a collection from a Nexorious export. Either format merges into what you already have rather than wiping it. JSON brings price tracking along for the games on your wishlist: the products you follow, your minimum discounts and maximum prices, and the platforms and storefronts you chose. A game you already track here, or chose platforms or storefronts for, stays as it is. The prices themselves are looked up again after the import.

  Your **deal region** and price tracking defaults are not in the file. On a new server, set your deal region in your profile **before** you import: a new account's is the United States, so prices would be looked up there, and a maximum price in another currency is ignored until you set a new one.
- **vglist JSON** — a migration path for anyone coming from [vglist](https://vglist.co). In vglist, go to **Settings → Export Library** to download your library as a JSON file, then import that file here. Your ratings, play status, playtime, and which stores you own each game on are brought across; the storefront and platform are matched up as closely as vglist's data allows, with anything that doesn't map cleanly kept as a note on the game.
- **CSV from another tracker** — bring in a library from a CSV export. Exports from known trackers are **recognised automatically** when you pick the file, and their preset maps them across with no setup: **Darkadia**, **Grouvee**, **Completionator**, and Nexorious's own CSV export. You can also pick a preset yourself from the **Preset** list. For anything else, choose your file and map its columns to Nexorious fields yourself in the dialog that follows — so any tracker that can export a CSV can come in. As with the other formats, values that don't map cleanly are kept as a note rather than dropped.

These migration imports are one-off — they bring a collection in once, and don't keep syncing afterwards. All imports run in the background, so you can watch their progress and see recent runs listed on the page.
