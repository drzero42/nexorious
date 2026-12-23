# GOG owned DLC: research

Research for [#2079](https://github.com/drzero42/nexorious/issues/2079): which GOG endpoints list
the DLC a user owns, what marks a product as DLC, and what links a DLC to its base game. Checked
2026-12-23 against one real account, signed in with the refresh token the GOG Connection stores.

Markers used below:

- **[measured]**: seen here, signed in to a real account.
- **[inferred]**: my conclusion, not stated by GOG or any source.

## Summary

Two endpoints are enough, and only the first needs the sign-in:

1. `GET https://embed.gog.com/user/data/games` with the access token lists the ID of every
   product the account owns: games, DLC, packs and movies.
2. `GET https://api.gog.com/products?ids=<up to 50 IDs>` without a token returns each product
   with its `game_type` (`game`, `dlc` or `pack`) and, for a game or a pack, its `dlcs`.

A DLC's base game is the owned product of type `game` whose `dlcs` lists it. A sync makes one
call for the owned IDs and one lookup per 50 owned products, however its games are split into
library pages.

## The owned IDs

`user/data/games` answers `{"owned": [<product id>, …]}`: a flat list of numbers, with no type
and no title. **[measured]** For the account checked it held 345 IDs, while
`account/getFilteredProducts?mediaType=1` (the library the sync pages) held 263 games. The
difference is the account's DLC, packs, movies and products GOG no longer lists. A refreshed
access token from the stored refresh token is accepted; without one the endpoint answers
`401`. **[measured]**

`getFilteredProducts` itself is no way to the DLC: its `dlcCount` was 0 for every game on the
account, including games with owned DLC. **[measured]** (Its paging field is `totalPages`, not
`numPages`; the library fetch falls back to counting pages from `totalProducts`.)

## The product lookup

`api.gog.com/products?ids=` takes up to 50 comma-separated IDs and needs no token. It returns
an array with one object per product it knows, in no promised order. A product it does not
know is left out without an error. **[measured]** 21 of the 345 owned IDs were left out; the
per-product `v2/games/<id>` endpoint knows none of them either, so they are delisted or hidden
products with no title to show. **[measured]**

The fields that matter:

| Field | On a game | On a DLC | On a pack |
|---|---|---|---|
| `game_type` | `"game"` | `"dlc"` | `"pack"` |
| `title` | the game's title | the DLC's title | the pack's title |
| `dlcs` | `[]`, or `{"products": [{"id": …}, …], …}` | `[]` | as on a game |
| `content_system_compatibility` | `{"windows", "osx", "linux"}` booleans | same | same |

`dlcs` is an empty array when there are none and an object otherwise, so a decoder must accept
both. **[measured]** A DLC carries no link to its game in this endpoint; the link is only the
other way, in the game's `dlcs`. **[measured]**

Packs (bundles such as "Cyberpunk 2077: Ultimate Edition" or "The Witcher 3: Wild Hunt -
Expansion Pass") list the DLC they include in `dlcs` too. A pack is not the DLC's base game, so
only a product of type `game` is a parent. **[measured]** Of the account's 28 owned packs, none
is in the library `getFilteredProducts` returns. **[measured]**

`products/<id>?expand=…` and `v2/games/<id>` (whose `_links.requiresGames` names a DLC's game)
answer one product per call. `v2/games?ids=` ignores `ids` and returns a page of the catalogue.
**[measured]** Neither is used: their calls would grow with the number of DLC.

## On the account checked

Of the 33 owned DLC, 29 are listed by exactly one owned game, and none by more than one.
**[measured]** The other four are "[A]" variants of four Witcher 3 free DLC whose plain
variants the account also owns and which its game does list. Their `v2` record requires game
1428055479, which neither products endpoint knows, and the only owned product that lists them
is the "Free DLC Program" pack. **[measured]** They have no base game to import under, so they
are not listed; their plain variants are.

## Rules for the GOG Owned extras

- An Owned extra is an owned product of type `dlc`. Games, packs and products the lookup does
  not return are not Owned extras.
- Its parent is the owned product of type `game` whose `dlcs` lists it. A DLC no owned game
  lists has no parent and is not an Owned extra. When several owned games list it, the one
  with the lowest product ID is its parent, so every sync picks the same one. **[inferred]**
- Its platforms come from its `content_system_compatibility`, mapped as the library maps a
  game's `worksOn`.
- Any failed call (the owned list or a lookup) fails the list: the sync removes an Owned extra
  that is missing from it.
