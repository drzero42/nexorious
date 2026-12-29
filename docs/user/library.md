---
sidebar:
  order: 2
---

# Your library

## Adding games

Go to **Add Game** and search for a title, or for another name IGDB lists for the game, such as "gta 6". Results come from IGDB, so you get the canonical name, cover art, and details without typing them yourself. Each result tells you whether the game is already in your library or wishlist, so you don't add duplicates.

Above the results, choose what the search shows: **Games** leaves out DLC, expansions, packs, mods and updates; **DLC** shows only DLC and expansions; **All** shows everything. The search starts on **Games** every time. When **Games** or **DLC** finds nothing, the search offers to show all results. The match dialog of a sync or import has the same choice. An `igdb:` lookup ignores the choice.

If the title results don't surface the right game, you can search by **IGDB ID** instead. To find a game's ID, go to igdb.com and search for it there; open its page, and you'll find an **"IGDB ID: nnnnn"** field listing the number. Copy that number (not the page URL) and paste it into the Nexorious search box. A bare number looks the game up by ID *and* searches by title, so a game whose name is itself a number still turns up; prefix it with `igdb:` (for example `igdb:1020`) to match only that exact ID. The same trick works in `nexctl` — just pass the ID to `game add`.

Pick a game and you'll see a preview — cover, developer, release date, the platforms IGDB knows about, and rough time-to-beat estimates. From here you:

1. Choose whether it goes to your **library** (a game you own) or your **wishlist** (one you want).
2. Pick the **platforms** you have it on. You can select more than one, and optionally note the storefront for each (for example Steam, GOG, or a physical copy).
3. Optionally fill in ownership details there and then — how you own it, when you got it, and hours played — or leave that for later.

Add it, and it lands in your collection. If a game genuinely isn't in IGDB you won't be able to add it by search; in practice almost everything is there.

## Viewing and editing a game

Click any game to open its page. You'll see the cover, the metadata pulled from IGDB (publisher, genres, release date, game modes, and so on), a link to its IGDB page, your play status and rating, and a row for each platform you own it on — including any direct links to the game's page on the storefronts you bought it from.

Press **Edit** to change your own details:

- **Play status** — where you are with the game (see below).
- **Rating** — your personal score, one to five stars.
- **Loved** — mark a game as a favourite.
- **Copies** — add or remove copies of the game. Each copy is one platform, and optionally the storefront you got it from; for each one set how you own it (owned, borrowed, rented, via a subscription, or no longer owned), the date you acquired it, and hours played. When you choose a platform, the ones IGDB lists for the game come first. A headset counts as the platform it belongs to, so a PlayStation VR game goes on PlayStation 4. You're offered [the platforms you choose to see](getting-started.md#platforms). Hours for a synced Steam game are filled in from Steam and can't be edited by hand.
- **Tags** — attach your own labels, creating new ones inline as you go.
- **Notes** — free-form notes, with basic formatting.

Total hours played is shown as the sum across all your copies, so you don't add it up yourself.

### DLC and expansions

A game's DLC and expansions are games of their own on IGDB, so you add one like any game, and it gets its own play status, copies, tags and notes. A game's page lists the DLC you've added, or wishlisted, as cards under **DLC & expansions**; each shows its play status and opens its page. A DLC's page links back to the game it belongs to.

To find a game's DLC, use **Add DLC** on its page. It looks the game's DLC and expansions up on IGDB, marks the ones you already have, and adds the others like any game. When you own the game on one of the DLC's platforms, that copy is ticked for the DLC, in the platform's own store if your copy is physical; with several copies, you tick where you have the DLC. Cosmetic packs, ports and mods aren't listed, and episodes count as games of their own. The button is shown only on a game IGDB lists DLC for, and only with IGDB. A game's metadata refresh notices DLC released after you added it, so the button appears within a day of IGDB listing the game's first DLC.

To remove a game entirely, use the **Remove** button on its page.

## Tracking your progress

Nexorious is as much about working through your backlog as cataloguing it. The main tracking tools are:

