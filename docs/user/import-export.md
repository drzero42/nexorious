---
sidebar:
  order: 6
---

# Importing and exporting

The **Import / Export** page moves whole collections in and out.

**Exporting** gives you two formats. JSON is the complete picture — every game with its platforms, tags, notes, and ratings — and is the one to use for a backup or to move to another Nexorious instance. CSV is a flatter, spreadsheet-friendly summary. Both download as a dated file.

**Importing** comes in a few flavours. Every one of them matches your games to IGDB, so each needs IGDB configured on the server, and some games may need your review afterwards — just like a storefront sync; you'll find those on the Import / Export page.

- **Nexorious JSON or CSV** — restore or merge a collection from a Nexorious export. Either format merges into what you already have rather than wiping it.
- **vglist JSON** — a migration path for anyone coming from [vglist](https://vglist.co). In vglist, go to **Settings → Export Library** to download your library as a JSON file, then import that file here. Your ratings, play status, playtime, and which stores you own each game on are brought across; the storefront and platform are matched up as closely as vglist's data allows, with anything that doesn't map cleanly kept as a note on the game.
- **CSV from another tracker** — bring in a library from a CSV export. Exports from known trackers are **recognised automatically** when you pick the file, and their preset maps them across with no setup: **Darkadia**, **Grouvee**, **Completionator**, and Nexorious's own CSV export. You can also pick a preset yourself from the **Preset** list. For anything else, choose your file and map its columns to Nexorious fields yourself in the dialog that follows — so any tracker that can export a CSV can come in. As with the other formats, values that don't map cleanly are kept as a note rather than dropped.

These migration imports are one-off — they bring a collection in once, and don't keep syncing afterwards. All imports run in the background, so you can watch their progress and see recent runs listed on the page.
