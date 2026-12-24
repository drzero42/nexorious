# PlayStation Store library sync: research

What the Sony APIs the PlayStation Store sync uses return. [Identifiers](#identifiers)
defines the IDs and names Sony gives a game and how they relate; read it first. Then one
section per API: [Purchased titles](#purchased-titles) for the library and
[Add-ons](#add-ons) for its Owned extras. [Games, extras and apps](#games-extras-and-apps)
covers telling the games in the library from the extras and media apps listed with them.

Markers used below:

- **[tested]**: observed with the real account.
- **[code]**: verified by reading the source at the linked commit or file.
- **[reported]**: stated by another project, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

## Identifiers

Sony gives a game four kinds of ID and four names. Checked 2026-12-24 for
[#2131](https://github.com/drzero42/nexorious/issues/2131) against the same account: its 552
purchased titles joined by `entitlementId` to its 1,762 entitlements, read with
`fields=titleMeta,gameMeta,conceptMeta,rewardMeta,skuMeta,productMeta,entitlementAttributes`.
All 552 joined **[tested]**.

### The IDs

| ID | Example | What it names |
|---|---|---|
| Title ID | `PPSA03208_00` | One build of a game: the application a console installs, for one platform |
| Product ID | `EP9000-PPSA05031_00-GHOSTDCPS5PSPLUS` | One thing the store sells or grants: an edition, a bundle, a PS Plus version, an add-on |
| Entitlement ID | `EP9000-CUSA32709_00-GHOSTSHIP0000000` | One licence the account holds, for one title or add-on |
| Concept ID | `235227` | The store's group of everything that belongs to one game |

- **Title ID:** `CUSA` on every PS4 title (397) and `PPSA` on every PS5 title (155)
  **[tested]**. The purchased list is a list of titles: 552 entries, 550 title IDs. It is the
  sync's External ID. A title is a build, not a purchase: the store's page of the product
  *Ghost of Tsushima: Legends* (`EP9000-PPSA03208_00-GHOSTSHIP0000000`) lists
  *Director's Cut* (`…-GHOSTDIRECTORPS5`) under the same title ID, so both products install
  `PPSA03208_00` **[tested]**. The PS Plus version of a game can be a title of its own
  (`PPSA05031_00`, next to the sold `PPSA03208_00`) **[tested]**. One game's title IDs differ
  by region: the US store sells the same PS5 game as `PPSA02225` **[tested]**.
- **Product ID:** a region and publisher (`EP` Europe on 540 of the 552, `UP` US on 7, `JP`
  Japan on 4, `IP` on 1 **[tested]**, then four digits),
  a title ID, and a label of 16 characters. The title ID in it is the product's own, not
  always the title it grants. Every product ID has a public page,
  `store.playstation.com/<locale>/product/<product ID>`, whose title was the product's name
  on the three checked **[tested]**. A SKU ID is a product ID with a suffix (`-E001` to
  `-E008`, one `-E00D`) **[tested]**; nothing uses it.
- **Entitlement ID:** has the shape of a product ID. On a game entitlement its title ID was
  the title it unlocks on all 552 **[tested]**. The entitlement's `productId` is the product
  that granted it, and equals the purchased list's `productId` on all 552 **[tested]**:
  - 328 titles: the product ID is the entitlement ID. The product is the game itself.
  - 112 titles: another label under the same title ID. 94 of them came with PS Plus
    (*Ghost of Tsushima DIRECTOR'S CUT (PlayStation Plus)*); the rest are editions and
    bundles (*The Yakuza Remastered Collection* for YAKUZA 3, *FINAL FANTASY XVI COMPLETE
    EDITION*, *DREDGE - Digital Deluxe Edition*) **[tested]**.
  - 112 titles: a product of another title ID. 96 are the PS4 copy that came with a PS5
    product. The other 16: 5 extras (art books, a soundtrack, DIGITAL CONTENT VIEWER), 7
    PS4 games whose product is a PS3 or Vita one (`NPEJ…`, `PCSB…`), 2 PS5 games whose
    product is a PS4 one, and 2 games that came in a collection **[tested]**.
- **Concept ID:** in the entitlement, `conceptMeta.conceptId`. The purchased list's own
  `conceptId` is null. Every PS4 and PS5 game entitlement had one, and it equalled the
  concept the catalog API (`/api/catalog/v2/titles/<title ID>/concepts`) answers for the
  title on all 551 entries the sync stored **[tested]**. Of the other entitlements, every
  PS4 and PS5 add-on, PS4 theme and consumable had one, and 79 of the 81 tracking records;
  730 of the 870 PS3, PSP and Vita entitlements had none **[tested]**. The number is the same in every region: the en-us and
  en-gb store pages of one concept show the same game **[tested]**. It is the Store ID
  IGDB keeps store records of.

The 550 titles belong to 444 concepts **[tested]**: 289 concepts hold one PS4 title, 50 one
PS5 title, 98 a PS4 and a PS5 title, and 7 something else. Those 7 hold a game listed
twice under one title ID (Borderlands 4, FINAL FANTASY VII REBIRTH), a game with its art
book or soundtrack (Horizon Zero Dawn, Detroit: Become Human, WipEout), two PS4 titles and
a PS5 title of one game (Sackboy), and Ghost of Tsushima's three titles. So a concept does
not say which platform, which edition or even whether a title is the game.

### The names

Each title comes with four names:

| Name | Field | What it names |
|---|---|---|
| Library name | the purchased list's `name`, and the entitlement's `gameMeta.name` (equal on all 552 **[tested]**) | The build, as its package names itself. Often the game's short name |
| Title name | `titleMeta.name` | The build, as the catalogue names the title ID |
| Product name | `productMeta.name` | The product that granted the copy: the edition, bundle or PS Plus version |
| Concept name | `conceptMeta.name` | The concept |

`productMeta.name` is the name of the granting product (the entitlement's `productId`), not
of the entitlement: YAKUZA 3's is *The Yakuza Remastered Collection* **[tested]**.

| Title ID | Library name | Title name | Product name | The concept's game on IGDB |
|---|---|---|---|---|
| `PPSA05031_00` (PS Plus) | Ghost of Tsushima | Ghost of Tsushima DIRECTOR'S CUT | Ghost of Tsushima DIRECTOR’S CUT (PlayStation Plus) | Ghost of Tsushima: Director's Cut |
| `PPSA03208_00` (bought) | Ghost of Tsushima | Ghost of Tsushima DIRECTOR’S CUT | Ghost of Tsushima: Legends | Ghost of Tsushima: Director's Cut |
| `PPSA01951_00` | Control Ultimate Edition | Control: Ultimate Edition | CONTROL Ultimate Edition | Control: Ultimate Edition |
| `CUSA11454_00` | Control | Control | CONTROL Ultimate Edition | Control: Ultimate Edition |
| `CUSA15360_00` | YAKUZA 3 | Yakuza 3 Remastered | The Yakuza Remastered Collection | Yakuza 3 Remastered |
| `CUSA00690_00` | Gauntlet™ | Gauntlet: Slayer Edition | Gauntlet: Slayer Edition | Gauntlet: Slayer Edition |
| `PPSA01735_00` | Planet Coaster | Planet Coaster: Console Edition | Planet Coaster: Console Edition | Planet Coaster: Console Edition |
| `CUSA05716_00` | Rise of the Tomb Raider | RISE OF THE TOMB RAIDER | Rise of the Tomb Raider: 20 Year Celebration | Rise of the Tomb Raider: 20 Year Celebration |
| `CUSA07708_00` | Monster Hunter World: Iceborne | MONSTER HUNTER WORLD | MONSTER HUNTER: WORLD™ | Monster Hunter: World |
| `CUSA10211_00` | Horizon Zero Dawn™: Complete Edition | Horizon Zero Dawn™ Complete Edition | Horizon Zero Dawn™ Complete Edition | Horizon Zero Dawn |
| `PPSA08668_00` | FINAL FANTASY VII REBIRTH | FINAL FANTASY VII REBIRTH | FINAL FANTASY VII REBIRTH Digital Deluxe Edition | Final Fantasy VII Rebirth |
| `CUSA11593_00` | Farming Simulator 19 | Farming Simulator 19 | Farming Simulator 19 | Farming Simulator 19: Premium Edition |
| `CUSA10872_00` | Shadow of the Tomb Raider | SHADOW OF THE TOMB RAIDER | Shadow of the Tomb Raider | Shadow of the Tomb Raider: Definitive Edition |
| `CUSA01222_00` | STREET FIGHTER V | STREET FIGHTER 5 | Street Fighter V | Street Fighter V: Champion Edition |
| `CUSA00404_00` | Mercenary Kings | MERCENARY KINGS | Mercenary Kings | Mercenary Kings: Reloaded Edition |
| `PPSA02154_00`, `CUSA12779_00` | Little Nightmares II | Little Nightmares II | Little Nightmares II PS4 & PS5 | Little Nightmares II: Enhanced Edition |
| `PPSA02177_00`, `CUSA20464_00` | Tony Hawk's™ Pro Skater™ 1 + 2 | Tony Hawk's™ Pro Skater™ 1 + 2 | Tony Hawk's™ Pro Skater™ 1 + 2 - Cross-Gen Deluxe Bundle | Tony Hawk's Pro Skater 1+2 |

All **[tested]**. What they show:

- **The library name can leave out what the build is.** The title name of YAKUZA 3 says
  Remastered, of Gauntlet™ Slayer Edition, of Planet Coaster Console Edition, of Ghost of
  Tsushima Director's Cut.
- **The library name can say more than the build's game.** *Monster Hunter World: Iceborne*
  is the base game's title; its title and product names are the base game's. An update
  renamed the build **[inferred]**.
- **The product name is the only one that names the edition bought when the build is
  shared.** The PS4 *Control* is the base game's title, granted by *CONTROL Ultimate
  Edition*; *Rise of the Tomb Raider* was sold as *20 Year Celebration*.
- **The product name carries words that are not the game's.** *PS4 & PS5*,
  *(PlayStation Plus)*, *Cross-Gen Deluxe Bundle*, *Season Pass* (the Telltale seasons), and
  the name of a collection the game is one part of.
- **A copy can be less than its build.** The bought PS5 Ghost of Tsushima is the standalone
  *Legends* multiplayer mode: the Director's Cut build with a Legends licence
  **[inferred]** from the product's name and its store page.
- **IGDB pins a concept to one game, and it can be an edition no name carries.** Premium,
  Definitive, Champion, Reloaded and Enhanced Edition above. It can also be the base game
  when every name carries an edition (Horizon Zero Dawn, FINAL FANTASY VII REBIRTH).

How often each name is the concept's game's title, for the 527 titles whose concept IGDB
pins to one game (compared after the title search's normalising, `matching.NormalizeTitle`)
**[tested]**:

| Name | Titles where it equals the game's title |
|---|---|
| Library name | 479 |
| Title name | 450 |
| Product name | 367 |
| At least one of the three | 502 |
| None | 25 |

The 25 are: a numeral or spelling written another way (*Alan Wake 2* and *Alan Wake II*,
*Sonic Colours* and *Sonic Colors*, *1 + 2* and *1+2*), 10 titles; a subtitle only IGDB has
(*Galak-Z: The Dimensional*, *Batman: The Telltale Series*), 2; an edition only IGDB names
(the five above, Little Nightmares II twice), 6; an edition or extra only Sony names
(Horizon Zero Dawn's Complete Edition and art book, Detroit's art book and soundtrack,
*Invisible, Inc. Console Edition*), 5 (IGDB keeps a *Horizon Zero Dawn: Complete Edition*
of its own; none was looked for of Invisible, Inc.); and *BioShock Legacy Collection* and
the bought Ghost of Tsushima.
The title search's fuzzy score cannot tell these apart: the library name against a game
with a subtitle or an edition added scores 0.88 whichever it is (*Galak-Z: The Dimensional*
and *Farming Simulator 19: Premium Edition* alike) **[tested]**.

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
