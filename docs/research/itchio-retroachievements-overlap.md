# itch.io and RetroAchievements: overlap

Research for [#1877](https://github.com/drzero42/nexorious/issues/1877): whether the two
sources the issue asks for overlap, and what that means for how they are built. Each source has
its own note: [itch.io library sync](itchio-library-sync.md) and
[RetroAchievements sync](retroachievements-sync.md). This question needs an answer before
either is implemented, since it decides whether RetroAchievements (RA) attaches to itch.io's
games or stands on its own. Gathered 2026-12-15. Nothing was tried against a real account.

Markers used below:

- **[doc]**: stated in the service's own documentation.
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by a forum post or a search result, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

Pinned commits: RetroAchievements/RAWeb `96dcf7aa53e5`, itchio/go-itchio `e8e075062c41`.

## Summary

The idea under test: itch.io as the Sync source, with RA as an optional add-on that enriches
those games.

**The two catalogues barely overlap.** RA has an `itchio` label for hashes of homebrew ROMs
found on itch.io **[code]**. A search snippet reports an RA hub of about 685 "Homebrew -
Release - itch.io" games **[reported]**. But no API field links an RA game to an itch.io game,
and itch.io exposes no file hashes **[code]**. Most RA homebrew is free, and free itch.io
downloads are not in the owned list **[doc]**. Most of a typical RA history is retail console
games that no itch.io library holds **[inferred]**.

So attaching RA to itch.io games only would enrich few games. Where RA attaches is a design
question for the maintainer (see [What this means](#what-this-means)).

## Evidence

- **RA does carry itch.io homebrew.**
  - RA's hash labels include `itchio`, described as "Popular site for Homebrews" **[doc]**
    ([Hash labels](https://docs.retroachievements.org/guidelines/content/hash-labels)),
    with an image in RAWeb **[code]**
    ([GameHashLabelData.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Platform/Data/GameHashLabelData.php#L23-L38)).
  - Search results show RA hubs "Homebrew - Release - itch.io" with about 685 games and "Made
    with GB Studio" with 159 **[reported]** (search-result snippets; the hub pages refused
    automated fetches, so the counts are unchecked).
  - A forum post for one set says to download the ROM "from the itch.io page" **[reported]**
    ([forum](https://retroachievements.org/forums/topic/26059)).
- **No identifier links the two.**
  - RA game data has no itch.io id or URL **[code]**
    ([Game.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Models/Game.php#L91-L111)).
  - A hash may have a "Resource Page URL" that can point at an itch.io page **[code]**
    ([Hashes.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/app/Filament/Resources/GameResource/Pages/Hashes.php#L127-L130)).
    But `API_GetGameHashes` returns only `Name`, `MD5`, `Labels` and `PatchUrl`, not that URL
    **[code]**
    ([API_GetGameHashes.php](https://github.com/RetroAchievements/RAWeb/blob/96dcf7aa53e5ca32e63159bf829f7a031590fb8a/public/API/API_GetGameHashes.php)).
  - itch.io's upload data has no file hash **[code]**
    ([types.go Upload](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/types.go#L201-L241)).
    Comparing hashes would mean downloading every upload and hashing it the way RA does for
    that console: plain MD5 for most cartridges, header-stripped for NES and SNES, special
    methods for discs **[doc]**
    ([Game identification](https://docs.retroachievements.org/developer-docs/game-identification.html)).
    That is far outside a library sync **[inferred]**.
  - What remains is matching by title, through IGDB or directly.
- **Most RA homebrew sets are free.** RA's hash form says "Do not link to a commercially-sold
  ROM" **[code]** (Hashes.php above).
  - A free itch.io download makes no download key, so even when the user has the game from
    itch.io, owned-keys usually does not list it **[doc]**
    ([Download keys](https://itch.io/docs/creators/download-keys); see
    [What owned-keys misses](itchio-library-sync.md#what-owned-keys-misses)).
- **itch.io's PC catalogue and RA barely meet.** RA's PC-native "Standalone" system requires
  games "at least 10 years old" with no non-bugfix updates in 5 years **[doc]**
  ([Standalone support](https://docs.retroachievements.org/general/standalone-support.html)).
  A search snippet puts it at "50+" games **[reported]**.
- **A ROM sold on itch.io would arrive as a PC game.** Its upload carries no Windows, Linux or
  macOS trait, and a sync defaults an External game with no platform to PC (Windows) **[code]**
  ([internal/worker/tasks/sync.go:194-201](../../internal/worker/tasks/sync.go)). An RA record
  for the same game names a console, so even a title match would land on a different Platform
  **[inferred]**.
- **Most of a typical RA history is retail retro games** that no itch.io library holds
  **[inferred]**.

So the overlap is a small homebrew corner, and it is mostly free games that owned-keys does not
list **[inferred]**.

## What this means

A **design question for the maintainer**, not decided here:

- **Attach RA to itch.io's External games only.** It would enrich few games and lose most of a
  user's RA history. It would also need the PC (Windows) default above handled for ROMs.
- **Attach RA to any Game, matched by IGDB game and Platform**, whatever Storefront its Copies
  came from. It covers retail games owned physically or on any storefront.
  - It needs the same RA → IGDB title match and console → Platform table either way.
  - It must decide what happens when the user has no Game for an RA record: skip it, add it,
    or ask.
- **Keep them independent.** itch.io as a Storefront Sync, RA as whatever shape its own note's
  Q1 settles on, with no link between them.

Whichever is chosen, the itch.io work does not depend on it: an itch.io Connection and adapter
look the same in all three **[inferred]**.

## Open questions

1. Which of the three above?
2. If RA attaches to existing Games: what happens to an RA record with no matching Game?

The issue reporter could check the size of the overlap: of their RA games, how many are in
their itch.io library, and do those appear in owned-keys at all?

## Sources

- [Hash labels](https://docs.retroachievements.org/guidelines/content/hash-labels),
  [Game identification](https://docs.retroachievements.org/developer-docs/game-identification.html),
  [Standalone support](https://docs.retroachievements.org/general/standalone-support.html)
- RetroAchievements/RAWeb at `96dcf7aa53e5`: `app/Platform/Data/GameHashLabelData.php`,
  `app/Models/Game.php`, `app/Filament/Resources/GameResource/Pages/Hashes.php`,
  `public/API/API_GetGameHashes.php`
- itchio/go-itchio at `e8e075062c41`: `types.go`
- [itch.io Download keys](https://itch.io/docs/creators/download-keys)
- Nexorious (at `9a4fab6f`): `internal/worker/tasks/sync.go`
