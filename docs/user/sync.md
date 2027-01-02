---
sidebar:
  order: 5
---

# Syncing your storefront libraries

Sync is what makes Nexorious worth running if your games are spread across several stores: connect an account once and your purchases there show up in your library automatically, enriched with IGDB metadata. Each person connects their own accounts — your credentials are yours and are stored encrypted on the server.

The **Sync** page shows a card for each supported storefront — **Steam**, **Epic Games Store**, **PlayStation Store**, **GOG**, **Humble Bundle**, **Amazon Games**, **itch.io**, **Microsoft Store (Xbox)**, and **Nintendo eShop** — with its connection status, when it last synced, and how many games are waiting for your attention. **Battle.net** has a card too, but no connection: see [Syncing Battle.net](#syncing-battlenet).

## Connecting a storefront

Open a storefront to connect it. For every store except Steam (where it gets only the store sign-in for your DLC), itch.io, the Microsoft Store and the Nintendo eShop, the [Browser helper](browser-helper.md) can do this for you: sign in at the store and it hands the sign-in to Nexorious. Without it, what you provide depends on the store:

- **Steam** — your Steam profile address (or SteamID64) and a Steam Web API key. The page links to where you get each. To bring in your DLC too, add a [store sign-in](#what-a-steam-connection-stores) once Steam is connected.
- **PlayStation Store** — an NPSSO token from your signed-in PSN session; the page links to instructions for retrieving it.
- **GOG** and **Epic Games Store** — open the login page Nexorious gives you, sign in at the store, then paste the authorization code (or the redirect URL you land on) back into Nexorious.
- **Humble Bundle** — sign in to bring across your Humble purchases and the Vault of your Humble Choice membership.
- **Amazon Games** — choose **Sign in with Amazon**, open the Amazon sign-in page it links to, sign in, then paste the full address of the amazon.com page you land on back into Nexorious within 15 minutes. This brings across your Amazon Games purchases and Prime Gaming claims.
- **itch.io** — choose **Sign in with itch.io**, open the itch.io page it links to, approve Nexorious, then paste the code itch.io shows back into Nexorious. The code works once and expires after 10 minutes. Nexorious can only read your profile and the games you own. Disconnecting removes the connection from Nexorious; to remove Nexorious's access on itch.io too, use itch.io's [API keys page](https://itch.io/user/settings/api-keys).
- **Microsoft Store (Xbox)** — choose **Sign in with Microsoft**. Nexorious shows a code; open Microsoft's sign-in page it links to, enter the code, sign in with your Microsoft account and approve. Nexorious notices by itself and connects; there is nothing to paste back. The code expires after 15 minutes. The account needs an Xbox profile. Disconnecting removes the connection from Nexorious.
- **Nintendo eShop** — choose **Sign in with Nintendo** and open Nintendo's sign-in page it links to. Sign in if asked; if you are already signed in to Nintendo in that browser, you go straight to the last page. Right-click the **Select this person** button, copy its link (clicking the button does nothing), and paste the link back into Nexorious within 15 minutes. The link works once. Disconnecting removes the connection from Nexorious.

Once connected, the card shows your account on that storefront and a way to disconnect.

### How connections work

Steam and itch.io offer official APIs, and Nexorious uses them: you give it a Steam Web API key, or approve Nexorious on itch.io.

**PlayStation Store**, **Epic Games Store**, **Amazon Games**, **GOG**, **Humble Bundle**, the **Microsoft Store** and the **Nintendo eShop** offer no such API to apps like Nexorious. To read your library there, you sign in at the store yourself, so Nexorious never sees your password. It keeps the signed-in session the store gives back and uses it only to read your library. These connections are unofficial and not supported by the storefronts. Other library tools, such as Playnite and Heroic, widely use the same method. A store can change or block this at any time, so syncing may stop working without warning. Each of these storefronts' cards says so before you sign in.

### What a Steam connection stores

A Steam connection stores your SteamID, your Steam display name, your Steam Web API key and, if you add one, your store sign-in, encrypted. For each game you own on Steam, a sync stores its title, your hours played, the platforms it supports and, once you have played it, your achievement counts (unlocked and total). All of it stays on your own Nexorious server.

The **store sign-in** is optional and brings in the DLC and expansions you own. Steam does not list DLC to a Web API key, only to someone signed in to its store. Decide whether that is worth it to you:

- **It is close to full access to your Steam account**, where the Web API key can only read. Nexorious uses it only to list what you own, but anyone who got hold of it could do much more.
- **To get it**, use the [Browser helper](browser-helper.md), or sign in at Steam's store in your browser with **Remember me** ticked and follow the steps on the Steam connection to copy the cookie. It must belong to the Steam account you connected.
- **It lasts about 200 days.** When Steam stops accepting it, your games keep syncing and the DLC already brought in stays; the Steam connection asks you for a new one.
- **You can remove it on its own.** The next sync then marks the DLC it brought in as no longer owned, and your games keep syncing. Disconnecting Steam removes it too.

DLC is brought in as a PlayStation Store sync does: only what IGDB lists as DLC of its game, so soundtracks and item packs are left out and never listed as **Unmatched**. DLC IGDB does not list, and DLC Steam no longer has a store page for, is left out; add it yourself. DLC of an Unmatched game is brought in once you match the game.

### What an itch.io sync brings in

An itch.io sync brings in the games in your itch.io library: games you bought or were given, and games you claimed from a bundle or a free sale. Three things often surprise people:

- **Bundle games appear once claimed.** Games in a large bundle get into your itch.io library only when you claim each one on itch.io. Claim a game there and the next sync brings it in.
- **A free game you downloaded without paying is not owned.** itch.io records ownership only when you go through the purchase dialog, even if you pay nothing for a pay-what-you-want game. A game you downloaded straight away is not in your itch.io library, so it does not appear.
- **A game IGDB does not have can only be skipped.** Many itch.io games are small and not in IGDB. They land under **Unmatched**, and if search does not find them there is nothing to match them to; skip them.

Only games are brought in: tools, comics, books, soundtracks and asset packs are left out. A game played in the browser gets the **Web browser** platform.

### What a PlayStation Store sync brings in

A PlayStation Store sync brings in the PS4 and PS5 games your PSN account owns digitally, including PS Plus games, which are marked as subscription games, with your hours played and trophy counts. A PS Plus game you lost when your membership lapsed, or when it left PS Plus, is marked as no longer owned, unless you also bought it. It also brings in the DLC and expansions you bought:

- **Only what IGDB lists as DLC of its game.** PlayStation lists everything you bought for a game together: expansions, costumes, weapon skins, item packs and unlock keys. Nexorious looks up the game's DLC and expansions on IGDB and brings in the ones you own. The rest is left out, never shown and never listed as **Unmatched**. DLC IGDB does not list is left out too; add it yourself.
- **DLC for a game you own on disc is brought in.** Nexorious finds the game on IGDB by its name. If the disc game is in your library, the DLC shows on its page.
- **DLC of an Unmatched game waits for it.** Once you match the game, its DLC is brought in.
- **PS Plus DLC is a subscription copy**, as PS Plus games are.
- Themes, avatars and season passes are left out. A season pass's content arrives as its own DLC.

PlayStation also lists the extras that came with a game, such as art books and soundtracks, and media apps such as YouTube, as if they were games. A PS5 title PlayStation itself says is not a game, such as a digital content viewer, is left out. A title whose name says it is an extra or a media app is skipped when IGDB has no match for it, so it does not wait under **Unmatched**. You find it with your other skipped games, and you can unskip it; a later sync then leaves it alone. A title like that which does match on IGDB is brought in as usual.

### What an Epic Games Store sync brings in

An Epic Games Store sync brings in the Windows games your Epic account owns, with your achievement counts. It also brings in the DLC and expansions you own, as a PlayStation Store sync does: only what IGDB lists as DLC of its game, so cosmetics and item packs are left out and never listed as **Unmatched**. DLC IGDB does not list is left out too, and so is DLC with nothing to install, which only unlocks content in its game; add those yourself. DLC of an Unmatched game is brought in once you match the game.

Apps, such as the Humble App and game-making tools, and the extras Epic marks as such, such as art books and soundtracks, are left out. Epic marks some extras only as games: one whose name says it is a soundtrack, an art book or the like is skipped when IGDB has no match for it, as on PlayStation, and you can unskip it.

### What a Microsoft Store sync brings in

A Microsoft Store sync brings in the games your Microsoft account owns digitally, on Xbox consoles and on Windows: games you bought, free games you claimed, and games Microsoft gave the account. A game you can play on both gets both platforms. What to expect:

- **Game Pass games are not brought in.** You do not own them, and Microsoft's list of owned games does not hold them. A Games with Gold game you claimed is brought in, marked as a subscription game: you can play it only while subscribed.
- **Xbox 360 games appear once played.** Microsoft's list of owned games leaves out games bought on the Xbox 360. Nexorious finds the ones you bought digitally through your play history, so one appears only after you have played it on this account, and only if newer Xbox consoles can run it. It is brought in as an Xbox 360 game.
- **Games on disc are not brought in.** A disc is not tied to your account. Add those games yourself, with **Physical** as the storefront.
- **Achievements come from your play history.** A game you have played on this account gets your achievement counts (unlocked and total). A game you have not played, or one Xbox reports no achievements for, gets none.
- **No playtime.** Xbox does not give Nexorious your hours played.
- **Some titles are shortened.** The Store names a few older games in short form, so they may land under **Unmatched** for you to match.
- **DLC and expansions you own are brought in**, as a PlayStation Store sync does: only what IGDB lists as DLC of its game, so cosmetics, item packs and in-game currency are left out and never listed as **Unmatched**. The add-ons in a bundle or a deluxe edition you own count too, and an add-ons bundle is not brought in as a game. DLC IGDB does not list is left out; add it yourself. DLC of an Unmatched game is brought in once you match the game.

Demos, trials and apps are left out. The Store lists some add-ons as games: one whose name says it is an add-on, a season pass, a soundtrack or the like is skipped when IGDB has no match for it, as on PlayStation, and you can unskip it.

### What a GOG sync brings in

A GOG sync brings in the games your GOG account owns, for each system GOG says they run on (Windows, Mac, Linux). GOG does not give Nexorious your hours played. It also brings in the DLC and expansions you own, as a PlayStation Store sync does: only what IGDB lists as DLC of its game, so cosmetics, upgrades and extra keys are left out and never listed as **Unmatched**. DLC IGDB does not list is left out; add it yourself. DLC for a game you own elsewhere is brought in, and Nexorious finds the game on IGDB by its name. DLC of an Unmatched game is brought in once you match the game. A bundle you bought, such as an ultimate edition, is not brought in as a game, but the games and DLC in it are.

GOG lists goodies collections, the wallpapers, soundtracks and art that come with some games, as if they were games. One whose name says it is a goodies collection, a soundtrack or the like is skipped when IGDB has no match for it, as on PlayStation, and you can unskip it.

### What a Nintendo eShop sync brings in

A Nintendo eShop sync brings in the digital Nintendo Switch and Nintendo Switch 2 games your Nintendo Account owns: the ones it shows as virtual game cards, including free games you got from the eShop and games you hid. A game you own for both consoles gets both platforms. What to expect:

- **Games on a cartridge are not brought in.** A cartridge is not tied to your account. Add those games yourself, with **Physical** as the storefront. Add-on content you bought digitally for a cartridge game is not brought in either.
- **DLC is not brought in.** Nintendo says only that you own downloadable content for a game, not which. Add it yourself with **Add DLC** on the game's page.
- **Games borrowed from your family group are not brought in.** They belong to the family member who lends them.
- **Whether a game is on your console does not matter.** A game you deleted from your console is still yours.
- **Hours played come from your play history.** Each sync adds the hours your Nintendo Account's play history shows to the games it brings in. A game you own for one console gets all its hours, whichever console you played it on. A game you own for both consoles gets the hours you played on a Nintendo Switch on its Switch platform and the hours you played on a Nintendo Switch 2 on its Switch 2 platform. A game in your play history that you don't own digitally, such as a cartridge or a borrowed game, gets no hours and is not brought in.
- **Wii U and 3DS purchases are not brought in.** Nintendo does not list them with your Switch games.

### What a Humble Bundle sync brings in

A Humble Bundle sync brings in the games you can download from Humble itself, for each system Humble has a download for (Windows, Mac, Linux, Android). What to expect:

- **Keys for other stores are not brought in.** A game Humble gave you a Steam key for is in your Steam library once you redeem it, and a Steam sync brings it in.
- **Vault games are subscription games.** If you have a Humble Choice membership, the games in your Vault are brought in, marked as subscription games: they came with the membership and you did not buy them. A paused membership keeps its Vault, so its games are brought in too. A Vault game you also bought on Humble is marked as owned.
- **Ebooks, soundtracks and videos are left out**, and so are a few things Humble lists like games that are not, such as asset packs.
- **A game that leaves your library on Humble is not noticed yet.** Humble is still moving older purchases to its new site, so Nexorious does not treat a game Humble stops listing as removed. This goes for the Vault too.

## Syncing Battle.net

Battle.net is the one storefront you do not connect. Nexorious stores no Battle.net sign-in and never signs in to Battle.net. Your own browser reads your games, and you hand them to Nexorious.

Blizzard's licence agreement is the reason: it forbids other software from connecting to Battle.net and collecting its data. A stored sign-in would have the Nexorious server sign in as you, by itself, for as long as the connection exists. Handing the games over keeps Nexorious away from Battle.net: your browser opens two pages you can open by hand, when you ask. The agreement does not expressly allow that either, so it is your choice to use it.

To sync, open **Battle.net** on the **Sync** page. With the [Browser helper](browser-helper.md#syncing-battlenet-with-it) paired, choose **Get my games from this browser** and the helper reads the two pages for you. Without it:

1. Sign in at [account.battle.net](https://account.battle.net/).
2. Open the two pages the card links to. Each shows a block of text. Copy all of it and paste it into the matching box. Firefox shows such a page as a list: choose **Raw Data** above it first, then copy.
3. Choose **Sync Battle.net**.

What to expect:

- **It never syncs by itself.** There is no schedule and no **Sync Now**. Sync it again when you have bought something, or now and then to notice a game that is gone.
- **Every game is marked as owned**, on PC (Windows), without playtime. That includes a game you have through Game Pass, which Battle.net does not tell apart from one you bought, and World of Warcraft when your subscription or game time has run out.
- **Trials, betas, demos and test realms are left out.**
- **A game with several game accounts is one game.** World of Warcraft has an account per region; it is brought in once.
- **CD keys are dropped.** The classic games page lists the keys of your older games. Nexorious reads only the games' names from what you paste, and stores and logs nothing else.
- **Paste both pages to have removed games noticed.** With one page, games are added and updated, and none is [marked as removed](#when-a-store-stops-listing-a-game).
- **Free-to-play games you have never played may be missing.** Battle.net lists them only once you have an account for them.

If a box is refused, the page you copied was not the list: you were signed out, the text was cut off, or Firefox showed it as a list and you did not choose **Raw Data**. Sign in, open the page again and copy all of it.

## Sync schedule and running it manually

For each storefront you connect, you can choose how often it syncs — manually only, or hourly, daily, or weekly. Whatever the schedule, **Sync Now** runs it on demand. The storefront's page shows the last sync time and the progress of a running one. If a scheduled sync fails, Nexorious tries again after 15 minutes, then waits twice as long after each further failure, but never longer than the schedule itself. You get one **Sync failed** notification when a storefront starts failing, not one per attempt; the next failure after a successful sync notifies again. When a storefront that sent **Sync failed** syncs successfully again, you get a **Sync working again** notification.

## When a store stops listing a game

A game a store no longer lists for your account stays in your library. The sync that notices lists it under **Removed from storefront**. A game you had through a subscription is then marked as no longer owned, since you can no longer play it, unless the store still lists it for you in another way, such as a copy you bought. If the store lists it again, as after you renew a membership, the next sync marks it as a subscription game again. A game you own, borrowed or rented is left as it is. Humble Bundle is the exception for now: a sync [does not notice](#what-a-humble-bundle-sync-brings-in) a game Humble stops listing.

## Reviewing matches

Most games match to IGDB automatically. A Steam, GOG, Microsoft Store, Epic Games Store or itch.io game is matched to the game IGDB lists under its store ID when IGDB knows the ID. A PlayStation Store game is matched that way only when the game IGDB lists has about the same title, since one PlayStation Store page can also hold a game's remaster, bundles and add-ons. Any other game is matched by its title. The ones a sync can't match land in the **Unmatched** list on the storefront's page, and the Sync entry in the sidebar shows a badge with how many are waiting. The list also holds a game you unskip before it was ever matched, and a game a sync stopped before it reached. For each one you can **find the right match** from IGDB search, or **skip** it so it's left out and not raised again. That search box accepts an **IGDB ID** as well as a title — handy when the title results miss the mark (see [Adding games](library.md#adding-games) for how to find the ID). Matched games can be **re-matched** if Nexorious got one wrong, and anything you skipped can be unskipped later. Unmatched games never hold up your syncs: they keep running on schedule, bring in new purchases, and try again to match every Unmatched game still in your storefront library. Matching, re-matching and unskipping take effect in your library straight away. Games whose sync failed appear separately with the reason, and you can retry them individually or all at once.

When you have found the matches you care about, **Skip the rest** at the top of the Unmatched list skips every game still in it in one go, with all its editions. It asks first, with the number of games it will skip. Later syncs don't search for them again, and you can unskip any of them from the Skipped list. A game that becomes Unmatched after you click is left alone. If some games could not be skipped, for example because they changed meanwhile, Nexorious says how many; they stay in the list. A long list is skipped 200 games at a time: if that stops with an error, the games skipped before it stay skipped, and you can click **Skip the rest** again for the others.

To take many skips back, **Unskip all** at the top of the Skipped list unskips every game in it, each as if you had unskipped it on its own: a game you skipped with all its editions gets them all back, and an edition you skipped alone comes back alone. It asks first, with the number of games, how many of them go into your library straight away because they already had a match, and how many appear under **Unmatched** instead, for the next sync to try to match. A game you skip after you click is left alone. If some games could not be unskipped, Nexorious says how many; they stay in the Skipped list. A long list is unskipped 200 games at a time: if that stops with an error, the games unskipped before it stay unskipped, and you can click **Unskip all** again for the others.

You can go through the Unmatched list from the keyboard:

| Keys | What they do |
|---|---|
| **J** / **K**, or the down and up arrow keys | Next / previous Unmatched game. **J** starts at the first |
| **M** or **Enter** | Find a match for the game |
| **X** | Skip the game |
| **Esc** | Drop the focus |

After a match or a skip, also one made with the mouse, the focus moves to the next game, or to the one before it if that was the last. If you decide [one edition](#games-with-more-than-one-edition) alone and the rest is still Unmatched, it stays on that game. **Enter** on a game's title opens its store page, if it has one. While a match or a skip is being saved, **M**, **Enter** and **X** do nothing. The keys follow the **Keyboard shortcuts** setting in your [profile](getting-started.md#your-account), except **Enter**, which always works.

Each sync tells you once about the games it newly left Unmatched, if you switched that notification on (see [Notifications](notifications.md)); a game that stays Unmatched is not reported again.

### Games with more than one edition

Some stores list a game more than once: PlayStation Store has separate PS4 and PS5 versions, for example. Copies of a game with the same title on the same store, matched to the same game (or skipped together), are its **editions**. They show as one entry, and matching, skipping or unskipping it applies to all of them.

When an entry has more than one edition, you can pick one edition instead. The match dialog, **Skip** and **Unskip** then ask whether to act on **All editions** (the default) or a single edition, each listed with its platforms, the store's ID for it and a link to its store page. In the Matched list, entries with more than one edition also have a **Skip** button for this.

- **Two different games with the same title.** If two different games share a title on one store, Nexorious first treats them as one game. Open the entry, choose the edition that is the other game, and match it to the right game. It becomes its own entry with its own library game. Entries that share a title show their platforms and store ID under the title, so you can tell them apart.
- **One edition you don't want.** If a store sells a game for several platforms in one package and you don't care about one of them, skip that edition alone. It moves to Skipped as its own entry and the others stay as they are. Skipping doesn't remove anything from your library. If that platform is already on the game in your library, remove it there.
- **Putting them back together.** Match the edition back to the same game as the others, or unskip it, and it joins their entry again.

One edition stays separate only while it has a match or a skip of its own. A copy with neither takes on the decision of the oldest copy with the same title the next time it's synced, unless its store ID names a game in IGDB: then it's matched to that game. That decision might be the one you just made. So decide every edition you mean to keep separate. An edition you unskip alone that has no match is skipped again at the next sync, unless its store ID names a game in IGDB. The dialogs warn you when that can happen.

## When credentials expire

Store sessions don't last forever. When a storefront's credentials stop working, its card shows a credentials error and you'll need to reconnect it — re-enter the token or run the sign-in flow again (for Steam, the card says whether it is the Web API key or the store sign-in), or, with the [Browser helper](browser-helper.md), choose **Get sign-in from this browser** and sign in at the store. You can also have Nexorious notify you when this happens (see below).

## Why sync and import take a while

Bringing in a large library isn't instant, and that's by design rather than a sign something's wrong. Every game Nexorious pulls in — from a storefront sync or an import alike — is looked up in IGDB to attach its cover art, description, release date, and the rest of its metadata. IGDB and the stores themselves each accept only a handful of requests per second, so Nexorious paces its work to stay comfortably within those limits and be a well-behaved guest. Pushing harder would risk being throttled or temporarily blocked, which would make everything slower in the end.

So a first sync or import of hundreds of games can take a while to finish, and there's nothing on your side to fix. It all runs in the background — carry on using your library and watch the progress on the **Sync** or **Import / Export** page. Later syncs are usually much quicker, since only new purchases need looking up.