- **Play status** — where you are with a game. Use whichever values make sense to you; the nine options mean:
  - *Not Started* — owned but not yet started.
  - *In Progress* — currently playing, for the first time.
  - *Completed* — finished the main story.
  - *Mastered* — finished the main story **and all side quests**.
  - *Dominated* — Mastered **and** earned every trophy/achievement (100%).
  - *Shelved* — on hold, but you intend to return to it later.
  - *Dropped* — stopped playing, whether you gave up or the game has no end (a multiplayer or live-service game you've left).
  - *Not Interested* — a game you own but never mean to play, such as a free claim or part of a bundle. It's hidden from the library unless you pick it in the play status filter, and it doesn't count towards your Pile of Shame or completion rate. If its playtime goes up later, it moves to *In Progress*.
  - *Replaying* — playing a game through again. When you finish, set it back to *Completed*, *Mastered* or *Dominated*. If you stop partway, set it back to the status it had before rather than *Dropped*, so the record that you beat it stays. A game you'd like to replay some day goes in a [pool](planning.md) instead.
- **Rating** — your own one-to-five-star score, separate from the IGDB community rating shown alongside it.
- **Hours played** — tracked per platform, and summed for you.
- **Achievements** — how many of a game's achievements you've unlocked, out of how many there are, filled in by a [sync](sync.md) from a storefront that reports them (Steam, Epic Games Store, PlayStation Store, where they are your trophies, and Microsoft Store). When you have a game from several storefronts, the copy with the highest share unlocked counts; the counts are never added together, since each storefront has its own list. A game no sync has counts for shows none, which isn't the same as 0%.
- **Loved** — a simple favourite flag you can filter on.
- **Notes** — anything you want to remember about a game.

## Finding games in your library

The **Library** page is built for digging through a large collection. At the top you have a [search box](#searching-by-title), a sort control with a direction toggle, and a switch between grid and list views.

You can filter by play status, ownership status, platform, and whether a game is loved, and open a "more filters" section for storefront, genre, game mode, theme, player perspective, tags, and [pools](planning.md#seeing-pools-from-the-library). Combine as many as you like; a clear-filters control resets them. The platform filter lists [the platforms you choose to see](getting-started.md#platforms), and the storefront filter the storefronts that go with them. Large collections are paged, and you can choose how many games to show at once.

The library shows only games until you change the games and DLC filter: pick **DLC only** to see your DLC, or **Games and DLC** to see both. The DLC you've added still shows on its game's page.

IGDB often has a game more than once: the original and its Game of the Year edition, ports to other platforms, re-releases. Each of these versions you have is its own game in your library, with its own play status, copies and notes. Turn on **Show each game once** in the filters to list a game you own in several versions once, marked with how many versions you own. Your other filters apply first, so filtering on *Not Started* shows a game by a version you haven't started. Selecting all selects only the games listed, and your stats still count every version. A game's page lists your other versions of it. Remakes and remasters are games of their own: a game's page lists the ones you own, and a remake's page links to the game it remakes, or to that game's IGDB page when you don't own it. Games added before this was recorded are grouped after their next metadata refresh.

The **Achievements** filters find games by their achievement counts: **Games with achievements**, a range of achievements missing, and a range of the percentage unlocked, each end included. The shortcuts fill them in: **100%** (no achievements missing), **Almost there** (1 to 5 missing) and **Barely started** (10% or less). Any of them leaves out games without achievement counts. Sort by **Achievements (%)** or **Achievements Missing** to bring the games nearest 100% to the top or bottom; games without achievement counts come last either way. In the list view, the **Achievements** column shows how many you've unlocked out of the total, and its header sorts by the percentage. With **Show each game once** on, a game is listed by the version that matches, so **100%** shows the version you finished.

Games marked *Not Interested* are hidden until you pick that status in the play status filter; pick it alone to see only those games, or alongside other statuses to see them together.

Selecting several games at once lets you act on them together — change their play status or remove them in bulk — which saves a lot of clicking when tidying up.

### Searching by title

The search box finds games by title. It ignores case, accents, punctuation and spaces, and takes your words in any order: "pokemon" finds *Pokémon*, "spider man" and "spiderman" both find *Spider-Man*, and "baldurs gate" finds *Baldur's Gate*. Special letters are found by their plain spelling: *ø* by "o", *æ* by "ae", *ł* by "l" and *ß* by "ss". Numbers and Roman numerals find each other from 2 to 20: "baldurs gate 3" finds *Baldur's Gate III*. Every word has to be in the title.

It also finds games by your notes. There, what you type has to appear exactly as one phrase, though capitals don't matter.

Titles match the same way in a [pool's filter](planning.md), in the [Command menu](getting-started.md#the-command-menu), in `nexctl`, and for an [AI agent](ai-chats.md).

## Library health

**Library Health** runs a set of checks over your collection and lists the games whose data looks wrong or out of date. Nothing is changed until you say so. **Refresh** runs the checks again.

The checks come in two tiers:

- **Inconsistencies** — data that is wrong and probably needs fixing. The Library Health entry in the sidebar shows a badge with how many games these checks flag.
- **Smells** — data that looks out of date or incomplete. It might be worth updating, but it isn't wrong.

| Check | Tier | What it flags | Auto-fix |
|---|---|---|---|
| Storefront-less platform | Inconsistency | A copy that doesn't say which storefront it's from | — |
| Orphan game | Inconsistency | A game in your library with no copies | — |
| Wishlisted yet owned | Inconsistency | A game still on your wishlist that is already in your library | Takes it off the wishlist |
| Missing ownership status | Inconsistency | A copy that doesn't say whether you own it, borrowed it, and so on | — |
| Impossible acquired date | Inconsistency | A date you got the game that is in the future, or before the game was released | — |
| Invalid storefront for platform | Inconsistency | A copy whose platform and storefront don't go together, like a PlayStation game on Steam | — |
| Matched to another game than its store | Inconsistency | A storefront entry matched to another game than the one its store's ID names, another version of it included | — |
| Played but "not started" | Smell | A game marked **Not Started** that has playtime | Sets it to **In Progress** |
| In progress but never touched | Smell | A game marked **In Progress** with no playtime | Sets it to **Not Started** |
| 100% achievements but not Dominated | Smell | A game with every achievement unlocked that is marked **Not Started**, **In Progress**, **Completed**, **Mastered** or **Shelved**. A game without achievement counts is never flagged | Sets it to **Dominated**, which also takes it out of its [pools](planning.md), unless it was **Completed** or **Mastered**: those left their pools already, and one you added back stays |
| Unrated after beating | Smell | A game you beat (**Completed**, **Mastered** or **Dominated**) that has no rating | — |
| Unfinished DLC | Smell | A game you beat with DLC in your library that you haven't finished (**Not Started**, **In Progress**, **Shelved** or **Replaying**). DLC you **Dropped** or are **Not Interested** in, DLC on your wishlist and DLC you haven't added never count | — |

Open a check to see the games it flags. For a check with an auto-fix, **Apply** fixes one game, and **Apply to all** fixes every game the check flags. A check without one leaves the fix to you: open the game and edit it.

**Matched to another game than its store** lists storefront entries rather than games: a game with a Steam and a GOG entry its stores disagree with shows twice. A sync looks up each game's store ID in IGDB, and this check compares what it found with your match; it never asks IGDB itself, so a new answer shows after the next sync. IGDB often links a store's ID to the original game when what you have is another version of it. The check leaves such an entry out when the store's own name for it says it is the version you matched: "Borderlands GOTY" matched to *Borderlands: Game of the Year Edition* isn't flagged. A store's ID can be wrong or out of date, so the check only asks. **Use the store's game** matches that entry, and no other edition of it, to the store's game, as matching it on its storefront's sync page does. If the game it was matched to would be left with no copies, you choose whether to keep it.

If a flagged game is how you want it, **Ignore** it. That check stops flagging the game; the other checks still look at it. For **Matched to another game than its store**, Ignore covers the one storefront entry, until a later sync finds its store names yet another game. **Show ignored** lists the games you've ignored for a check, and **Restore** makes the check flag a game again.

The same works from the command line with [`nexctl doctor`](nexctl.md#the-everyday-commands), and from an AI chat or agent through the `library_smells_*` tools (see [Connecting AI chats and agents](ai-chats.md)).

## Wishlist

The **Wishlist** holds games you want but don't own. Add a game to it the same way you add to your library — just choose "wishlist" as the destination on the add screen.

A wishlisted game's page can [track its price](#tracking-prices) for you, and links to a search for it on IsThereAnyDeal (PC) and PSprices (console, in the deal region set in your profile). When you do buy it, open the game and use **Move to library**. Tick the platform(s) you got it on: the ones IGDB lists for the game come first, with the rest under **Other platforms**, and a game IGDB lists no platforms for shows them all. As when adding a game, you can note the storefront of each copy, and under **Ownership & playtime** how you own it, when you got it and your hours played. Confirm, and the game moves across. Games also leave your wishlist automatically if they turn up in a storefront sync — once you own it, it's no longer something to want.

### Tracking prices

Nexorious can follow the price of a wishlisted game on Steam, GOG, the Microsoft Store, the Nintendo eShop, the PlayStation Store, the Epic Games Store and itch.io and [notify you](notifications.md) when it is cheap enough. It asks the stores themselves, so no price site learns what you want to buy.

Open the game and choose **Track prices**. The first time, a dialog asks for two things:

- your **deal region**, the country whose prices you see
- the **minimum discount** worth telling you about, which you can change for each game

The game is followed on the platforms and storefronts its page shows. Those are your defaults until you choose others for that game.

You set your default platforms, storefronts and minimum discount in your profile, under **Price tracking**, where you also choose how often prices are checked: every hour, daily, weekly or only by hand. The default platform is PC (Windows) and the default storefronts are all those Nexorious can follow prices on, including ones added later, until you choose your own. New defaults apply to the games you track from then on.

Nexorious then looks for the game on those storefronts. When it is sure of the product, it follows it at once. Otherwise the page shows **Choose a product**: pick one or more, such as the standard and the deluxe edition. **Find a product** opens the same list at any time, and can search with other words. A storefront without the game is shown as **Not found**, with a **Search** in case it goes by another name there.

For each product the page shows the last price, the discount, when it was checked, and whether it is on target. A product is on target when it has at least the game's **minimum discount**, or costs no more than the **maximum price** you set for it. Either is enough.

- **Wanted on** — the platforms you want this game on. They start as your default; **Change** chooses others for this game, tracked or not. Only products for one of them are followed. Steam, GOG and Epic Games Store games count for Windows, Mac and Linux alike, and a game you want only on a console isn't followed on any of them. An itch.io game with a download for one of the three counts for all of them too, and one you can play in the browser counts for Web browser; one with neither, such as an Android-only game, isn't offered. The Microsoft Store sells games for Windows, Xbox One and Xbox Series X/S, some of them as separate products, and its PC games count for Windows only. A Nintendo Switch game counts for Switch 2 as well, which plays it, but a Switch 2 game or Nintendo Switch 2 Edition counts for Switch 2 only. The PlayStation Store says of each product whether it is for PS4, PS5 or both; a PS4 product doesn't count for PS5.
- **Buy from** — the storefronts to follow this game on. They start as your default too, and **Change** chooses others for this game, tracked or not. Nexorious looks for the game first, and you can only choose a storefront that has it. If you leave one out, the products you followed there go, with their maximum prices.
- **Check now** — checks all your tracked games, without a notification. It is on your Wishlist page too, once you track a game.
- **Not sold in your region** and **Not yet released** — the product is still followed, and pre-order prices count.
- **No longer sold** — the store has withdrawn the product. Remove it, or find another one.
- **Stop tracking** — drops the followed products and their maximum prices.

Your **Wishlist** page shows each tracked game's best price, with the discount, the storefront and, when it isn't the standard one, the edition. A product on target goes before one that isn't; after that the best price is a free one, then the lowest. Prices in different currencies aren't converted, so between those the highest discount wins. A game without a price says why, such as **Choose a product** or **Not sold in your region**: open it to sort that out. **Only games on target** shows just the games you can buy at your price.

**Track all**, on the same page, starts tracking every game on your wishlist that isn't tracked yet, with your defaults, or the platforms and storefronts you chose for a game. If you haven't set up price tracking, you're asked for your defaults first. The stores limit how fast Nexorious may ask them, so a long wishlist can take hours. You can leave the page and come back to see how far it is, or cancel it, which keeps the games tracked so far. Games you already track are left as they are. When it is done, you get one notification of the newly tracked games that are already on target, if there are any.

The **Nintendo eShop** can be followed when your deal region is one of these. In any other, nothing is found there:

- Europe, except countries where Nintendo has no eShop or has stopped selling, such as Ukraine and Russia
- Australia, New Zealand, South Africa and Israel
- the US, Canada, Mexico, Brazil, Argentina, Chile, Colombia and Peru
- Japan, where season passes and games sold as a set with their DLC aren't found, and many games only by their Japanese title

The **PlayStation Store** can be followed in every deal region with a store. Nothing is found there in China, Georgia, Iraq, Kazakhstan, Pakistan, the Philippines and Vietnam, which have none Nexorious can ask, or in Russia, where it has stopped selling. In some countries, such as Japan and South Korea, some games are found only by their local title. The price is the one anybody can buy at: prices that need PlayStation Plus, EA Play, Ubisoft+ or another subscription are ignored, and a game you can only get with one isn't found.

The **Epic Games Store** can be followed in every deal region, whether or not you have connected your Epic account. A game that isn't for sale yet shows no price, unless you can buy it in advance.

**itch.io** can be followed in every deal region, whether or not you have connected your itch.io account. It has one price for everyone, in the currency the game's creator chose, so your deal region changes nothing there. A name-your-own-price game without a minimum shows as free, and one with a minimum at that minimum. A pre-order shows its price like a released game. itch.io's own search leaves out some games, often small ones, and Nexorious can't find those.

On the Nintendo eShop, the PlayStation Store, the Epic Games Store and itch.io, Nexorious goes by the title. It follows a product at once when it has exactly the game's title, is sold in your deal region, and no other product for the platforms you want has a title that starts with the game's. If there are others, such as a bundle with the DLC, a deluxe edition or a Nintendo Switch 2 Edition, you choose. A different game with the same name could be followed by mistake: its title and price are on the page, and you can remove it. The PlayStation Store of Hong Kong, Taiwan, South Korea and parts of Southeast Asia puts a game's languages in its title, so there you usually choose yourself.

You can track a wishlisted DLC or expansion like any game. Nexorious looks for DLC with exactly its title, and also offers sets with the game whose title starts with the DLC's, such as "ELDEN RING Shadow of the Erdtree Edition". It never follows a set without asking. If a store titles the DLC differently, search for that title when you choose products. Cosmetic packs aren't offered unless you search for their exact title, and for any other game on your wishlist DLC is never offered. itch.io is the exception: it doesn't say what is DLC, so you always choose a DLC there yourself, and a game's DLC can be among the products offered for the game. Some season passes can't be found: those of the Nintendo eShop in Japan, some in its European countries, and some older ones on the PlayStation Store.

You're told once per sale, and again only if the price drops further. A price you've already seen on the page isn't notified. If you change your deal region, the prices are looked up again there; a maximum price you set in another currency is ignored until you set a new one.

Tracking ends when the game leaves your wishlist. If you don't see **Track prices**, whoever runs the server has [turned price tracking off](../admin/admin-section.md#price-tracking).

## Tags

**Tags** are your own labels — "co-op night," "to finish in 2026," whatever suits you. On the Tags page you create them with a name and a colour, and you can see how many games use each one. Edit or delete a tag at any time; deleting it just removes the label, not the games. You attach tags to a game from its edit page or the [Command menu](getting-started.md#acting-on-a-game).
