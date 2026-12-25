# Amazon Games library sync: research

Research for [#2126](https://github.com/drzero42/nexorious/issues/2126): what IGDB's store
records hold for Amazon, and whether an Amazon Games library's product IDs can be looked up in
them. Gathered 2026-12-25 from IGDB's API with real credentials, the Nexorious code, and public
issues of the projects named below. Nothing was tried against a real Amazon Games library:
there is none to test with.

This note covers matching to IGDB only. How the library is read (the `nile` CLI, the sign-in,
the token refresh) is described in [docs/sync.md](../sync.md#amazon-games) and the package doc
of `internal/services/amazongames`; it was built without a research note.

Markers used below:

- **[measured]**: read from IGDB's API on 2026-12-25.
- **[code]**: verified by reading the Nexorious source.
- **[reported]**: seen in another project's public issues, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

## Summary

- IGDB has three Amazon sources. Only source 23, "Amazon ADG", holds IDs of the shape an Amazon
  Games library has: `amzn1.adg.product.<uuid>` **[measured]**.
- It is small: 703 records **[measured]**. Source 20 has 41,005, but those are ASINs of
  Amazon's retail catalog.
- Every one of the 703 links to a Luna play page, and the newest are Luna product IDs
  **[measured]**. So the source looks like Luna's catalog, not the Amazon Games app's
  **[inferred]**.
- **Whether a game in an Amazon Games library has the same product ID as its record in source
  23 is not known.** No publicly known library ID was found in IGDB, but the sample is far too
  small to say either way.
- Since #2126 a sync looks an Amazon game's product ID up under source 23. If the IDs differ,
  the lookup names no game and the game is matched by title, as before. A wrong match would
  need two different products to share one UUID, which does not happen **[inferred]**.

## IGDB's Amazon sources

From `external_game_sources` and `external_games/count` **[measured]**:

| Source | Name | Records | `uid` | `url` |
|--------|------|---------|-------|-------|
| 20 | Amazon | 41,005 | an ASIN (`B06WW93SSX`) | `https://amazon.<tld>/dp/<ASIN>` |
| 22 | Amazon Luna | 103 | `amzn1.adg.product.<uuid>` in the three sampled | `https://play.amazon.com/play?gid=<uid>&…` |
| 23 | Amazon ADG | 703 | see below | `https://play.amazon.com/play?gid=<uid>&…` |

Source 20 is Amazon's retail catalog: boxed and key products by ASIN, per country site. An
Amazon Games library has no ASIN, so it is of no use to a sync **[code]**
([internal/services/amazongames/client.go](../../internal/services/amazongames/client.go):
`parseLibrary` reads only `product.id` and `product.title`).

## Source 23 in full

All 703 records were read (`fields uid,url,game,game.game_type; where external_game_source = 23`)
**[measured]**:

- **`uid`:** 680 are `amzn1.adg.product.<uuid>`, 23 are `amzn1.luna.product.<uuid>`.
- **One game each:** every record names a game, the 703 uids are distinct, and no uid names
  two games. So a uid found here always names exactly one IGDB game.
- **Game types:** 549 are main games. The rest are remasters (41), bundles (37), expanded
  games (24), remakes (22), ports (14), expansions and standalone expansions (7 each).
- **`url`:** all 703 are `https://play.amazon.com/play?gid=<uid>&territory=US&r=web&ref=igdb`,
  the address Luna plays a game at.
- **Age:** the oldest records were created 2021-07-22 (*Dirt 5*, *Valkyria Chronicles 4:
  Complete Edition*), the newest 2026-12-11, and the newest have `amzn1.luna.product` uids.

The Luna play links, the Luna uids among the newest records and the 2021 start (Luna's early
catalog, not Prime Gaming's giveaways) point the same way: IGDB fills this source from Luna
**[inferred]**. Source 22, "Amazon Luna", holds the same kind of record; why there are two was
not found out.

## Does a library's product ID match?

The adapter stores each entitlement's `product.id` as the External id, and since #2126 sends it
as the Store ID too **[code]**
([internal/services/amazongames/adapter.go](../../internal/services/amazongames/adapter.go)).
Library IDs have the same shape as source 23's: public nile and Heroic issues show
`amzn1.adg.product.<uuid>` for installed games **[reported]**
([nile #55](https://github.com/imLinguin/nile/issues/55),
[Heroic #3460](https://github.com/Heroic-Games-Launcher/HeroicGamesLauncher/issues/3460)).

Same shape is not same ID. A game can be on Luna and in the Amazon Games app as two products.
What was checked:

- 21 product IDs found in public issues of nile, Heroic, Playnite's extensions and Lutris:
  none is a uid in source 23 **[measured]**.
- For the four whose game is named there (*Star Wars: The Force Unleashed*, *Star Wars: The
  Force Unleashed II*, *Turnip Boy Commits Tax Evasion*, *Kraken Academy*), IGDB has no source
  22 or 23 record of the game under any uid **[measured]**. So these four say nothing about
  whether the IDs would agree.
- No game was found that is known both by a library product ID and by a source 23 record.

So the question is open. The lookup is safe either way (see [Summary](#summary)); what is
unknown is whether it ever finds anything for a library game.

## What would settle it

With a connected Amazon Games library:

1. After a sync, count the games whose Store ID named one IGDB game:
   `SELECT store_id_result, count(*) FROM external_games WHERE storefront = 'amazon-games' GROUP BY 1`.
   Any game with the result `one` shows the IDs agree for that game.
2. For a game in the library that is also on Luna (*Devil May Cry 5*, *Mortal Shell*,
   *Blasphemous*, *Iconoclasts* and *Yoku's Island Express* have source 23 records), compare
   its `external_id` with the record's uid.
3. Where a Store ID names a game and the title match disagrees, note which side is right, as
   #2120 did for Steam and GOG.

If no library game is ever named, the source gives Amazon Games nothing and can be taken off
the storefront again; nothing stored would have to change.

## Sources

IGDB (API, 2026-12-25): `external_game_sources`, `external_games` and `external_games/count`
for sources 20, 22 and 23.

Public issues searched for `amzn1.adg.product`: imLinguin/nile, Heroic-Games-Launcher/HeroicGamesLauncher,
JosefNemec/PlayniteExtensions, lutris/lutris.

Nexorious: `internal/services/amazongames`, `internal/storefront`, `internal/services/igdb`,
`internal/worker/tasks/sync.go`, [docs/sync.md](../sync.md).
