# PlayStation Store library sync: research

What the Sony APIs the PlayStation Store sync uses return, one section per API:
[Purchased titles](#purchased-titles) for the library and [Add-ons](#add-ons) for its
Owned extras. [Games, extras and apps](#games-extras-and-apps) covers telling the games in
the library from the extras and media apps listed with them.

Markers used below:

- **[tested]**: observed with the real account.
- **[code]**: verified by reading the source at the linked commit or file.
- **[reported]**: stated by another project, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

## Purchased titles

The library comes from the purchased-titles query, `getPurchasedGameList` on Sony's GraphQL
endpoint (`/api/graphql/v1/op`), a persisted query at hash `827a423f…`. Checked 2026-12-22 for
[#2099](https://github.com/drzero42/nexorious/issues/2099) against one real account, asking for
every platform, 100 a page.

- **Size:** 552 titles over 6 pages **[tested]**.
- **Fields:** each game is a `GameLibraryTitle` with `titleId`, `name`, `platform`,
  `membership`, `productId`, `entitlementId`, `conceptId`, `isActive`, `isDownloadable`,
  `isPreOrder` and `image` **[tested]**. `conceptId` was null on every title checked
  **[tested]**. The sync reads `titleId`, `name`, `platform` and `membership`.
- **Subscription:** `subscriptionService`, which said whether a title came with PS Plus, is
  gone: it was absent on all 552 titles **[tested]**. `membership` replaced it: `PS_PLUS` on
  469 titles and `NONE` on 83 **[tested]**. The sync imports a `PS_PLUS` title as a
  subscription and any other as owned.

A second probe of the same account later that day read the purchased titles with no platform
filter and joined them to the entitlements API ([Add-ons](#add-ons)) by `entitlementId`, for
[#2103](https://github.com/drzero42/nexorious/issues/2103):

- **Only PS4 and PS5:** with no platform filter the query returned the same 552 titles, all
  PS4 and PS5. PS3, PSP and Vita games are only in the entitlements API **[tested]**.
- **Agrees with the entitlements:** every title's `entitlementId` names a game package
  (`PS4GD` or `PSGD`). `membership` matched `rewardMeta.rewardServiceType` (`PS_PLUS` and 2,
  `NONE` and 0) and `isActive` matched `activeFlag` on all 552 **[tested]**.
- **A lapsed subscription:** a title the account no longer has through PS Plus stays in the
  list, with `membership: "PS_PLUS"` and `isActive: false` **[tested]**. The account's PS Plus
  Extra lapsed on 2026-01-16 and it kept PS Plus Essential. 51 of its 469 PS Plus titles were
  inactive: 33 whose entitlement's `inactiveDate` was 2026-01-16 and 18 that ended earlier
  (2025-03-03, 2025-05-24, 2025-09-25) **[tested]**, presumably when they left the catalogue
  **[inferred]**. All 418 active PS Plus titles end on 2027-01-16, when the running Essential
  membership ends **[tested]**. The query itself carries no date.
- **Bought and inactive:** the 2 inactive titles with `NONE` were both pre-orders
  (`isPreOrder: true`) **[tested]**.
- **One game, several titles:** Ghost of Tsushima came as a PS Plus PS4 and PS5 title,
  inactive since 2026-01-16, and as a bought PS5 title (`PPSA03208_00`, `NONE`, active, no
  end date) **[tested]**. Both PS5 titles write the same Copy.
- **PS3 and Vita in the entitlements:** `rewardServiceType` still marks what came with PS Plus,
  but `activeFlag` is false on bought PS3 games too, so it does not say whether a game can
  still be played **[tested]**.

## Games, extras and apps

The purchased titles include the digital extras that came with a game, and media apps, next to
the games. None of them match on IGDB, so before
[#2100](https://github.com/drzero42/nexorious/issues/2100) they all waited in Pending review. On
the test account these included *The Art of Horizon Zero Dawn™*, *WipEout™ digital art book*,
*The Art of Detroit: Become Human™*, *Detroit: Become Human™ Digital Deluxe Soundtrack*,
*DIGITAL CONTENT VIEWER* (PS5) and *YouTube*. Checked 2026-12-22 against that account: 1,762
entitlements read with
`fields=titleMeta,gameMeta,conceptMeta,rewardMeta,drmdef,drmdef.contentType,skuMeta,productMeta,entitlementAttributes`,
and the 552 purchased titles.

### What the entitlements say

| Title | Platform | `packageType` | `featureType` | `isGame` | `productMeta.name` |
|---|---|---|---|---|---|
| The Art of Horizon Zero Dawn™ | PS4 | `PS4GD` | 3 | absent | (not checked) |
| WipEout™ digital art book | PS4 | `PS4GD` | 3 | absent | WipEout™ Omega Collection |
| The Art of Detroit: Become Human™ | PS4 | `PS4GD` | 3 | absent | (not checked) |
| Detroit: Become Human™ Digital Deluxe Soundtrack | PS4 | `PS4GD` | 3 | absent | (not checked) |
| YouTube | PS4 | `PS4GD` | 1 | absent | YouTube |
| Outlast 2 (a game) | PS4 | `PS4GD` | 3 | absent | Outlast 2 |
| DIGITAL CONTENT VIEWER | PS5 | `PSGD` | 3 | `false` | FINAL FANTASY VII REBIRTH Digital Deluxe Edition |
| Baldur's Gate 3 (a game) | PS5 | `PSGD` | 3 | `true` | (not checked) |

All **[tested]**. Each field, and why it was kept or rejected:

- **`packageType`:** rejected. An art book, a soundtrack app and YouTube are `PS4GD`, the
  package type of a PS4 game **[tested]**. Every package type on the account: 870 without one
  (PS3, PSP and Vita), `PS4GD` 397, `PSGD` 155, `PS4AC` 85, `PSTRACK` 81, `PS4AL` 57, `PS4MISC`
  42, `PSAC` 40, `PSAL` 26, `PS3MISC` 6, and one each of `PSCONS`, `PSMEDIA` and `PSSUBS`
  **[tested]**.
- **`featureType`:** rejected. 1 marks YouTube, but also free-to-play games and trials **[tested]**.
  On `PS4GD`, 389 were 3 and 8 were 1; on `PSGD`, 150 were 3, 2 were 1, 2 were 0 and 1 was 5
  **[tested]**. At 1: YouTube, DRIVECLUB™, Ghost of Tsushima, Jackal Assault, Little Nightmares,
  The Dark Pictures Anthology: Man of Medan, THE PLAYROOM VR, Warframe and War Thunder. At 0:
  Borderlands 4 and FINAL FANTASY VII REBIRTH Digital Deluxe Edition. At 5: Borderlands® 3.
- **`productMeta.contentType`:** rejected. `game` on every row checked **[tested]**.
  `gameMeta.packageSubType`, `drmDef` and `license` were empty on all four entitlements whose
  full record was read (WipEout™ digital art book, YouTube, Outlast 2, DIGITAL CONTENT VIEWER)
  **[tested]**.
- **`isGame`:** kept, for PS5 only. A top-level field of the entitlement, returned with
  `fields=titleMeta,gameMeta,rewardMeta` as
  [psnawp](https://github.com/isFakeAccount/psnawp/blob/fcd7e8334495585b5a8d7502b3b527f34f9d7777/src/psnawp_api/models/game_entitlements.py)
  models it (`isGame: NotRequired[bool]`) **[code]**. PS4 entitlements carry none **[tested]**. On `PSGD`, 151 said `true`, DIGITAL
  CONTENT VIEWER said `false`, and 3 had none: FINAL FANTASY VII REBIRTH Digital Deluxe Edition,
  Operation Tango and Borderlands 4 **[tested]**. The entitlements API takes
  `gameMetaPackageType=PSGD` to list only PS5 games, as psnawp's client asks for it **[code]**,
  and the test account's answer to it held DIGITAL CONTENT VIEWER as the one `false` **[tested]**.
- **`productId` in the purchased list:** rejected. An extra's `productId` names the game it came
  with, but so does a PS4 copy that came with a PS5 purchase. 112 of the 552 titles have a
  `productId` naming another title ID: the art books, the soundtrack and DIGITAL CONTENT VIEWER,
  and also many real games, mostly PS4 copies of a PS5 purchase **[tested]**.

The sync joins an entitlement's `titleMeta.titleId` to a purchased title's `titleId`. It holds
for DIGITAL CONTENT VIEWER: it has a title ID of its own (`PPSA13290_00`), and the sync of the
test account left out it alone **[tested]**. A title is still only left out when every PS5 game
entitlement with its title ID says `false`, so two entitlements sharing a title ID cannot drop a
game.

The purchased list held 552 entries but 550 title IDs: two PS5 titles are listed twice under one
title ID with two names, Borderlands 4 (`Borderlands®4` and `Borderlands 4`) and FINAL FANTASY
VII REBIRTH (with and without "Digital Deluxe Edition") **[tested]**. The sync stores one game per
title ID, so the account's sync stored 549 games.

### Names

[chiaki-ng](https://github.com/chiaki-ng/chiaki-ng-core/blob/4aa05cc0f7e51ffd00f549a428f452a43a15d2d9/src/core/catalog/model/list/title_name.cpp)
(an open-source PlayStation Remote Play client) reached the same conclusion: it recognises a
digital extra by its name, an art book, a title starting "the art of ", a soundtrack, a content
viewer or bonus content **[code]**.

### The two rules

Applied by the PlayStation Store and Microsoft Store syncs:

- **The storefront says a title is not a game: it is left out.** The sync never stores it. On
  PlayStation, a PS5 title whose game entitlements all say `isGame: false`; a title with no
  `isGame` is not left out for that reason, and when the entitlements cannot be read no title
  is. On Microsoft Store, the product kind and demo checks. A title stored by an earlier sync
  and now left out is listed once under "Removed from storefront", like any title that leaves
  the library.
- **The name says a title is not a game: it is skipped, but only when the sync finds no IGDB
  match for it.** A title that matches is imported as usual, so a game such as *art of rally* is
  never caught. The words: add-on or addon, dlc, soundtrack, art book or artbook, season pass,
  expansion pass, friend's pass, demo and content viewer, anywhere in the title; "The Art of"
  only at its start; and media apps (YouTube, Netflix, Spotify, Disney+, Prime Video, Amazon
  Prime Video, Twitch, Crunchyroll, Plex, Apple TV, Media Player) only as the whole title. Case
  and ™/® are ignored. The Skip is the one a user makes; a title that already has a Decision is
  never touched, and one the user unskipped is not skipped again.

## Add-ons

Can a PlayStation Store sync import the add-ons (DLC and expansions) an account owns, as asked
in [#2076](https://github.com/drzero42/nexorious/issues/2076)? Gathered 2026-12-21 from the
projects named below and tried against a real PSN account with PS4 and PS5 purchases, PS Plus
games and add-ons bought for games owned on disc.

### Summary and recommendation

**Feasible.** Sony's entitlements API lists everything the account holds, add-ons included, and
answers with the access token the sync already gets from the stored NPSSO sign-in **[tested]**.
It cannot tell an expansion from a costume or an unlock key, and most of what it lists for a
game is the latter. So:

- **Sony says what the account owns; IGDB says which of it is DLC.** An add-on is imported
  only when it matches a DLC or expansion IGDB links to its parent game. Everything else is
  left out without going to review.
- **No second store query.** The PS Store's own product classification was tried and rejected
  ([The store classification](#the-store-classification-rejected)).
- **A parent the account does not own digitally is found by name.** Add-ons bought for a disc
  copy, a free-to-play game or another release of a game have no parent game in the sync, so
  the parent is searched for on IGDB by the name the entitlement gives.

### The entitlements API

`GET https://m.np.playstation.com/api/entitlement/v2/users/me/internal/entitlements`, with
`Authorization: Bearer <access token>`, as
[andshrew/PlayStation-Entitlements](https://github.com/andshrew/PlayStation-Entitlements/blob/HEAD/scripts/psn-entitlements.sh)
uses it **[code]**. That script signs in with the same OAuth client and scope
(`psn:mobile.v2.core psn:clientapp`) as the `go-psn-api` library our sync uses **[code]**, and
the token our `Client.Authenticate` returns is accepted **[tested]**.

- **Paging:** `limit` (at most 500) and `offset`; each page carries `totalResults` **[tested]**.
- **Fields:** the `fields` parameter adds blocks to each entitlement. `titleMeta,gameMeta,rewardMeta`
  is all the sync needs; `drmdef` alone makes a page of 500 about 850 KB **[tested]**.
- **Size:** the test account had 1,762 entitlements, from PS3 to PS5 **[tested]**.

#### What an entitlement says

| Field | Meaning |
|---|---|
| `id` | The entitlement's own id, e.g. `EP1001-PPSA01463_00-BL3DLC1…`. It contains the parent's title ID, so keying an add-on by title ID would merge it into its game **[tested]** |
| `entitlementType` | 5 for PS4 and PS5; 1–3 for PS3, PSP and Vita, which have no package type **[tested]** |
| `gameMeta.packageType` | What it is (below) **[tested]** |
| `gameMeta.packageSubType` | `MISC_THEME` or `MISC_AVATAR` on a `PS4MISC` **[tested]** |
| `titleMeta.titleId`, `titleMeta.name` | The parent game's title ID and name **[tested]** |
| `activeFlag` | False once it expired, e.g. PS Plus content after the membership lapsed **[tested]** |
| `rewardMeta.rewardServiceType` | 2 on what came with PS Plus: on the test account every such item's `inactiveDate` was 20 minutes after the membership's end; bought items had 0 and no `inactiveDate` **[tested]** **[inferred]** |
| `entitlementAttributes[].platformId` | `ps4` or `ps5`; always matched the package type's platform **[tested]** |

The package types seen **[tested]**:

| Package type | What it is | Imported |
|---|---|---|
| `PS4GD`, `PSGD` | A PS4 or PS5 game | No: games come from the purchased-games query |
| `PS4AC`, `PSAC` | Add-on content with data: expansions, episodes, item packs | Candidate |
| `PS4AL`, `PSAL` | An add-on licence: an unlock key, often a costume or a pack, sometimes an expansion (Destiny 2: Beyond Light) | Candidate |
| `PS4MISC`, `PS3MISC` | A theme or avatar | No |
| `PSCONS` | A consumable; a season pass was one. Its content arrives as add-ons of its own | No |
| `PSTRACK` | A tracking record (a pre-order, a cross-gen title, the PS Plus membership) | No |
| `PSSUBS`, `PSMEDIA` | The subscription and media apps | No |

A PS4 and a PS5 copy of an add-on are two entitlements with different ids and parents (the
PS4 and the PS5 title ID) **[tested]**.

#### What the candidates are

The test account had 205 active candidates next to 499 games. A minority were expansions or
DLC IGDB lists (Horizon Forbidden West: Burning Shores, Final Fantasy XVI's two expansions,
Borderlands 3's campaign DLC). Most were costumes, recolours, weapon and item packs, unlock
keys ("… Content 3 License", "Multiplayer Base Install", "FULLGAMEUNLOCK") and the episodes of
episodic games **[tested]**. Nothing in an entitlement separates the two **[tested]**.

About 10 of them belonged to a game the account did not own digitally: a game owned on disc
(Tiny Tina's Wonderlands), a free-to-play game (Destiny 2) and a game owned under another
release's title ID (Until Dawn) **[tested]**.

### The store classification (rejected)

The PS Store's public GraphQL answers `metGetProductById` (a persisted query, hash
`a128042177bd93dd…`, published by
[go-playstation-store](https://pkg.go.dev/github.com/whagency/go-playstation-store/v1/constants))
without a sign-in, with `topCategory`, `subType` and `storeDisplayClassification` for a product
**[tested]**. For the test account's 247 add-on, theme and consumable entitlements:

- 149 had no store product ("There is no required storefront for this product"): the themes,
  the PS4 data packages of products sold as one licence, the Hitman locations, the unlock keys
  **[tested]**.
- `LEVEL` (44) held most real DLC and the episodes; `EPISODE` held Final Fantasy XVI's
  expansions; but Destiny 2: Beyond Light was `OTHER` and DREDGE's Blackstone Key `ITEM`, the
  classes of the cosmetics **[tested]**.

It was rejected: half the add-ons have no class, publishers classify inconsistently, and it is
a second persisted-query hash, which breaks whenever Sony redeploys the store with a changed
query **[reported]**. IGDB's list of a game's DLC does the same job from data the sync already
relies on.

### Other sources

- [psn-client-ruby](https://github.com/SirNicholas/psn-client-ruby) describes the entitlements as
  "the complete ownership ledger down to DLC and free claims", unlike the games-only purchased
  list **[reported]**.
- [completed-games-tracker-fastapi#191](https://github.com/barryjj/completed-games-tracker-fastapi/issues/191)
  rejected entitlements and detects add-ons from trophy groups, which cannot tell paid DLC from
  free updates **[reported]**.
