# Changelog

## 0.123.0 (2027-01-02)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: sync a Battle.net library that your browser hands over by @drzero42 in https://github.com/drzero42/nexorious/pull/2288
### Bug fixes
* fix: fit the What's new dialog to its width, and jump between versions from a dropdown by @drzero42 in https://github.com/drzero42/nexorious/pull/2283


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.122.0...v0.123.0

## 0.122.0 (2027-01-02)

### Summary

Happy New Year! January is when people resolve to lose weight, and Nexorious got a head start over the holidays. The last few releases dropped the PostgreSQL client tools and legendary, and this one drops nile, the last outside program the server ran. Amazon Games now syncs from inside the server, like every other store. With nothing else left to carry, the container image moves to distroless: it holds the server and nothing more, with no shell, no Python and no package manager, and it is about a third of the size it was at Christmas.

As with most resolutions, the gym comes next. The default memory limits date from when a sync could start another program next to the server. The coming releases will measure what Nexorious really needs on a large library, trim what is wasteful and set the defaults from that. Until then, the server already gets more of its container to itself: 320 MiB of the default 384, up from 224.

It wasn't all dieting. Humble Choice members get their Vault synced, subscription games that leave a store stop claiming you still have them, and MQTT notifications are back.

* **Amazon Games** syncs without nile. Everyone who has it connected must connect it again, once (see Upgrading).
* **Container image:** built on distroless, with only the server in it. It has no shell and no `nexctl`; the only thing `docker exec` or `kubectl exec` can run is `/app/nexorious`.
* **Humble Bundle Vault:** the games in the Vault of a Humble Choice membership are brought in as subscription games. Thanks to @Jorgeproduba for the report. A Humble sync also waits out a rate limit now instead of failing at once.
* **Subscription games** that a store stops listing are marked as no longer owned, and come back as subscription games if the store lists them again. [What happens when a store stops listing a game](https://nexorious.org/user/sync/#when-a-store-stops-listing-a-game).
* **MQTT** notification channels can be created again. Channels saved before they were refused work without changes.
* **Storefronts:** Rockstar Store can be chosen for a PC copy. UPlay is now shown as Ubisoft Connect, and Origin as EA app.
* Also: a changed platform of a copy is saved on the edit page, a small pencil on the cover replaces the Change cover button, and the server accepts one restore upload at a time.

### Upgrading

* **Connect Amazon Games again.** The first sync after the upgrade fails as a sign-in failure until you do. If you don't want the old device left on your Amazon account, disconnect Amazon Games before upgrading: afterwards Nexorious can't remove it.
* **Rolling back is safe**, but an Amazon Games connection made on this release doesn't work on an older one. Connect again there.
* **The image has no shell and no `nexctl`.** Create the first admin in the browser, or with `nexctl` from another machine. [An instance that is not reachable yet](https://nexorious.org/admin/first-run/#an-instance-that-is-not-reachable-yet) says how.
* **If you run Nexorious without the container image or the Nix package,** you can uninstall nile.
* **If you use the API:** the `disabled` fields on storefronts and the error code `notification_service_not_supported` are gone.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat: sync Amazon Games without nile by @drzero42 in https://github.com/drzero42/nexorious/pull/2255
### Features
* feat: change a cover with a small pencil on it by @drzero42 in https://github.com/drzero42/nexorious/pull/2261
* feat: build the container image on distroless, with only the server in it by @drzero42 in https://github.com/drzero42/nexorious/pull/2262
* feat: sync Humble Bundle through go-humblebundle by @drzero42 in https://github.com/drzero42/nexorious/pull/2274
* feat: a subscription game the storefront stops listing becomes no longer owned by @drzero42 in https://github.com/drzero42/nexorious/pull/2276
* feat: allow MQTT notification channels again by @drzero42 in https://github.com/drzero42/nexorious/pull/2277
* feat: add Rockstar Store as a manual storefront by @drzero42 in https://github.com/drzero42/nexorious/pull/2278
* feat: sync the Humble Bundle Vault by @drzero42 in https://github.com/drzero42/nexorious/pull/2280
* feat: show UPlay as Ubisoft Connect and Origin/EA App as EA app by @drzero42 in https://github.com/drzero42/nexorious/pull/2282
### Bug fixes
* fix: accept one restore upload at a time by @drzero42 in https://github.com/drzero42/nexorious/pull/2252
* fix: stop saying a stopped Epic sync keeps its progress by @drzero42 in https://github.com/drzero42/nexorious/pull/2257
* fix: save a changed platform of a copy on the edit page by @drzero42 in https://github.com/drzero42/nexorious/pull/2281
### Dependencies
* fix(deps): update module github.com/jackc/pgx/v5 to v5.14.1 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/2241
* fix(deps): update module github.com/nicholas-fedor/shoutrrr to v0.29.0 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/2270


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.121.0...v0.122.0

## 0.121.0 (2026-12-30)

### Summary

This is a small release with a security fix, so please upgrade. A backup that someone had tampered with could, once restored, make Nexorious read files outside its storage directory, and delete them. That is fixed, and the details are in the security advisory [GHSA-46xx-hgx4-hg96](https://github.com/drzero42/nexorious/security/advisories/GHSA-46xx-hgx4-hg96). If you only restore your own backups, from storage only you control, you were not at risk in practice.

The rest is tidying up. Notifications now follow the language of your browser when you leave the language setting on Browser default, and the admin dashboard shows numbers it can stand behind.

* **Security:** a restored backup can no longer make the server read or delete files outside its storage directory. Thanks to @Jorgeproduba for the report.
* **Exports after a restore:** exports made before the backup no longer offer a download once it is restored. Their files were never part of a backup; start a new export.
* **Notifications** are sent in your browser's language when the language setting is Browser default. They stay in English until a browser has opened Nexorious after the upgrade.
* **Admin dashboard:** Total Games shows the real number, and the System Status card, which always said "Healthy", is gone. The banners already report those problems.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: send notifications in the browser's language under Browser default by @drzero42 in https://github.com/drzero42/nexorious/pull/2244
### Bug fixes
* fix: show the total number of games on the admin dashboard by @drzero42 in https://github.com/drzero42/nexorious/pull/2245
* fix: remove the System Status card from the admin dashboard by @drzero42 in https://github.com/drzero42/nexorious/pull/2247
* fix: a restored backup can no longer make the server read or delete files outside its storage directory by @drzero42 in https://github.com/drzero42/nexorious/pull/2250


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.120.0...v0.121.0

## 0.120.0 (2026-12-29)

### Summary

A wishlist is mostly a list of games you are waiting to buy, and until now all Nexorious could do was keep it. The waiting was still up to you: remembering to look, on every store, for every game. Nexorious can now do that for you. Pick a game, say how big a discount is worth hearing about, and it tells you when the game gets there.

It asks the stores themselves rather than a price comparison site, so no one else ends up with the list of games you want. It is also careful about what it follows: when it isn't sure which product is your game, it asks you, and it tells you about a sale once instead of every day.

Two older parts of Nexorious have been rebuilt so they no longer depend on outside tools: backups and the Epic Games Store sync. That leaves less to install and less that can break, but both need some attention when you upgrade, so read the list below first.

* **[Price tracking](https://nexorious.org/user/price-tracking/)** follows wishlisted games and DLC on Steam, GOG, the Microsoft Store, the Nintendo eShop, the PlayStation Store, the Epic Games Store and itch.io. Open a wishlisted game and choose **Track prices**, or use **Track all** on the Wishlist page.
* **The Wishlist page** shows the best price of each tracked game, and can show only the games that are on target.
* **[Custom covers](https://nexorious.org/user/library/#custom-covers):** use your own image when IGDB has no cover for a game, or a poor one. Only you see it. nexctl and AI agents can set one too.
* **Backups** can be restored into any PostgreSQL version Nexorious runs on, whichever version they were taken on.
* **Smaller fixes** to the menu, the Add Game search and the list of a job's items.

### Upgrading

* **Everyone who syncs the Epic Games Store has to connect it again, once.** Until they do, their Epic sync fails.
* **Helm:** remove `nexorious.legendaryWorkDir` from your values if you set it, or the upgrade is refused. Other installs can drop `LEGENDARY_WORK_DIR`, which is now ignored.
* **NixOS:** remove `services.nexorious.database.clientPackage` and any `postgresqlClient` override of the package, or the configuration no longer evaluates.
* **Going back to the previous release works differently.** Stop the server and [restore the pre-migration backup](https://nexorious.org/admin/upgrading/#going-back-to-the-previous-release) with `nexorious restore` from *this* release, and only then start the old one. Epic has to be connected again after that too.
* **Older releases can't restore backups made by this one.** Backups you already have still work here.
* **PostgreSQL client tools are no longer needed,** and `PG_CLIENT_PATH` is ignored. Nexorious still runs on PostgreSQL 15 and newer, and the container image can now back up 15 and 16 as well.
* **Keep your own tables out of the `public` schema.** Backups leave them out, and a restore is refused while they are there.
* **Price tracking can be turned off** for the whole server in the [admin section](https://nexorious.org/admin/admin-section/#price-tracking). Humble Bundle is off until you turn it on there; read why first.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat: back up and restore without the PostgreSQL client tools by @drzero42 in https://github.com/drzero42/nexorious/pull/2186
* feat: sync the Epic Games Store without legendary by @drzero42 in https://github.com/drzero42/nexorious/pull/2218
### Features
* feat: track prices of wishlisted games on Steam and GOG by @drzero42 in https://github.com/drzero42/nexorious/pull/2208
* feat: track prices on the Microsoft Store by @drzero42 in https://github.com/drzero42/nexorious/pull/2209
* feat: track prices on the Nintendo eShop by @drzero42 in https://github.com/drzero42/nexorious/pull/2210
* feat: ask only for the deal region and discount when first tracking a game by @drzero42 in https://github.com/drzero42/nexorious/pull/2217
* feat: follow a product without asking when its title is the only match by @drzero42 in https://github.com/drzero42/nexorious/pull/2222
* feat: track prices on the PlayStation Store by @drzero42 in https://github.com/drzero42/nexorious/pull/2223
* feat: show prices on the Wishlist page and track a whole Wishlist by @drzero42 in https://github.com/drzero42/nexorious/pull/2226
* feat: track prices on the Epic Games Store by @drzero42 in https://github.com/drzero42/nexorious/pull/2227
* feat: carry price tracking in a Nexorious export by @drzero42 in https://github.com/drzero42/nexorious/pull/2228
* feat: track prices on itch.io by @drzero42 in https://github.com/drzero42/nexorious/pull/2229
* feat: track prices of wishlisted DLC by @drzero42 in https://github.com/drzero42/nexorious/pull/2230
* feat: track prices on Humble Bundle by @drzero42 in https://github.com/drzero42/nexorious/pull/2234
* feat: follow the only exact title match when IGDB lists no store ID by @drzero42 in https://github.com/drzero42/nexorious/pull/2235
* feat: let users set a custom cover for a game by @drzero42 in https://github.com/drzero42/nexorious/pull/2236
* feat: set custom covers from nexctl and AI agents by @drzero42 in https://github.com/drzero42/nexorious/pull/2238
* feat: track prices of Humble Bundle's Steam keys by @drzero42 in https://github.com/drzero42/nexorious/pull/2237
### Bug fixes
* fix(sync): avoid overwhelming the DNS resolver when syncing a large Epic library by @drzero42 in https://github.com/drzero42/nexorious/pull/2184
* fix(sync): stop looking up store links for PlayStation DLC by @drzero42 in https://github.com/drzero42/nexorious/pull/2203
* fix: refresh library marks on IGDB results when the library changes by @drzero42 in https://github.com/drzero42/nexorious/pull/2216
* fix(frontend): highlight Wishlist in the menu on a wishlisted game's pages by @drzero42 in https://github.com/drzero42/nexorious/pull/2219
* fix(jobs): link items to the game their result names by @IzonIcy in https://github.com/drzero42/nexorious/pull/1856
### Dependencies
* fix(deps): update go non-major by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/2174
* fix(deps): update fontsource monorepo to v6 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/2221


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.119.0...v0.120.0

## 0.119.0 (2026-12-26)

### Summary

The last release was about getting your library right. This one is about living in it. Once a collection runs to hundreds of games, the small things you do every day start to add up: finding a game, marking it as finished, putting it in a pool, working through what a sync couldn't place. You can now do all of that without reaching for the mouse, and search no longer cares whether you remember the apostrophe in Baldur's Gate or that the third one is written with a Roman numeral.

It is also more your own. You decide what the dashboard shows and in which order, and it can now remind you of the games you are a few achievements from finishing. You decide which platforms you are asked about too, which made room for a lot of older ones: if you still have a shelf of Amiga or Saturn games, they finally have a place here, and if you don't, you will never see them. And if your server can be reached from the internet, you can now protect your account with more than a password.

* **Command menu:** press Ctrl K (⌘ K on a Mac), or tap the search icon on a phone, to [go to any page, find a game or change the one you're looking at](https://nexorious.org/user/getting-started/#the-command-menu).
* **Keyboard shortcuts** cover pages, lists, games and a store's Unmatched games. Press `?` to see them all, or turn the single-key ones off in your profile.
* **Two-factor sign-in** asks for a code from an authenticator app after your password. Each user [turns it on in their profile](https://nexorious.org/user/getting-started/#two-factor-sign-in). API keys never need a code.
* **Dashboard:** new shelves for games that are almost at 100% achievements, games that are there, and games you love. Use **Customize** to move or hide any section.
* **Platforms:** Meta Quest and 80 retro and less common platforms are new. The 80 are off until you [turn them on in your profile](https://nexorious.org/user/getting-started/#platforms), where you can also turn off those you don't use.
* **Library health** has a new check for games with every achievement unlocked that aren't marked Dominated.

### Upgrading

* **Rolling back turns off the second step of signing in.** Older versions let users in with the password alone, even if they have turned on Two-factor sign-in.
* **Pools may suggest more games.** Title search finds more than it did, and that includes the search text saved in a pool's filter.
* **If a user loses both their authenticator app and their Recovery codes,** an admin can [turn Two-factor sign-in off for them](https://nexorious.org/admin/admin-section/#two-factor-sign-in). A sole admin can run `nexorious reset-2fa <username>` on the server.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: show achievement progress clearly on game cards, the games list and the game page by @drzero42 in https://github.com/drzero42/nexorious/pull/2148
* feat: customizable dashboard with shelves for achievement progress and loved games by @drzero42 in https://github.com/drzero42/nexorious/pull/2151
* feat: tidier sidebar footer, with help links in the user menu by @drzero42 in https://github.com/drzero42/nexorious/pull/2152
* feat: Command menu to go to any page, find a game or pool, and start a sync or export by @drzero42 in https://github.com/drzero42/nexorious/pull/2158
* feat: act on the current game from the Command menu by @drzero42 in https://github.com/drzero42/nexorious/pull/2159
* feat: show the platforms IGDB lists for a game first when moving it to the library and editing it by @drzero42 in https://github.com/drzero42/nexorious/pull/2164
* feat: keyboard shortcuts for pages, lists and the current game by @drzero42 in https://github.com/drzero42/nexorious/pull/2165
* feat: review a storefront's Unmatched games from the keyboard by @drzero42 in https://github.com/drzero42/nexorious/pull/2166
* feat: rate a game and change its copies and notes from the Command menu by @drzero42 in https://github.com/drzero42/nexorious/pull/2167
* feat: flag games at 100% achievements that aren't Dominated in Library health by @drzero42 in https://github.com/drzero42/nexorious/pull/2169
* feat: two-factor sign-in with an authenticator app by @drzero42 in https://github.com/drzero42/nexorious/pull/2170
* feat: count VR headsets and regional variants as their platform, and add Meta Quest by @drzero42 in https://github.com/drzero42/nexorious/pull/2175
* feat: let users choose which platforms they are offered by @drzero42 in https://github.com/drzero42/nexorious/pull/2178
* feat: add 80 retro and less common platforms, off by default by @drzero42 in https://github.com/drzero42/nexorious/pull/2179
### Bug fixes
* fix(library): don't flag a version its store names as matched to another game by @drzero42 in https://github.com/drzero42/nexorious/pull/2150
* fix: find games by alternative names in the IGDB search and always start Add Game on Games by @drzero42 in https://github.com/drzero42/nexorious/pull/2168


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.118.0...v0.119.0

## 0.118.0 (2026-12-25)

### Summary

Nexorious is only useful if you can trust it to know what you own, and until now a sync only got you part of the way. It brought in your games but not the expansions you had bought for them, it treated PS Plus games as if they were yours to keep, and one title it couldn't recognise was enough to stop a store from syncing until you stepped in. This release sets out to close that gap, so that your library matches what is really on your accounts and stays that way without you looking after it.

Much of the work went into understanding the stores better. Nexorious used to guess which game a store meant from its title. Now it goes by the store's own ID wherever it can, so it is right more often and leaves less for you to sort out. When it still can't place a game, it sets that game aside for you and carries on. And because more stores now also report how far you have got, the library is a better place to decide what to play next, whether that is the game you are a couple of trophies from finishing or the one you started and forgot.

* **DLC** you own on Steam, PlayStation, Epic, GOG and the Microsoft Store is brought in and shown on its game's page. Only what IGDB lists as DLC of the game is included.
* **Steam DLC** needs an optional [store sign-in](https://nexorious.org/user/sync/#what-a-steam-connection-stores). It gives close to full access to your Steam account, so read about it first.
* **Unmatched** replaces Pending Review for syncs, as one list per store.
* **Library health** shows where a store disagrees with a match you already have. Nothing is rematched unless you choose to.
* **Progress:** PlayStation trophies, Xbox achievements and Nintendo hours played are synced, and you can filter and sort by achievement progress.

### Upgrading

* **Don't roll back past this release.** Older versions can't sync on the upgraded database. If you have to go back, [restore the pre-migration backup](https://nexorious.org/admin/upgrading/#going-back-to-the-previous-release) that Nexorious takes before it migrates.
* **Your first syncs may report a lot of changes.** PS Plus games go from owned to subscription, or to no longer owned if you have lost access to them. Apps from Epic, and Microsoft Store add-on bundles that were synced as games, are listed as removed once; the DLC in those bundles comes in instead.
* **If you use the API:** a game's `sync_status` is now `unmatched` where it used to be `needs_review`.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat(sync): store each External game's state by @drzero42 in https://github.com/drzero42/nexorious/pull/2110
* feat(sync): leave games a sync cannot match Unmatched and show them in one list by @drzero42 in https://github.com/drzero42/nexorious/pull/2111
### Features
* feat: filter and sort games by Achievement progress in the API, nexctl and MCP by @drzero42 in https://github.com/drzero42/nexorious/pull/2089
* feat(frontend): filter and sort the library and pools by Achievement progress by @drzero42 in https://github.com/drzero42/nexorious/pull/2090
* feat: add hours played from Nintendo play history to the Nintendo eShop sync by @drzero42 in https://github.com/drzero42/nexorious/pull/2091
* feat(sync): import PlayStation trophy progress by @drzero42 in https://github.com/drzero42/nexorious/pull/2092
* feat(sync): import Xbox achievement progress from the Microsoft Store by @drzero42 in https://github.com/drzero42/nexorious/pull/2093
* feat(sync): import owned PlayStation DLC that IGDB lists for its game by @drzero42 in https://github.com/drzero42/nexorious/pull/2094
* feat: choose between games, DLC or all in the IGDB search by @drzero42 in https://github.com/drzero42/nexorious/pull/2098
* feat(sync): mark lapsed PS Plus titles as no longer owned by @drzero42 in https://github.com/drzero42/nexorious/pull/2114
* feat(sync): import owned Epic Games Store DLC in the Epic sync by @drzero42 in https://github.com/drzero42/nexorious/pull/2115
* feat(sync): import owned Microsoft Store add-ons (DLC) in the Microsoft Store sync by @drzero42 in https://github.com/drzero42/nexorious/pull/2117
* feat(sync): import owned GOG DLC in the GOG sync by @drzero42 in https://github.com/drzero42/nexorious/pull/2119
* feat(sync): match Steam, GOG and Microsoft Store games by their store ID before searching by title by @drzero42 in https://github.com/drzero42/nexorious/pull/2127
* feat(sync): match PlayStation Store games by their store concept by @drzero42 in https://github.com/drzero42/nexorious/pull/2129
* feat(sync): match Epic Games Store games by their store offer ID before searching by title by @drzero42 in https://github.com/drzero42/nexorious/pull/2130
* feat(library-health): flag storefront entries matched to another game than their store names by @drzero42 in https://github.com/drzero42/nexorious/pull/2133
* feat(sync): import owned DLC by its store ID by @drzero42 in https://github.com/drzero42/nexorious/pull/2137
* feat(sync): match itch.io games by their store ID by @drzero42 in https://github.com/drzero42/nexorious/pull/2140
* feat(sync): import owned Steam DLC with an optional store sign-in by @drzero42 in https://github.com/drzero42/nexorious/pull/2144
* feat: hand over the Steam store sign-in with the Browser helper by @drzero42 in https://github.com/drzero42/nexorious/pull/2145
### Bug fixes
* fix(frontend): move the each-game-once toggle below the library filters by @drzero42 in https://github.com/drzero42/nexorious/pull/2086
* fix(frontend): right-align the pool icon on game cards by @drzero42 in https://github.com/drzero42/nexorious/pull/2088
* fix(sync): auto-match store titles with abbreviations and joined numbers by @drzero42 in https://github.com/drzero42/nexorious/pull/2102
* fix(sync): import PS Plus titles as subscriptions and correct those stored as owned by @drzero42 in https://github.com/drzero42/nexorious/pull/2105
* fix(sync): leave out or skip PlayStation and Microsoft Store extras and media apps by @drzero42 in https://github.com/drzero42/nexorious/pull/2109
* fix(sync): leave apps and digital extras out of the Epic Games Store sync by @drzero42 in https://github.com/drzero42/nexorious/pull/2116
* fix(sync): count a PlayStation Store concept's game only when the store's names for the copy name it by @drzero42 in https://github.com/drzero42/nexorious/pull/2134
* fix(sync): import owned DLC whose parent game is matched to a version by @drzero42 in https://github.com/drzero42/nexorious/pull/2136


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.117.0...v0.118.0

## 0.117.0 (2026-12-20)

### Summary

* **DLC is linked to its game.** A game's page lists the DLC and expansions you have, and **Add DLC** finds the rest on IGDB. The library shows only games by default; use the games and DLC filter to see DLC. A new *Unfinished DLC* health check flags a game you beat that has DLC you haven't finished.
* **Show each game once.** A new library option puts editions, ports and re-releases of a game under one entry. A game's page lists the other versions you own and its remakes and remasters. Off by default.
* **New Not Interested play status** for games you own but never mean to play. It counts as Finished: the game leaves every pool, isn't counted in your completion rate, and is hidden from the library unless you filter for it. Rolling back to an older release turns these games into Dropped.
* **Replay is now Replaying** and means a replay in progress. If you used it for games you *want* to replay, move those games to a pool.
* **Pools in the library:** game cards show which pools a game is in, and the library can filter by pool, including "Not in any pool" (also `nexctl game list --in-pool` / `--no-pool` and MCP `game_list`).
* **Syncs no longer override Not Started:** a game moves from Not Started to In Progress only when its playtime goes up, so a status you set yourself survives the next sync.
* Every password and secret field has a show/hide toggle, search boxes have a ✕ to clear them, and the library's **Clear all** now counts search text.

### Upgrading

* DLC links and version grouping show up for games already in your library after their next metadata refresh. It runs every 24 hours, or an admin can start it now with **Refresh All Game Metadata** under **Administration → Maintenance**.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: show pool membership on library game cards and filter by pool by @drzero42 in https://github.com/drzero42/nexorious/pull/2058
* feat: add a Not Interested play status, hidden from the library by default by @drzero42 in https://github.com/drzero42/nexorious/pull/2062
* feat: link DLC to its game, add DLC from the game's page and flag unfinished DLC by @drzero42 in https://github.com/drzero42/nexorious/pull/2065
* feat: rename the Replay play status to Replaying by @drzero42 in https://github.com/drzero42/nexorious/pull/2067
* feat: show each game once in the library by grouping its IGDB versions by @drzero42 in https://github.com/drzero42/nexorious/pull/2066
* feat: add a show/hide toggle to every password and secret field by @drzero42 in https://github.com/drzero42/nexorious/pull/2072
### Bug fixes
* fix: promote a game to In Progress only when its playtime goes up by @drzero42 in https://github.com/drzero42/nexorious/pull/2056
* fix: clear search boxes with a ✕ and count search text towards Clear all by @drzero42 in https://github.com/drzero42/nexorious/pull/2070


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.116.0...v0.117.0

## 0.116.0 (2026-12-19)

### Summary

* 🎮 Nexorious can now sync your Nintendo eShop library! The digital Nintendo Switch and Switch 2 games your Nintendo Account owns come in from its virtual game cards, including ones you've hidden; borrowed games and add-ons are left out. To connect, you sign in at Nintendo and copy the "Select this person" link back into Nexorious, or let the Browser helper (0.2.0 or later) hand it over for you.
* The Browser helper now also works in Firefox for Android, and the help explains how to pair it there.
* Plus documentation updates.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: sync owned games from the Nintendo eShop by @drzero42 in https://github.com/drzero42/nexorious/pull/2045
* feat: hand over the Nintendo eShop sign-in link with the Browser helper by @drzero42 in https://github.com/drzero42/nexorious/pull/2047
* feat: support Firefox for Android in the Browser helper by @drzero42 in https://github.com/drzero42/nexorious/pull/2049


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.115.0...v0.116.0

## 0.115.0 (2026-12-18)

### Summary

* 🎄 Just in time for Christmas: Nexorious can now sync your Microsoft Store (Xbox) library! Connect by entering a code at Microsoft, and your digital games come in, including Xbox 360 games you bought digitally and played on that account. Game Pass games and games on disc aren't brought in.
* The library's bulk "Change status" and "Remove" work again. They used to fail without telling you; if they fail now, you'll see an error.
* The wishlist has pages now, so you can reach every game on it, not just the first 25.
* Store links now show up while you're reviewing a sync, not only after it finishes. An Epic game with no Store link gets a link that searches Epic's store for it instead.
* You can now pick any of the 76 psprices deal regions on your profile page (only 27 were listed before), so regions such as Austria, Switzerland and Belgium are finally there. They're sorted by name.
* Plus smaller fixes, dependency updates and some build hardening.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: credit IGDB and explain unofficial storefront connections by @drzero42 in https://github.com/drzero42/nexorious/pull/2013
* feat: sync the Microsoft Store (Xbox) library by @drzero42 in https://github.com/drzero42/nexorious/pull/2036
* feat: link Epic games with no Store link to a Store search by @drzero42 in https://github.com/drzero42/nexorious/pull/2040
### Bug fixes
* fix: paginate the wishlist so every wished-for game can be reached by @drzero42 in https://github.com/drzero42/nexorious/pull/2003
* fix: offer every psprices deal region in the profile picker by @drzero42 in https://github.com/drzero42/nexorious/pull/2008
* fix: look up store links as soon as a sync waits for review by @drzero42 in https://github.com/drzero42/nexorious/pull/2010
* fix: keep the library from showing "No games found" past its last page by @drzero42 in https://github.com/drzero42/nexorious/pull/2014
* fix: make the library's bulk status change and remove work by @drzero42 in https://github.com/drzero42/nexorious/pull/2021
### Dependencies
* fix(deps): update go non-major to v0.51.3 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/2004


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.114.1...v0.115.0

## 0.114.1 (2026-12-17)

### Summary

* Helm: the Pre-migration backup now goes to the same volume the server lists backups from. The chart mounts every volume the `main` container has under `STORAGE_PATH` or `BACKUP_PATH` on the `migrate` initContainer too, so a separate backups volume no longer needs a `migrate:` mount (an existing one still works). The chart now refuses to render if the two containers set `STORAGE_PATH` or `BACKUP_PATH` differently.
* If you kept backups on a separate volume mounted only on `main` (the `persistence.backups` example before this release), up to 3 Pre-migration backups may be stranded on the storage PVC under the path the backups volume covers (`/app/storage/backups` by default), hidden by that volume. To recover them, mount the storage PVC without the backups volume; or delete them to reclaim the space.
* `nexorious migrate` and `serve --migrate` now check on every run that they can write to `BACKUP_PATH`, even when no migration is pending, so a bad backup path fails the deploy that introduced it. `--skip-backup` skips the check along with the backup.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Bug fixes
* fix: mount main's storage volumes on the migrate initContainer and check BACKUP_PATH on every run by @drzero42 in https://github.com/drzero42/nexorious/pull/1998


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.114.0...v0.114.1

## 0.114.0 (2026-12-17)

### Summary

* **itch.io sync.** Connect itch.io on the Sync page: approve Nexorious on itch.io and paste the code back. A sync brings in the games in your itch.io library, including bundle games once you've claimed them. Games played in the browser get the new **Web browser** platform. Many itch.io games are small and not in IGDB. Those land in Pending Review with nothing to match them to and can only be skipped, so expect part of your itch.io library not to make it into Nexorious. See [Syncing your storefront libraries](https://nexorious.org/user/sync/#what-an-itchio-sync-brings-in).
* **Browser push notifications.** Turn them on per browser in Profile → Notifications. They get the same event subscriptions as your other channels, and clicking one opens the page it is about. They need HTTPS, and your server needs outbound access to the browsers' push services.
* **Help built in.** Each install now serves the guides for its own version at `/help/`, even while it is migrating, being set up or can't reach its database. The guides are now split into one page per topic, and old links to the one-page guides redirect to the guide's first page. The version footer adds **Help & feedback** and **Report a problem** links, and Report a problem fills in your version.
* **Bulk review actions.** **Skip the rest** skips every game left in Pending Review at once, and **Unskip all** brings back every game in a storefront's Skipped list.
* **Building from source:** the binary now embeds the guides, so build with `make` (or run `make guides` before `go build`). A plain `go build` serves a 404 at `/help/`.
* A failed IGDB search is now retried instead of matching against a partial list of candidates. Also dependency updates and smaller internal fixes.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: serve each install's own guides at /help/ from the binary by @drzero42 in https://github.com/drzero42/nexorious/pull/1967
* feat: split the user and admin guides into a page per topic by @drzero42 in https://github.com/drzero42/nexorious/pull/1972
* feat: browser push notifications as a notification channel by @drzero42 in https://github.com/drzero42/nexorious/pull/1975
* feat: sync the itch.io library by @drzero42 in https://github.com/drzero42/nexorious/pull/1986
* feat: skip the rest of a Sync's games in Pending review at once by @drzero42 in https://github.com/drzero42/nexorious/pull/1988
* feat: unskip all of a storefront's skipped games at once by @drzero42 in https://github.com/drzero42/nexorious/pull/1991
* feat: Help & feedback and Report a problem links in the version footer by @drzero42 in https://github.com/drzero42/nexorious/pull/1992
### Bug fixes
* fix: fail the IGDB search when a title variant's search fails by @drzero42 in https://github.com/drzero42/nexorious/pull/1993
### Dependencies
* fix(deps): update go non-major by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1936


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.113.0...v0.114.0

## 0.113.0 (2026-12-16)

### Summary

* Connect Steam with your profile address or custom URL name; you no longer have to look up your SteamID64. Existing Steam connections are untouched.
* Nexorious can be installed as an app on phones (Add to Home Screen), with its own icon and a title bar that follows the theme. The user guide's "Installing it on your phone" has the steps.
* The Browser helper's install links on the connection cards now go to its listings on addons.mozilla.org and the Chrome Web Store.
* Nexorious now has a public site at https://nexorious.org, with install instructions for every method and the user and admin guides.
* Small fixes: the migrate and setup pages colour the browser's title bar like the app.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: connect Steam with the profile address instead of the SteamID64 by @drzero42 in https://github.com/drzero42/nexorious/pull/1955
* feat: make Nexorious installable as an app on phones by @drzero42 in https://github.com/drzero42/nexorious/pull/1964
* feat: add the public site nexorious.org by @drzero42 in https://github.com/drzero42/nexorious/pull/1966
### Bug fixes
* fix(frontend): link the Browser helper's store listings by @drzero42 in https://github.com/drzero42/nexorious/pull/1953
* fix: use the sidebar colour as theme-color on the migrate and setup pages by @drzero42 in https://github.com/drzero42/nexorious/pull/1958


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.112.0...v0.113.0

## 0.112.0 (2026-12-16)

### Summary

* Humble Bundle, PlayStation, Epic Games Store, GOG and Amazon Games can now get their sign-in from the Browser helper, a new optional add-on for Firefox and Chrome: choose **Get sign-in from this browser** on the storefront's card, sign in at the store, and the helper hands the sign-in to Nexorious instead of you copying a token or cookie by hand. You don't need it: every card still connects the way it does today. The helper is released on its own and is on its way to Firefox Add-ons and the Chrome Web Store. See [Browser helper](https://github.com/drzero42/nexorious/blob/v0.112.0/docs/user-guide.md#browser-helper) in the user guide.
* The version footer (the version, What's new and the update notice) is now on phones and tablets too, at the bottom of the navigation drawer.
* Internal refactoring and small fixes.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat(sync): get a Connection's sign-in from the Browser helper by @drzero42 in https://github.com/drzero42/nexorious/pull/1938
### Bug fixes
* fix(frontend): show the version footer on phones and tablets by @drzero42 in https://github.com/drzero42/nexorious/pull/1903


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.111.0...v0.112.0

## 0.111.0 (2026-12-14)

### Summary

* **PostgreSQL 19 for new installs.** Existing databases stay on 18, mostly. Compose on the default `db` image stops on upgrade until you pin `postgres:18-alpine`. Argo CD and `helm template` users should pin their image first, and the NixOS module refuses to start over an 18 cluster until you set `services.postgresql.package`. See [Upgrading PostgreSQL to a new major version](https://github.com/drzero42/nexorious/blob/v0.111.0/docs/admin-guide.md#upgrading-postgresql-to-a-new-major-version).
* **Every migration packs a parachute.** Each migration run takes a backup first, and if that backup fails, nothing is migrated. Upgrades therefore need a working `pg_dump` and a writable `BACKUP_PATH`. Nexorious keeps the 3 newest pre-migration and pre-restore backups.
* **Imports play by one set of rules.** An unknown platform drops that Copy instead of failing the row. Exports with duplicate or missing IGDB ids now import.
* **Notes get cleaned when they're saved.** Script tags and other junk are stripped, and notes from plain-text imports keep their line breaks.
* **MCP and API clients:** `candidates` is now `matches`, and seven unused endpoints are gone. Use nexctl.
* Plus an admin reset that finally deletes the admin's pools, Steam rate limits you can configure, and the usual pile of fixes and cleanup.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat: start the bundled databases on PostgreSQL 19 by @drzero42 in https://github.com/drzero42/nexorious/pull/1844
* fix(mcp): list an ambiguous ref's results as matches, return a missing colour as null, and accept a tag id in tag filters by @drzero42 in https://github.com/drzero42/nexorious/pull/1873
### Security
* feat: clean personal notes when they are stored by @drzero42 in https://github.com/drzero42/nexorious/pull/1850
### Features
* feat(helm): keep a database's PostgreSQL image on upgrade by @drzero42 in https://github.com/drzero42/nexorious/pull/1840
* feat(api): remove the endpoints no client calls by @drzero42 in https://github.com/drzero42/nexorious/pull/1864
* feat: take a pre-migration backup before every migration run, and keep the 3 newest pre-migration and pre-restore backups by @drzero42 in https://github.com/drzero42/nexorious/pull/1881
* feat(api): answer a missing Copy with "copy not found" by @drzero42 in https://github.com/drzero42/nexorious/pull/1895
* feat(import): run every Import through one pipeline with one set of per-field rules by @drzero42 in https://github.com/drzero42/nexorious/pull/1901
### Bug fixes
* fix(migrate): store the refusal reason before the refused state by @drzero42 in https://github.com/drzero42/nexorious/pull/1837
* fix(sync): refresh the store's sync status after an External game retry by @drzero42 in https://github.com/drzero42/nexorious/pull/1841
* fix(notify): make XMPP DNS lookups work behind the guard and refuse MQTT channels by @drzero42 in https://github.com/drzero42/nexorious/pull/1843
* fix: delete an admin's pools on reset, through each owner module by @drzero42 in https://github.com/drzero42/nexorious/pull/1846
* fix(backup): limit what reading an archive's manifest and contents can cost by @drzero42 in https://github.com/drzero42/nexorious/pull/1849
* fix: answer first-run setup's errors with API error codes by @drzero42 in https://github.com/drzero42/nexorious/pull/1855
* fix(api): answer an unknown Platform or Storefront on a Copy with a coded 422, and simplify the handlers by @drzero42 in https://github.com/drzero42/nexorious/pull/1865
* fix(filter): add filter joins in first-registration order by @drzero42 in https://github.com/drzero42/nexorious/pull/1879
* fix(frontend): send an admin-reset password as typed and refuse one under 8 characters by @drzero42 in https://github.com/drzero42/nexorious/pull/1880
* fix(migrate): hold the app state in one value so it can't be read half-updated by @drzero42 in https://github.com/drzero42/nexorious/pull/1882
* fix(helm): require nexorious.dbEncryptionKey in the README, refuse an empty key, and drop false install-notes warnings by @drzero42 in https://github.com/drzero42/nexorious/pull/1883
* fix: check every new username with one rule by @drzero42 in https://github.com/drzero42/nexorious/pull/1884
* fix(playstationstore): log a warn when the profile read fails during connect by @drzero42 in https://github.com/drzero42/nexorious/pull/1888
* fix(migrate): unlock the migration lock before closing its session by @drzero42 in https://github.com/drzero42/nexorious/pull/1892
* fix(playstationstore): wait on the rate limiter before the profile read and sign-in by @drzero42 in https://github.com/drzero42/nexorious/pull/1893
### Dependencies
* fix(deps): update go non-major by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1835


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.110.0...v0.111.0

## 0.110.0 (2026-12-11)

### Summary

* **New look: Night shelf.** Nexorious has traded its plain grey for a deep blue-violet night theme and a pale lavender daylight theme, the kind of shelf you'd want to show off. Every screen got the makeover. Play-status labels and muted text now have enough contrast to read without squinting, and gold is saved for ratings, so stars actually stand out. In the library, the filters have moved into a sheet so your games stop hiding below the fold. Between tablet and desktop widths the sidebar shrinks to an icon rail. Bookmarked URLs and saved filters keep working; only the clothes changed.
* **Tags that differ only in case are merged.** Tag names are now unique per user regardless of case, so "RPG" and "rpg" are the same tag. When you upgrade, each user's case-variant duplicates are merged into the oldest one, which keeps its name and colour. Downgrading does not split them again. Tag names can now be 100 characters long even with non-ASCII characters (the limit used to count bytes).
* **Large uploads on slow connections work.** Imports and backup restores now have 10 minutes for the file to arrive, up from 30 seconds, so a 2 GB restore through a browser no longer fails unless you are on a fast local network. If an upload still runs out of time, it now says so instead of failing with a confusing error.
* **Keyboard and screen-reader fixes.** You can open games in the library and in pools with the keyboard, and they are real links you can open in a new tab. Only one sidebar item is highlighted at a time, an unknown URL shows a "Page not found" page inside the app, pool and help pages have proper titles, and controls that had no label now have one.
* **Passwords are limited to 72 bytes.** A longer password used to fail with a server error, and is now refused with a clear message. This applies to setup, creating and resetting users, changing your password, and `nexorious reset-password`. Characters outside ASCII take more than one byte. The admin new-user form now asks for at least 8 characters, matching what the server already required.
* **A notification channel blocked by `NOTIFY_BLOCKED_DESTINATIONS`** now gets its own translated error when you send a test, instead of an English sentence inside a generic failure.
* **Helm:** the install notes now show the resource names the chart actually created, and the misleading note saying the release must be named `nexorious` is gone. Any release name works.
* Thanks to @suirindo for fixing the Helm install notes, and to @IzonIcy for the password length fix, their first contribution. Welcome!
* Plus Job-deletion fixes (clearing a library, deleting a user or an admin reset now also stop the deleted Jobs' background tasks), CI fixes and dependency updates.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat(notify): answer a blocked test send with its own error code by @drzero42 in https://github.com/drzero42/nexorious/pull/1816
* feat(frontend): Night shelf UI redesign by @drzero42 in https://github.com/drzero42/nexorious/pull/1817
### Bug fixes
* fix: give upload routes a 10-minute read deadline and report a read timeout as a timeout by @drzero42 in https://github.com/drzero42/nexorious/pull/1765
* fix(helm): use rendered resource names in install notes by @suirindo in https://github.com/drzero42/nexorious/pull/1731
* fix(frontend): make library and pool navigation keyboard- and screen-reader-friendly by @drzero42 in https://github.com/drzero42/nexorious/pull/1777
* fix(ci): fail the PR commit message check on a title with no type by @drzero42 in https://github.com/drzero42/nexorious/pull/1814
* fix(helm): drop the release-name note from the install notes by @drzero42 in https://github.com/drzero42/nexorious/pull/1815
* fix: make tag names unique per user ignoring case by @drzero42 in https://github.com/drzero42/nexorious/pull/1819
* fix: delete Jobs only through the Job lifecycle module by @drzero42 in https://github.com/drzero42/nexorious/pull/1831
* fix(auth): refuse a password over 72 bytes with a length error by @IzonIcy in https://github.com/drzero42/nexorious/pull/1804
### Dependencies
* fix(deps): update go non-major by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1737

## New Contributors
* @IzonIcy made their first contribution in https://github.com/drzero42/nexorious/pull/1804

**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.109.0...v0.110.0

## 0.109.0 (2026-12-10)

### Summary

* **Security fix ([GHSA-2ffc-6jx2-342g](https://github.com/drzero42/nexorious/security/advisories/GHSA-2ffc-6jx2-342g)).** A game's personal notes were shown as raw HTML, so script in a note ran in the browser of whoever opened the game. A note could get there through an imported file someone else prepared, or through a tool holding a write-scoped API key. The game page now keeps only the formatting the notes editor produces; formatting it does not make, such as images, tables or styles from an import, is no longer shown. Upgrade if you import files you did not create, or give write-scoped API keys to tools. Thanks to @Jorgeproduba for reporting it.
* **Security fix ([GHSA-662j-qq4c-wrpj](https://github.com/drzero42/nexorious/security/advisories/GHSA-662j-qq4c-wrpj)).** Requests had no size limit, so anyone who could reach the server, without an account, could exhaust its memory, and an upload could fill its temporary directory. Request bodies are now limited to 1 MB, 50 MB for imports and 2 GB for restoring a backup, and uploads no longer leave temporary files behind. You can delete the `multipart-*` files earlier uploads left in the server's temporary directory. A script that sends more than 1 MB in one API request now gets 413. Upgrade if your instance is reachable by people you do not trust. Thanks to @Jorgeproduba for reporting it.
* **Failed logins are now limited:** 20 per client address and 50 per username in 15 minutes, after which logins are refused until the 15 minutes have passed. **Behind a reverse proxy, set `TRUSTED_PROXIES`** to the proxy's address (`127.0.0.1,::1` for a proxy on the same machine). Without it every user shares the proxy's limit of 20, so one person mistyping can lock everyone out. See the Admin Guide's "Behind a reverse proxy".
* **Nexorious can no longer be shown in an iframe.** Every response now carries security headers and a Content-Security-Policy, so a dashboard that embeds Nexorious stops showing it. A reverse proxy in front of Nexorious can replace the headers to allow it.
* **A password change or reset can revoke all API keys:** a checkbox on Profile and on the admin user page, and `nexctl admin user passwd --revoke-api-keys`. Use it when someone else may have had access to the account.
* **Smaller security fixes:** the database error page no longer redirects to another site, a backup skips symbolic links in the cover art folder, a restore refuses an archive with more than 500,000 entries, and deleting a job, listing a pool's games and the sync page's library lookups now always check the owner.
* The login limit, the security headers, revoking API keys and the smaller fixes above all come from a security review by @Jorgeproduba. Thanks!
* Plus CI updates.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat: send security headers and a Content-Security-Policy by @drzero42 in https://github.com/drzero42/nexorious/pull/1756
### Features
* feat: option to revoke all API keys on a password change or reset by @drzero42 in https://github.com/drzero42/nexorious/pull/1757
* feat: limit failed login attempts by @drzero42 in https://github.com/drzero42/nexorious/pull/1758
### Bug fixes
* fix: harden redirects, backups and ownership queries by @drzero42 in https://github.com/drzero42/nexorious/pull/1754
* fix: sanitize personal notes before showing them by @drzero42 in https://github.com/drzero42/nexorious/pull/1761
* fix: limit request body size and remove upload temp files by @drzero42 in https://github.com/drzero42/nexorious/pull/1763


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.108.0...v0.109.0

## 0.108.0 (2026-12-10)

### Summary

* **Security fix ([GHSA-9xpq-qmjr-w4xw](https://github.com/drzero42/nexorious/security/advisories/GHSA-9xpq-qmjr-w4xw)).** A signed-in user could make the server connect to addresses on its own machine or network through a notification channel, and could exhaust its memory with a channel that answers with endless data. Every send is now limited to 30 seconds and to a fixed amount of response data. Upgrade if anyone but you has an account on your instance. Thanks to @Jorgeproduba for reporting it.
* **Notification channels can no longer send to the server's own machine or to link-local addresses.** A channel addressed as `localhost` or `127.0.0.1` stops working. If a notification service runs on the same machine as Nexorious, set `NOTIFY_BLOCKED_DESTINATIONS=none`. Set it to `private` to also block private network addresses. See the Admin Guide's "Monitoring and operations".
* **Microsoft Teams channels in the old webhook format stop working.** Teams channels now need a Power Automate workflow URL; the User Guide explains how to create one.
* **Two channel URL options changed.** A `timeout` longer than 30 seconds no longer extends a send, and `skiptlsverify` has no effect on web-based services such as Gotify (email channels still honour it).
* **Battle.net is now a storefront** you can pick for a game, and the vglist and Darkadia imports recognise it.
* Internal refactoring.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* fix: bound notification sends and block local destinations by @drzero42 in https://github.com/drzero42/nexorious/pull/1749
### Features
* feat: add Battle.net as a manual-only storefront by @drzero42 in https://github.com/drzero42/nexorious/pull/1748


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.107.0...v0.108.0

## 0.107.0 (2026-12-09)

### Summary

* **Security:** a signed-in user could overwrite the title, description, genre, developer and publisher of a game that other users also have, through the IGDB import endpoint. That is fixed, and an upgrade is recommended.
* **Memory limit:** in a container with a memory limit, the server now sets Go's memory limit to the container limit minus 160 MiB, which leaves room for Legendary and Nile. The default memory for the Helm chart and Compose file goes up from 256 MiB to 384 MiB. If you set your own limit below 320 MiB, no Go limit is set. `GOMEMLIMIT` still wins if you set it. The admin guide's "Memory limit" section explains how it works.
* **Container image:** the server now runs under `tini`, which cleans up the leftover processes each Legendary run used to leave behind. The Helm chart now passes only arguments to the image's entrypoint. If your values override the containers' `command`, switch to `args` so the server runs under `tini`.
* **Epic sync:** the stored Epic sign-in is now just the sign-in. Legendary's game metadata cache moves to its own table on the first sync after the upgrade. Saves are much smaller and use less memory, and the scheduler and the sync status page no longer load the stored sign-in.
* **Adding a game by hand** no longer overwrites a game that already has its metadata. During an Import, a game whose metadata fetch failed is now queued for another fetch right away, instead of waiting for the periodic refresh.
* **Fresher screens:** changing a copy, renaming or deleting a tag, applying a Library health fix, a Rematch, or a Sync or Import that ends now refreshes the lists, stats and pools on screen.
* Home and End now move the cursor in the Add Game, tag and platform/storefront search fields.
* Plus internal refactoring, test infrastructure and dependency updates.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Security
* fix(api): stop igdb-import overwriting a shared game's metadata from custom_overrides by @drzero42 in https://github.com/drzero42/nexorious/pull/1710
### Features
* feat: set a Go memory limit from the container's memory limit by @drzero42 in https://github.com/drzero42/nexorious/pull/1733
### Bug fixes
* fix: write an IGDB game's row in one place, so adding it by hand no longer overwrites it by @drzero42 in https://github.com/drzero42/nexorious/pull/1713
* fix(import): queue a stub's metadata fetch, and fetch an IGDB game in one place by @drzero42 in https://github.com/drzero42/nexorious/pull/1714
* fix(frontend): decide in one place which cached views a change makes stale by @drzero42 in https://github.com/drzero42/nexorious/pull/1719
* fix(frontend): let Home and End move the cursor in search fields by @drzero42 in https://github.com/drzero42/nexorious/pull/1725
* fix(sync): keep legendary's metadata cache out of the stored Epic sign-in by @drzero42 in https://github.com/drzero42/nexorious/pull/1728
* fix(sync): do not read the stored sign-in in the scheduler and the sync status endpoint by @drzero42 in https://github.com/drzero42/nexorious/pull/1730
* fix(docker): run the server under tini so orphaned processes are reaped by @drzero42 in https://github.com/drzero42/nexorious/pull/1732


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.106.0...v0.107.0

## 0.106.0 (2026-12-08)

### Summary
* **Epic Games Store achievements:** an Epic sync now imports achievement progress ("X of Y"), as Steam does. Epic syncs make one extra run per game with achievements, so a large library takes longer to sync.
* **Epic syncs and rate limits:** game metadata is now fetched in batches of up to 25 games. When Epic rate-limits a sync, it waits and retries; if the limit lasts, the sync fails with a clear "rate limited" message instead of a crash.
* **Humble Bundle sync works again:** Humble removed the API the sync used, and it now reads Humble's new library site. **Every Humble connection must be reconnected:** its next sync fails with a sign-in error until you paste the new `ory_session_…` cookie. Games already in your library keep their state. Asset packs, samples and design documents are no longer imported as games.
* **Play status:** an empty play status is now rejected by the API. A database migration resets any invalid stored play status to "Not started", then adds a check constraint for the column.
* Smaller fixes and dependency updates.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat(sync): import Epic Games Store achievement progress by @drzero42 in https://github.com/drzero42/nexorious/pull/1705
### Bug fixes
* fix(sync): read the Humble Bundle library from Humble's new site by @drzero42 in https://github.com/drzero42/nexorious/pull/1692
* fix(sync): stop importing Humble Bundle asset packs, samples and documents as games by @drzero42 in https://github.com/drzero42/nexorious/pull/1694
* fix(api): reject an empty play_status and type status values end to end by @drzero42 in https://github.com/drzero42/nexorious/pull/1698
* fix(db): add a check constraint for user_games.play_status by @drzero42 in https://github.com/drzero42/nexorious/pull/1699
* fix(sync): fetch Epic game metadata in bounded batches and wait out rate limits by @drzero42 in https://github.com/drzero42/nexorious/pull/1704
* fix(sync): let a refused Epic sign-in win over a failed cleanup, and log a tainted run once by @drzero42 in https://github.com/drzero42/nexorious/pull/1707
### Dependencies
* fix(deps): update module github.com/modelcontextprotocol/go-sdk to v1.9.1 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1700


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.105.0...v0.106.0

## 0.105.0 (2026-12-07)

### Summary
* **PostgreSQL 15 or newer is required.** Nexorious no longer starts on PostgreSQL 14 or older: it creates nothing in the database, shows a "PostgreSQL Version Not Supported" page, and `/health` reports `db_version_unsupported`. Once the server is upgraded, a running Nexorious notices within seconds, without a restart.
* **Container image: backup and restore need PostgreSQL 17, 18 or 19.** The image now ships the 17, 18 and 19 client tools, and backup and restore only use the one matching the server's major version. On a 15 or 16 server Nexorious still runs, but backups and restores fail, with a warning on the admin health page and a notification for each missed scheduled backup. If you rely on backups, upgrade the server to 17 or newer before upgrading Nexorious.
* **Backups taken from a PostgreSQL 17 server by an earlier image** were written by `pg_dump` 18. Restoring one into a 17 server may fail, with an error naming both versions; restoring it into 18 or newer works. Take a fresh backup after upgrading.
* **Native packages and the single binary:** backup and restore need the client tools of the server's own major version. For example, Debian 13's 17 client can't back up a 16 server until the 16 client is installed. The Nix package ships the 18 client by default.
* **Helm with CloudNativePG:** the default image moves from the no-longer-maintained `postgresql:18` to `postgresql:18-standard-trixie`. On the default, the chart upgrade restarts the database on the current 18 minor release, and an install with one instance is briefly down. An install that sets `cnpg.imageName` itself is unchanged. The image moves from Debian bullseye to trixie: a cluster created with its own locale may need its text indexes rebuilt, while one the chart created uses the `C` collation and doesn't.
* **Upgrading PostgreSQL is yours to do.** A release never upgrades an existing database's major version. The admin guide now has a step-by-step path for each deployment: [Upgrading PostgreSQL to a new major version](https://github.com/drzero42/nexorious/blob/v0.105.0/docs/admin-guide.md#upgrading-postgresql-to-a-new-major-version).
* **Upgrade nexctl together with the server.** Every storefront's connection now has one shape (`connected`, `credentials_error`, `account`, `disabled`), and sync configs' `is_configured` is now `connected`, also in `nexctl --json` and the MCP `sync_status` tool. A Steam connect with a bad Steam ID or API key answers 400 with an error code. A nexctl and server of different releases show every store as not connected.
* **Stores this server can't sync are marked as such.** Epic Games Store without legendary and Amazon Games without nile show "Unavailable on this server", and a sync of a store that isn't connected or can't run is refused instead of starting a job that fails. The container image now runs legendary 0.21.1.
* **Safer migrations.** A failed migration is no longer recorded as applied, and a killed migration run no longer leaves the migration lock taken.
* **Tracing:** outbound HTTP client spans are now named after the method (`GET`) instead of `HTTP GET`; update any trace filters that use the old names.
* Also: unknown sync frequencies are refused, backup and restore errors are translated, scheduled-backup failures are logged once per slot instead of every minute, the Helm docs name the chart's real resources, and dependencies are updated.

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### ⚠ Breaking changes
* feat: back up and restore with the client matching the PostgreSQL server (container images no longer back up PostgreSQL 15 and 16) by @drzero42 in https://github.com/drzero42/nexorious/pull/1657
### Features
* feat: refuse to run on PostgreSQL 14 or older, with a clear message by @drzero42 in https://github.com/drzero42/nexorious/pull/1647
* feat: sync config reports credentials_error, so the sync pages stop rebuilding it by @drzero42 in https://github.com/drzero42/nexorious/pull/1651
* feat: one connection shape for every storefront, and refuse syncs a store cannot run by @drzero42 in https://github.com/drzero42/nexorious/pull/1670
### Bug fixes
* fix: a failed migration is no longer recorded as applied by @drzero42 in https://github.com/drzero42/nexorious/pull/1644
* fix: a killed migration run no longer leaves the migration lock taken by @drzero42 in https://github.com/drzero42/nexorious/pull/1649
* fix: log a failing scheduled backup once per schedule slot, and skip it quietly while another backup runs by @drzero42 in https://github.com/drzero42/nexorious/pull/1664
* fix: backup and restore refusals answer with an error code by @drzero42 in https://github.com/drzero42/nexorious/pull/1665
* fix: run legendary 0.21.1 in the container image and keep it and nile updated by Renovate by @drzero42 in https://github.com/drzero42/nexorious/pull/1666
* fix: move the CloudNativePG default to a maintained PostgreSQL 18 image by @drzero42 in https://github.com/drzero42/nexorious/pull/1675
* fix: the store sync page no longer sets state from effects by @drzero42 in https://github.com/drzero42/nexorious/pull/1676
* fix: name the chart's real Deployment, pod, Service and ConfigMap in the Helm docs and install notes by @suirindo in https://github.com/drzero42/nexorious/pull/1684
* fix: refuse an unknown sync frequency, and show a failed retry of one game by @drzero42 in https://github.com/drzero42/nexorious/pull/1689
### Dependencies
* chore(deps): update docker.io/library/alpine docker tag to v3.25 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1648
* fix(deps): update go non-major by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1559

## New Contributors
* @suirindo made their first contribution in https://github.com/drzero42/nexorious/pull/1684

**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.104.0...v0.105.0

## 0.104.0 (2026-12-03)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Security
* fix: keep the channel URL and its token out of notification send errors by @drzero42 in https://github.com/drzero42/nexorious/pull/1631
### Features
* feat: API errors carry a translatable code by @drzero42 in https://github.com/drzero42/nexorious/pull/1626
* feat: translate the sign-in, profile and name errors by @drzero42 in https://github.com/drzero42/nexorious/pull/1627
* feat: translate the games, library and sync errors by @drzero42 in https://github.com/drzero42/nexorious/pull/1628
* feat: translate the import, export, job and admin errors by @drzero42 in https://github.com/drzero42/nexorious/pull/1629
* feat: success toasts use the SPA's own text by @drzero42 in https://github.com/drzero42/nexorious/pull/1635
* feat: job and item failures in the user's language by @drzero42 in https://github.com/drzero42/nexorious/pull/1636
* feat: notifications in the user's language by @drzero42 in https://github.com/drzero42/nexorious/pull/1637
* feat: failure notifications give their reason in the user's language by @drzero42 in https://github.com/drzero42/nexorious/pull/1638
* feat: delete-user warning and import source text in the user's language by @drzero42 in https://github.com/drzero42/nexorious/pull/1639


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.103.0...v0.104.0

## 0.103.0 (2026-12-02)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: choose the interface language (i18n foundation) by @drzero42 in https://github.com/drzero42/nexorious/pull/1576
* feat: translate the shell and sign-in by @drzero42 in https://github.com/drzero42/nexorious/pull/1582
* feat: translate games by @drzero42 in https://github.com/drzero42/nexorious/pull/1584
* feat: translate sync, import and jobs by @drzero42 in https://github.com/drzero42/nexorious/pull/1585
* feat: translate pools, tags and library health by @drzero42 in https://github.com/drzero42/nexorious/pull/1588
* feat: translate admin by @drzero42 in https://github.com/drzero42/nexorious/pull/1590
* feat: translate profile and settings by @drzero42 in https://github.com/drzero42/nexorious/pull/1592
* feat: translate relative times by @drzero42 in https://github.com/drzero42/nexorious/pull/1593
* feat: give notification event categories a stable ID by @drzero42 in https://github.com/drzero42/nexorious/pull/1607
* feat: add Spanish as an interface language by @drzero42 in https://github.com/drzero42/nexorious/pull/1616
### Bug fixes
* fix: clear cached data on sign-out by @drzero42 in https://github.com/drzero42/nexorious/pull/1579
* fix: show sync status changes as ownership labels by @drzero42 in https://github.com/drzero42/nexorious/pull/1587


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.102.0...v0.103.0

## 0.102.0 (2026-11-30)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: log when the Epic sync skips legendary or drops a captured snapshot by @drzero42 in https://github.com/drzero42/nexorious/pull/1543
### Bug fixes
* fix: move Steam's connect into the storefront module and report its rate limit by @drzero42 in https://github.com/drzero42/nexorious/pull/1526
* fix: stop GOG and Epic connect echoing upstream errors and credentials in their 400 by @drzero42 in https://github.com/drzero42/nexorious/pull/1531
* fix: tell a rejected Epic code from a legendary crash on sign-in by @drzero42 in https://github.com/drzero42/nexorious/pull/1534
* fix: classify legendary sign-in failures from its error lines and keep a refused Epic sign-in stored by @drzero42 in https://github.com/drzero42/nexorious/pull/1542
* fix(frontend): let the mobile nav drawer scroll so Sign out is reachable by @drzero42 in https://github.com/drzero42/nexorious/pull/1557
* fix(frontend): stop next-themes logging a script-tag error on every load by @drzero42 in https://github.com/drzero42/nexorious/pull/1560


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.101.0...v0.102.0

## 0.101.0 (2026-11-28)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: derive a game's editions instead of storing parent and Child games by @drzero42 in https://github.com/drzero42/nexorious/pull/1453
* feat: decide one edition on its own by @drzero42 in https://github.com/drzero42/nexorious/pull/1457
### Bug fixes
* fix: batch doctor apply/ignore/restore under the 200-id request cap by @drzero42 in https://github.com/drzero42/nexorious/pull/1415
* fix: point MCP sync tool descriptions at sync_status for storefront slugs by @drzero42 in https://github.com/drzero42/nexorious/pull/1417
* fix: paginate the library-health Dismissed list by @drzero42 in https://github.com/drzero42/nexorious/pull/1418
* fix: refuse Skip on a Child game by @drzero42 in https://github.com/drzero42/nexorious/pull/1421
* fix: keep matched games in the unreferenced-games cleanup by @drzero42 in https://github.com/drzero42/nexorious/pull/1424
* fix: clear a child's match when unskipping an unmatched parent by @drzero42 in https://github.com/drzero42/nexorious/pull/1431
* fix: align UI, CLI, MCP and code wording with the glossary by @drzero42 in https://github.com/drzero42/nexorious/pull/1446
* fix: a Child game only inherits the match of its current parent by @drzero42 in https://github.com/drzero42/nexorious/pull/1448
* fix: stub new IGDB games with their IGDB title by @drzero42 in https://github.com/drzero42/nexorious/pull/1465
* fix: count each game once per platform in collection stats by @drzero42 in https://github.com/drzero42/nexorious/pull/1467
* fix: list each game once in a sync's change lists by @drzero42 in https://github.com/drzero42/nexorious/pull/1468
* fix: list a skipped game once and count games, not editions, in the sync status by @drzero42 in https://github.com/drzero42/nexorious/pull/1480
* fix: validate ownership_status in one place and stop storing an empty one on update by @drzero42 in https://github.com/drzero42/nexorious/pull/1499
* fix: stop collection stats miscounting owned games when a platform has no ownership status by @drzero42 in https://github.com/drzero42/nexorious/pull/1503
* fix: stop empty platform or storefront values returning a 500 when adding or updating a platform by @drzero42 in https://github.com/drzero42/nexorious/pull/1504
* fix: reject CSV import mappings with an unknown play status by @drzero42 in https://github.com/drzero42/nexorious/pull/1511
* fix: reject invalid Job and Job item statuses in the database by @drzero42 in https://github.com/drzero42/nexorious/pull/1517
* fix: reject invalid ownership statuses in the database by @drzero42 in https://github.com/drzero42/nexorious/pull/1518
* fix: drop the unused processing Job item status and define the open Job item statuses once by @drzero42 in https://github.com/drzero42/nexorious/pull/1519
* fix: reject unknown status and job_type values on the Jobs endpoints with 400 by @drzero42 in https://github.com/drzero42/nexorious/pull/1521
* fix: return one error shape from the user-game platform handlers by @drzero42 in https://github.com/drzero42/nexorious/pull/1523


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.100.0...v0.101.0

## 0.100.0 (2026-11-23)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat: move refresh and export Jobs onto the Job lifecycle module by @drzero42 in https://github.com/drzero42/nexorious/pull/1393
* feat(helm): optional CloudNativePG Cluster as the database by @drzero42 in https://github.com/drzero42/nexorious/pull/1395
* feat: move import Jobs onto the Job lifecycle module by @drzero42 in https://github.com/drzero42/nexorious/pull/1396
* feat(nexctl): download the new backup from backup create --download by @drzero42 in https://github.com/drzero42/nexorious/pull/1397
* feat: move sync onto the Job lifecycle module by @drzero42 in https://github.com/drzero42/nexorious/pull/1399
* feat: notify when a failing storefront sync works again by @drzero42 in https://github.com/drzero42/nexorious/pull/1406
### Bug fixes
* fix: backfill job_items.created_at stored with the zero time by @drzero42 in https://github.com/drzero42/nexorious/pull/1401
* fix: key store-link refresh items by user and storefront by @drzero42 in https://github.com/drzero42/nexorious/pull/1403
* fix: exclude the pools item from nexorious import progress by @drzero42 in https://github.com/drzero42/nexorious/pull/1404
* fix: keep the sync outage boundary across Reset sync data by @drzero42 in https://github.com/drzero42/nexorious/pull/1407


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.99.0...v0.100.0

## 0.99.0 (2026-11-23)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Features
* feat(sync): add Amazon Games storefront through nile by @Ashkaan in https://github.com/drzero42/nexorious/pull/1315
### Bug fixes
* fix(sync): never let a child game wait on a parent that has no item in the sync by @drzero42 in https://github.com/drzero42/nexorious/pull/1364
* fix(sync): rematch and unskip write the library directly instead of queueing sync work by @drzero42 in https://github.com/drzero42/nexorious/pull/1367
* fix(backup): give every backup a unique id so a restore never overwrites its upload by @drzero42 in https://github.com/drzero42/nexorious/pull/1369
* fix: keep the job queue out of backups and retry a failed River start by @drzero42 in https://github.com/drzero42/nexorious/pull/1371
* fix: add id tiebreak to paginated list ordering by @Ashkaan in https://github.com/drzero42/nexorious/pull/1319
* fix: hold a server whose restore did not finish, and clear in-flight work before Ready by @drzero42 in https://github.com/drzero42/nexorious/pull/1375
* fix(steam): fail sync when owned-games reply has neither games nor game_count by @Ashkaan in https://github.com/drzero42/nexorious/pull/1318
* fix: restore sorting by library fields by @Ashkaan in https://github.com/drzero42/nexorious/pull/1372
* fix: allow 500 games per library page by @Ashkaan in https://github.com/drzero42/nexorious/pull/1373
* fix: return empty library and job pages past the end by @Ashkaan in https://github.com/drzero42/nexorious/pull/1374
* fix: stop background work before a restore, keep the lock throughout, and restart the server afterwards by @drzero42 in https://github.com/drzero42/nexorious/pull/1377
* fix(ui): show the correct count on job progress cards by @Ashkaan in https://github.com/drzero42/nexorious/pull/1350
* fix(sync): don't mark a reconnected store expired from an older sync by @Ashkaan in https://github.com/drzero42/nexorious/pull/1347
* fix: wait for the server to restart after a restore in the web UI and nexctl by @drzero42 in https://github.com/drzero42/nexorious/pull/1378
* fix(nix): put nile 1.2.0 on the server's PATH for Amazon Games sync by @drzero42 in https://github.com/drzero42/nexorious/pull/1379
* fix(ui): sync page fixes and a cheaper connection refresh by @Ashkaan in https://github.com/drzero42/nexorious/pull/1348
* fix: scale the pg_dump timeout with the database size by @drzero42 in https://github.com/drzero42/nexorious/pull/1381
* fix(sync): notify once when a Steam library becomes unavailable by @Ashkaan in https://github.com/drzero42/nexorious/pull/1376
* fix(sync): bind Amazon and Epic failures to the last saved sign-in by @Ashkaan in https://github.com/drzero42/nexorious/pull/1382
* fix(ui): raise the contrast of the "Not Configured" sync badge by @drzero42 in https://github.com/drzero42/nexorious/pull/1383
* fix(sync): give each Epic sign-in and sync its own Legendary directory by @drzero42 in https://github.com/drzero42/nexorious/pull/1384
* fix(sync): back off failing scheduled syncs and notify once per outage by @drzero42 in https://github.com/drzero42/nexorious/pull/1386
* fix(sync): remove Epic session directories left behind by a crash by @drzero42 in https://github.com/drzero42/nexorious/pull/1388

## New Contributors
* @Ashkaan made their first contribution in https://github.com/drzero42/nexorious/pull/1319

**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.98.1...v0.99.0

## 0.98.1 (2026-11-23)

<!-- Release notes generated using configuration in .github/release.yml at main -->

## What's Changed
### Security
* fix: stop setup restore handlers when the no-users check refuses by @drzero42 in https://github.com/drzero42/nexorious/pull/1353
* fix: load restore dumps in psql restricted mode, in one transaction by @drzero42 in https://github.com/drzero42/nexorious/pull/1355
* fix: connect the bundled Postgres as a non-superuser role by @drzero42 in https://github.com/drzero42/nexorious/pull/1361
### Bug fixes
* fix(sync): refuse to mark a library removed when the fetch comes back empty by @drzero42 in https://github.com/drzero42/nexorious/pull/1328
* fix(sync): resume interrupted syncs at startup by @drzero42 in https://github.com/drzero42/nexorious/pull/1330
* fix(sync): fail sync work hard-killed on its last attempt at startup by @drzero42 in https://github.com/drzero42/nexorious/pull/1331
* fix: add id tiebreak to jobs and games list ordering by @drzero42 in https://github.com/drzero42/nexorious/pull/1332
* fix: let the database default apply to unset model timestamps by @drzero42 in https://github.com/drzero42/nexorious/pull/1333
### Dependencies
* fix(deps): update module github.com/labstack/echo/v5 to v5.4.7 by @cloudzero-renovate-operator[bot] in https://github.com/drzero42/nexorious/pull/1308
### Other changes
* ci: credit contributors and group release notes by label by @drzero42 in https://github.com/drzero42/nexorious/pull/1321


**Full Changelog**: https://github.com/drzero42/nexorious/compare/v0.98.0...v0.98.1

## [0.98.0](https://github.com/drzero42/nexorious/compare/v0.97.6...v0.98.0) (2026-11-18)


### Features

* **mcp:** filter and enforce MCP tools by API key scope ([#1280](https://github.com/drzero42/nexorious/issues/1280)) ([0541bb8](https://github.com/drzero42/nexorious/commit/0541bb85d4a25bd90521f7ab2bcd093a3b2aa843))
* **mcp:** MCP server now available over HTTP — AI agents can connect directly to /api/mcp to browse and manage your library, no nexctl needed (disable with MCP_ENABLED=false) ([#1279](https://github.com/drzero42/nexorious/issues/1279)) ([0233d04](https://github.com/drzero42/nexorious/commit/0233d042fbf679496b42bb6da403c3f8482f6fa4))
* **nexctl:** bridge stdio MCP clients to the server's HTTP endpoint ([#1281](https://github.com/drzero42/nexorious/issues/1281)) ([c37a5fe](https://github.com/drzero42/nexorious/commit/c37a5fecfa075edcb02e66ee928efd50bd414f0f))
* **nexctl:** cancel in-flight requests on Ctrl-C/SIGTERM ([#1298](https://github.com/drzero42/nexorious/issues/1298)) ([2491aee](https://github.com/drzero42/nexorious/commit/2491aeee53b31a142ba010b84a0650aa51708027))
* **nexctl:** let account login store a read-scoped key ([#1287](https://github.com/drzero42/nexorious/issues/1287)) ([5c632a3](https://github.com/drzero42/nexorious/commit/5c632a34e9cf53ebf4a6208ef86aeb85cf5bb3a0))


### Bug Fixes

* allow MCP headers in CORS preflight for /api/mcp ([#1291](https://github.com/drzero42/nexorious/issues/1291)) ([73a7e33](https://github.com/drzero42/nexorious/commit/73a7e33c8b1af3cfe3b7ac52a28a526313c1ea1c))
* **backup:** drop stale pool connections after restore ([#1296](https://github.com/drzero42/nexorious/issues/1296)) ([7429025](https://github.com/drzero42/nexorious/commit/7429025faac90eae6e8b1c5d00fff5ea96ebfbec))
* **deps:** build with Go 1.27 ([#1248](https://github.com/drzero42/nexorious/issues/1248)) ([f8b5ee5](https://github.com/drzero42/nexorious/commit/f8b5ee5bd4b1a51ad3a8f1255d79c6e4104843dc))
* **deps:** update dependency @hookform/resolvers to v7 ([#1246](https://github.com/drzero42/nexorious/issues/1246)) ([54014a8](https://github.com/drzero42/nexorious/commit/54014a8ce29aca64f0ab7d240465422dc0056719))
* **deps:** update go non-major ([#1227](https://github.com/drzero42/nexorious/issues/1227)) ([c391e80](https://github.com/drzero42/nexorious/commit/c391e8026ad0a13b17ba2c42dc8ede7dffe3c36c))
* **deps:** update npm non-major ([#1228](https://github.com/drzero42/nexorious/issues/1228)) ([915e9f6](https://github.com/drzero42/nexorious/commit/915e9f69c9680d723ee632065620adac94149e12))
* **mcp:** accept object filter in pool_create/pool_edit ([#1294](https://github.com/drzero42/nexorious/issues/1294)) ([7c0c845](https://github.com/drzero42/nexorious/commit/7c0c8455dc5b0ee279d2e47e22719cb579ea4030))
* **mcp:** don't register /api/mcp when MCP_ENABLED=false ([#1282](https://github.com/drzero42/nexorious/issues/1282)) ([60897cd](https://github.com/drzero42/nexorious/commit/60897cdd99ce5dedb0019b020e62e097e75c1dae))
* **mcp:** reject refs with filter and refuse truncated filter edits ([#1295](https://github.com/drzero42/nexorious/issues/1295)) ([fba501a](https://github.com/drzero42/nexorious/commit/fba501a9c0fbca434fa25a3671a7e021b7db3330))
* **mcp:** report post-edit state from game_edit ([#1290](https://github.com/drzero42/nexorious/issues/1290)) ([090e934](https://github.com/drzero42/nexorious/commit/090e934ae0516b588c725676532be1f1624a3dfb))
* **mcp:** report post-mutation pool state from pool write tools ([#1292](https://github.com/drzero42/nexorious/issues/1292)) ([cabe976](https://github.com/drzero42/nexorious/commit/cabe976fa58079e4987f082374d54639609c2916))
* **nexctl:** don't leave partial files when export/backup download fails ([#1299](https://github.com/drzero42/nexorious/issues/1299)) ([98bebcf](https://github.com/drzero42/nexorious/commit/98bebcf405e3fcd6ec068a504703f4d33a353a41))
* register otelriver as a River plugin so its MetricEmit hook runs ([#1236](https://github.com/drzero42/nexorious/issues/1236)) ([acd8c55](https://github.com/drzero42/nexorious/commit/acd8c55f9e84cd485799b52bb73e8938d58e15d2)), closes [#1216](https://github.com/drzero42/nexorious/issues/1216)
* **sync:** make external-game rematch transactional ([#1300](https://github.com/drzero42/nexorious/issues/1300)) ([e7f6733](https://github.com/drzero42/nexorious/commit/e7f6733cfe62fa65a77095bc22f20396a76687d5))

## [0.97.6](https://github.com/drzero42/nexorious/compare/v0.97.5...v0.97.6) (2026-10-09)


### Bug Fixes

* **deps:** update go non-major ([354c2ca](https://github.com/drzero42/nexorious/commit/354c2ca06fb578d7fd8d5f1de33d32a002076fa1))

## [0.97.5](https://github.com/drzero42/nexorious/compare/v0.97.4...v0.97.5) (2026-09-25)


### Bug Fixes

* disable Echo group auto 404 routes so / serves the SPA ([#1214](https://github.com/drzero42/nexorious/issues/1214)) ([d61bb6f](https://github.com/drzero42/nexorious/commit/d61bb6fda4333c977fef2d0fd7c6cce14e3acbeb))

## [0.97.4](https://github.com/drzero42/nexorious/compare/v0.97.3...v0.97.4) (2026-09-25)


### Bug Fixes

* **nix:** use stdenv.hostPlatform.system in overlay ([#1209](https://github.com/drzero42/nexorious/issues/1209)) ([d2ce524](https://github.com/drzero42/nexorious/commit/d2ce524a37f6b643d84ab972afc2579fb76222c4))

## [0.97.3](https://github.com/drzero42/nexorious/compare/v0.97.2...v0.97.3) (2026-09-25)


### Bug Fixes

* **deps:** update go non-major ([#1194](https://github.com/drzero42/nexorious/issues/1194)) ([613bdc8](https://github.com/drzero42/nexorious/commit/613bdc816025ff5efd515d2c8cd0f86370815e86))
* **deps:** update npm non-major ([#1192](https://github.com/drzero42/nexorious/issues/1192)) ([f0f4285](https://github.com/drzero42/nexorious/commit/f0f428593b961eded231eaef477e2b28cd5ec48c))
* drop river_client dependency ahead of River 0.40 schema migration ([#1206](https://github.com/drzero42/nexorious/issues/1206)) ([f96380f](https://github.com/drzero42/nexorious/commit/f96380fc0ae0b396def535e80904110b394d3dcc))

## [0.97.2](https://github.com/drzero42/nexorious/compare/v0.97.1...v0.97.2) (2026-07-03)


### Bug Fixes

* show Wishlisted badge on pool cards, drop Buy first ([#1195](https://github.com/drzero42/nexorious/issues/1195)) ([04e1e1c](https://github.com/drzero42/nexorious/commit/04e1e1cf09c55e1b31144fce4e426396a2432d46))

## [0.97.1](https://github.com/drzero42/nexorious/compare/v0.97.0...v0.97.1) (2026-06-25)


### Bug Fixes

* make game list and detail actions usable on mobile ([#1188](https://github.com/drzero42/nexorious/issues/1188)) ([29b74cc](https://github.com/drzero42/nexorious/commit/29b74cc47bbeb8fa8e17ecdb59925e2109f9f03f))

## [0.97.0](https://github.com/drzero42/nexorious/compare/v0.96.0...v0.97.0) (2026-06-24)


### Features

* remember expanded Library Health checks across navigation ([#1186](https://github.com/drzero42/nexorious/issues/1186)) ([fd89f32](https://github.com/drzero42/nexorious/commit/fd89f32a0a195bfe0798576cae7fe632553a42ac))

## [0.96.0](https://github.com/drzero42/nexorious/compare/v0.95.0...v0.96.0) (2026-06-24)


### Features

* source missing platform & storefront icons ([#1183](https://github.com/drzero42/nexorious/issues/1183)) ([ca01d22](https://github.com/drzero42/nexorious/commit/ca01d225c720075a24343661a7f0ca9bf60803e3)), closes [#1173](https://github.com/drzero42/nexorious/issues/1173)
* surface platform & storefront icons across the UI ([#1181](https://github.com/drzero42/nexorious/issues/1181)) ([b7c3759](https://github.com/drzero42/nexorious/commit/b7c37598305713555accf048f194bbf82a3e3138)), closes [#1172](https://github.com/drzero42/nexorious/issues/1172)
* user-selectable light/dark/system theme ([#1180](https://github.com/drzero42/nexorious/issues/1180)) ([6a96609](https://github.com/drzero42/nexorious/commit/6a966090e9197213db865dcc0319d0073d65185e)), closes [#1171](https://github.com/drzero42/nexorious/issues/1171)


### Bug Fixes

* dark-mode contrast/legibility audit across all pages ([#1184](https://github.com/drzero42/nexorious/issues/1184)) ([14b3dcf](https://github.com/drzero42/nexorious/commit/14b3dcf713013c51bf01c56230d0feb5cee32f79)), closes [#1179](https://github.com/drzero42/nexorious/issues/1179)
* game detail Back button returns to where you came from ([#1177](https://github.com/drzero42/nexorious/issues/1177)) ([9ee42bf](https://github.com/drzero42/nexorious/commit/9ee42bf83650b487a02ae2a638f6441b024f1064)), closes [#1176](https://github.com/drzero42/nexorious/issues/1176)
* hide decorative brand icons from screen readers ([#1185](https://github.com/drzero42/nexorious/issues/1185)) ([e4dbcff](https://github.com/drzero42/nexorious/commit/e4dbcfff7aceada3a9f601cd5c080c71636f6a8e)), closes [#1182](https://github.com/drzero42/nexorious/issues/1182)

## [0.95.0](https://github.com/drzero42/nexorious/compare/v0.94.1...v0.95.0) (2026-06-24)


### Features

* add Telltale PC storefront ([#1174](https://github.com/drzero42/nexorious/issues/1174)) ([9df3f6b](https://github.com/drzero42/nexorious/commit/9df3f6bcc8141c4b60c01c3da51bd2763d8af6d6))

## [0.94.1](https://github.com/drzero42/nexorious/compare/v0.94.0...v0.94.1) (2026-06-24)


### Bug Fixes

* order platforms and storefronts case-insensitively ([#1168](https://github.com/drzero42/nexorious/issues/1168)) ([c7591e2](https://github.com/drzero42/nexorious/commit/c7591e245328120d1944ac38af26dfd6baad210b))

## [0.94.0](https://github.com/drzero42/nexorious/compare/v0.93.0...v0.94.0) (2026-06-23)


### Features

* move IGDB-ID query inference into the backend search endpoint ([#1160](https://github.com/drzero42/nexorious/issues/1160)) ([0a4e214](https://github.com/drzero42/nexorious/commit/0a4e214156fe0e7a921d13d06f7ca6724bc2e4ba)), closes [#1153](https://github.com/drzero42/nexorious/issues/1153)
* respect user locale for dates; add date-format preference ([#1163](https://github.com/drzero42/nexorious/issues/1163)) ([fa22719](https://github.com/drzero42/nexorious/commit/fa2271901bc77ba03950defb5896e5a69c8f3edc)), closes [#1155](https://github.com/drzero42/nexorious/issues/1155)
* surface storefront link in CLI/MCP sync review flow ([#1164](https://github.com/drzero42/nexorious/issues/1164)) ([ad66811](https://github.com/drzero42/nexorious/commit/ad668116260044547ac72a96cbb2bd9723b668e9)), closes [#1158](https://github.com/drzero42/nexorious/issues/1158)

## [0.93.0](https://github.com/drzero42/nexorious/compare/v0.92.0...v0.93.0) (2026-06-23)


### Features

* link Needs Review games to their storefront page ([#1159](https://github.com/drzero42/nexorious/issues/1159)) ([9cf2d15](https://github.com/drzero42/nexorious/commit/9cf2d15bc67683ce9a3b0ca57999621ed5f16bb3)), closes [#1152](https://github.com/drzero42/nexorious/issues/1152)
* show Steam achievement progress ("X of Y") on user-games ([#1156](https://github.com/drzero42/nexorious/issues/1156)) ([d84f74c](https://github.com/drzero42/nexorious/commit/d84f74c1e01700a58a02da8f8a49470315a72d9f)), closes [#1142](https://github.com/drzero42/nexorious/issues/1142)

## [0.92.0](https://github.com/drzero42/nexorious/compare/v0.91.0...v0.92.0) (2026-06-22)


### Features

* Library Health page (web UI) ([#1150](https://github.com/drzero42/nexorious/issues/1150)) ([05e980f](https://github.com/drzero42/nexorious/commit/05e980fa5a961317826e8f6a9a62dd2dc76ca040)), closes [#1145](https://github.com/drzero42/nexorious/issues/1145)
* library smells detection engine + REST API ([#1148](https://github.com/drzero42/nexorious/issues/1148)) ([6e6fd42](https://github.com/drzero42/nexorious/commit/6e6fd42c2a098e7483de79710de5ea23b1d968cb)), closes [#1144](https://github.com/drzero42/nexorious/issues/1144)
* nexctl doctor command + library_smells MCP tools ([#1151](https://github.com/drzero42/nexorious/issues/1151)) ([c3dab97](https://github.com/drzero42/nexorious/commit/c3dab971f62c3649d23e1047573277dbc54af430)), closes [#1146](https://github.com/drzero42/nexorious/issues/1146)

## [0.91.0](https://github.com/drzero42/nexorious/compare/v0.90.0...v0.91.0) (2026-06-22)


### Features

* in-app changelog ("What's new") with per-user since-last-seen diff ([#1140](https://github.com/drzero42/nexorious/issues/1140)) ([b0fcfb1](https://github.com/drzero42/nexorious/commit/b0fcfb1a6f920d95a6c11970035162d321616a5e)), closes [#1137](https://github.com/drzero42/nexorious/issues/1137)
* **ui:** add a GitHub repository link to the sidebar footer ([#1133](https://github.com/drzero42/nexorious/issues/1133)) ([a28062b](https://github.com/drzero42/nexorious/commit/a28062b7d7cd3776e621f13183ff59a8b650db22))
* **ui:** remember library filters and sorting across sessions ([#1136](https://github.com/drzero42/nexorious/issues/1136)) ([1632d5c](https://github.com/drzero42/nexorious/commit/1632d5ce866bf63bf67d52c17ded5d63d980d14f))


### Bug Fixes

* **observability:** don't count failed ROLLBACK as a DB error ([#1139](https://github.com/drzero42/nexorious/issues/1139)) ([1fb8367](https://github.com/drzero42/nexorious/commit/1fb83671bf10836656c20428fa26ffbad9269b6e))
* **ui:** keep the library tab title visible on Firefox Android ([#1131](https://github.com/drzero42/nexorious/issues/1131)) ([36a8540](https://github.com/drzero42/nexorious/commit/36a8540b6ba9dadfec0f91a395a681bd049d1774)), closes [#1130](https://github.com/drzero42/nexorious/issues/1130)
* **worker:** pace metadata-refresh batch to the IGDB rate limit ([#1138](https://github.com/drzero42/nexorious/issues/1138)) ([c52e65a](https://github.com/drzero42/nexorious/commit/c52e65a1de8e812c46b07f8575d24def9ae7847a))

## [0.90.0](https://github.com/drzero42/nexorious/compare/v0.17.1...v0.90.0) (2026-06-20)


### Features

* **db:** squash migrations into a single v0.90.0 baseline with in-place adopt from v0.17.1 ([#1122](https://github.com/drzero42/nexorious/issues/1122)) ([29e809b](https://github.com/drzero42/nexorious/commit/29e809b7681860645e0076fdcf6d7bc1598e4fe0))
* **nexctl:** add 'backup download --latest' to fetch the most recent backup ([#1125](https://github.com/drzero42/nexorious/issues/1125)) ([75f71a1](https://github.com/drzero42/nexorious/commit/75f71a147c5ff2147987c04586d9d5b964e2cf9f)), closes [#1119](https://github.com/drzero42/nexorious/issues/1119)
* **nexctl:** add 'setup' and 'migrate' commands; ship nexctl in the container image ([#1128](https://github.com/drzero42/nexorious/issues/1128)) ([869bd48](https://github.com/drzero42/nexorious/commit/869bd48677a6a9eb7e3e956498a8ed924cec09b7)), closes [#1123](https://github.com/drzero42/nexorious/issues/1123)
* **nix:** install bash/zsh/fish shell completions for nexorious and nexctl ([#1126](https://github.com/drzero42/nexorious/issues/1126)) ([189d7b2](https://github.com/drzero42/nexorious/commit/189d7b2bb0e8ae8bb02763c608e2b139bc6b053b)), closes [#1120](https://github.com/drzero42/nexorious/issues/1120)

## [0.17.1](https://github.com/drzero42/nexorious/compare/v0.17.0...v0.17.1) (2026-06-19)


### Bug Fixes

* **ci:** give the Helm attest step ghcr.io Docker credentials ([#1115](https://github.com/drzero42/nexorious/issues/1115)) ([6941beb](https://github.com/drzero42/nexorious/commit/6941bebb48f571c36db6dbe496a3771fa1a0dffa))

## [0.17.0](https://github.com/drzero42/nexorious/compare/v0.16.0...v0.17.0) (2026-06-19)


### Features

* add nexctl backup, admin, and config command groups (Phase 6) ([#1090](https://github.com/drzero42/nexorious/issues/1090)) ([ff3f0fe](https://github.com/drzero42/nexorious/commit/ff3f0fe69edce9ca9d4eb73cb5e0676ce505909a))
* add nexctl CLI client (Phase 1: scaffold + account/profile) ([#1081](https://github.com/drzero42/nexorious/issues/1081)) ([3d087a7](https://github.com/drzero42/nexorious/commit/3d087a7b95416ef096ffda8f1747559a2f568d50))
* add nexctl game command group (Phase 2) ([#1083](https://github.com/drzero42/nexorious/issues/1083)) ([80039c0](https://github.com/drzero42/nexorious/commit/80039c0c2fffad6a0f92dab14fc6c8737df9cc13))
* add nexctl game filters command ([#1097](https://github.com/drzero42/nexorious/issues/1097)) ([039a6e3](https://github.com/drzero42/nexorious/commit/039a6e32b0cd54642e7d9abb42a014dd996a73b3)), closes [#1095](https://github.com/drzero42/nexorious/issues/1095)
* add nexctl game stats command ([#1096](https://github.com/drzero42/nexorious/issues/1096)) ([104da4f](https://github.com/drzero42/nexorious/commit/104da4fcfaec86aaf0f2fdf813c363a6a6287487)), closes [#1094](https://github.com/drzero42/nexorious/issues/1094)
* add nexctl import and export command groups (Phase 5) ([#1088](https://github.com/drzero42/nexorious/issues/1088)) ([4fb1a02](https://github.com/drzero42/nexorious/commit/4fb1a020b7a228d178dedcf2aedb30ecf10bf421))
* add nexctl sync and job command groups (Phase 4) ([#1087](https://github.com/drzero42/nexorious/issues/1087)) ([59454dc](https://github.com/drzero42/nexorious/commit/59454dcec731085e3b72222a48dc2698bc39d38c))
* add nexctl tag and pool command groups (Phase 3) ([#1085](https://github.com/drzero42/nexorious/issues/1085)) ([573cbaa](https://github.com/drzero42/nexorious/commit/573cbaa3b0640fe816156cf553c819f7865a9850))
* add tag-assignment endpoint for user-games ([#1065](https://github.com/drzero42/nexorious/issues/1065)) ([4dce23b](https://github.com/drzero42/nexorious/commit/4dce23bd9ce4543f838c31bb2f282d72e306e7cf))
* auto-detect CSV format/mapping when none is specified ([#1105](https://github.com/drzero42/nexorious/issues/1105)) ([c969fea](https://github.com/drzero42/nexorious/commit/c969feae30021fea9db82edbfb6c40f367b14569)), closes [#1089](https://github.com/drzero42/nexorious/issues/1089)
* nexctl version reports client and server version ([#1109](https://github.com/drzero42/nexorious/issues/1109)) ([81f770d](https://github.com/drzero42/nexorious/commit/81f770ddb226f94da674333497ccce7e1a0b5d76))
* **nexctl:** MCP server (Phase 8) ([#1098](https://github.com/drzero42/nexorious/issues/1098)) ([70c2e8c](https://github.com/drzero42/nexorious/commit/70c2e8c6e04410998efb039ce7b1467133a49f3c))
* resolve nexctl game list --pool by name ([#1060](https://github.com/drzero42/nexorious/issues/1060)) ([#1086](https://github.com/drzero42/nexorious/issues/1086)) ([5c9cec2](https://github.com/drzero42/nexorious/commit/5c9cec276acb90fdc7855d677a3f1e4af0923097))


### Bug Fixes

* **deps:** update go non-major to v0.43.0 ([#1101](https://github.com/drzero42/nexorious/issues/1101)) ([9a681e2](https://github.com/drzero42/nexorious/commit/9a681e23037f9ee5d19625d0f75c59d6b594ec10))
* **deps:** update go non-major to v5.2.1 ([#1007](https://github.com/drzero42/nexorious/issues/1007)) ([f029e09](https://github.com/drzero42/nexorious/commit/f029e09b2258d9c1da776a51c5016e530cd9f284))
* enforce API-key read scope on mutating requests ([#1050](https://github.com/drzero42/nexorious/issues/1050)) ([f010108](https://github.com/drzero42/nexorious/commit/f0101088bf926d5709ee68782371c5304c1cb765)), closes [#1049](https://github.com/drzero42/nexorious/issues/1049)
* guard IGDB handlers against nil client ([#1053](https://github.com/drzero42/nexorious/issues/1053)) ([4665d49](https://github.com/drzero42/nexorious/commit/4665d490c2ea2589c10d04f2b06b310a4994a985)), closes [#1051](https://github.com/drzero42/nexorious/issues/1051)
* nexctl backup/export download honor server Content-Disposition filename ([#1107](https://github.com/drzero42/nexorious/issues/1107)) ([613447a](https://github.com/drzero42/nexorious/commit/613447a7f68a94f09619ba78f9ad503aed90c1ba)), closes [#1092](https://github.com/drzero42/nexorious/issues/1092)
* **nexctl:** mirror CLI igdb-id error wording in MCP game_add, test mcp config --profile ([#1110](https://github.com/drzero42/nexorious/issues/1110)) ([bc4d2d3](https://github.com/drzero42/nexorious/commit/bc4d2d371dab8f0a2a8390c3da8b3ef08dd5d8e1)), closes [#1099](https://github.com/drzero42/nexorious/issues/1099)
* **nix:** share one Go vendorHash across server and client, build both in CI ([#1113](https://github.com/drzero42/nexorious/issues/1113)) ([0ec2b3d](https://github.com/drzero42/nexorious/commit/0ec2b3d9f7114af56d238e484d0b8a7f546deb9d))
* promote imported played games to in_progress ([#1063](https://github.com/drzero42/nexorious/issues/1063)) ([ad47b43](https://github.com/drzero42/nexorious/commit/ad47b434c30e6405f193dcf90ffdcf6adb73fa0e)), closes [#1061](https://github.com/drzero42/nexorious/issues/1061)
* render assigned tags on game details page ([#1071](https://github.com/drzero42/nexorious/issues/1071)) ([fe27bdf](https://github.com/drzero42/nexorious/commit/fe27bdf31d7deb88d651b61bc1c8f34ca62f9b8f)), closes [#1064](https://github.com/drzero42/nexorious/issues/1064)
* require authentication for GET /api/version ([#1112](https://github.com/drzero42/nexorious/issues/1112)) ([7f6562d](https://github.com/drzero42/nexorious/commit/7f6562dcbd92521b2e9185bb69489ddc679b7db7)), closes [#1108](https://github.com/drzero42/nexorious/issues/1108)
* return 422 for invalid platform/storefront slug instead of 500 ([#1111](https://github.com/drzero42/nexorious/issues/1111)) ([2be5040](https://github.com/drzero42/nexorious/commit/2be504027728c215ce235a994337fe45f4e283ed)), closes [#1100](https://github.com/drzero42/nexorious/issues/1100)
* stop auto-suggesting genres/categories CSV columns as tags ([#1074](https://github.com/drzero42/nexorious/issues/1074)) ([b9a5088](https://github.com/drzero42/nexorious/commit/b9a50881aebf58be9e80da4415609ccd721160c8)), closes [#1073](https://github.com/drzero42/nexorious/issues/1073)
* stream nexctl multipart uploads instead of buffering in memory ([#1106](https://github.com/drzero42/nexorious/issues/1106)) ([9f38404](https://github.com/drzero42/nexorious/commit/9f3840469893f60d68ab5ff45beb606c1f8fd191)), closes [#1091](https://github.com/drzero42/nexorious/issues/1091)
* type Tag.color as nullable to match API serialization ([#1078](https://github.com/drzero42/nexorious/issues/1078)) ([f65a526](https://github.com/drzero42/nexorious/commit/f65a526b6c364c2cfe37402533c1d1f4805d354c)), closes [#1072](https://github.com/drzero42/nexorious/issues/1072)

## [0.16.0](https://github.com/drzero42/nexorious/compare/v0.15.0...v0.16.0) (2026-06-16)


### Features

* auto-detect known CSV formats on import ([#1035](https://github.com/drzero42/nexorious/issues/1035)) ([e6b053b](https://github.com/drzero42/nexorious/commit/e6b053b46461f0e4e4582c12c83fed0898b3648c)), closes [#1015](https://github.com/drzero42/nexorious/issues/1015)
* auto-guess CSV import column mapping from headers ([#1023](https://github.com/drzero42/nexorious/issues/1023)) ([f0c0bbc](https://github.com/drzero42/nexorious/commit/f0c0bbc8b26bf975c3f5f929feb381799cbf0b4d)), closes [#1021](https://github.com/drzero42/nexorious/issues/1021)
* carry IGDB id through CSV import to skip matching ([#1022](https://github.com/drzero42/nexorious/issues/1022)) ([#1027](https://github.com/drzero42/nexorious/issues/1027)) ([edbf949](https://github.com/drzero42/nexorious/commit/edbf949a3a094ded76a754af2cc203ad695fad61))
* complete JSON export/import round-trip (wishlist, availability, pools) ([#1040](https://github.com/drzero42/nexorious/issues/1040)) ([355fc8f](https://github.com/drzero42/nexorious/commit/355fc8f441adf98038f447cee77ebff60ab955c0))
* Completionator CSV import as a csvmap Config ([#1003](https://github.com/drzero42/nexorious/issues/1003)) ([#1028](https://github.com/drzero42/nexorious/issues/1028)) ([d5f8c86](https://github.com/drzero42/nexorious/commit/d5f8c863e3956536e6621b253858fedf8e57f284))
* first-class Nexorious-CSV import format (own-export round-trip) ([#1034](https://github.com/drzero42/nexorious/issues/1034)) ([3df013c](https://github.com/drzero42/nexorious/commit/3df013c807dfdbfee32d073e18fb90947e4cedf3))
* generic user-mapped CSV import ([#1004](https://github.com/drzero42/nexorious/issues/1004)) ([#1018](https://github.com/drzero42/nexorious/issues/1018)) ([48a29fa](https://github.com/drzero42/nexorious/commit/48a29fab73ccf307f6f21b763f2b295ec79a87e2))
* Grouvee CSV import as a csvmap Config ([#1031](https://github.com/drzero42/nexorious/issues/1031)) ([286c85e](https://github.com/drzero42/nexorious/commit/286c85ea564c79294598d067a360c9938d7ba922)), closes [#1002](https://github.com/drzero42/nexorious/issues/1002)
* vglist library import ([#1012](https://github.com/drzero42/nexorious/issues/1012)) ([78f3b07](https://github.com/drzero42/nexorious/commit/78f3b07bb63bf3b9b5d0589ced2381cac8546956)), closes [#1001](https://github.com/drzero42/nexorious/issues/1001)


### Bug Fixes

* accept vglist wrapper-object export root ([#1036](https://github.com/drzero42/nexorious/issues/1036)) ([281d8b2](https://github.com/drzero42/nexorious/commit/281d8b24831e6c7864a08ddf9c76367566a29f62)), closes [#1029](https://github.com/drzero42/nexorious/issues/1029)
* data race in import/sync title matching; extract source-neutral import pipeline ([#1005](https://github.com/drzero42/nexorious/issues/1005)) ([8979586](https://github.com/drzero42/nexorious/commit/89795864975609bf08eaa4c910a0e4b4601d0394))
* eliminate data races surfaced by -race detector ([#1043](https://github.com/drzero42/nexorious/issues/1043)) ([3c31c31](https://github.com/drzero42/nexorious/commit/3c31c3103a4bfd6f2d84619a2775aabfe6e589bd)), closes [#1013](https://github.com/drzero42/nexorious/issues/1013)

## [0.15.0](https://github.com/drzero42/nexorious/compare/v0.14.0...v0.15.0) (2026-06-14)


### Features

* make Pile of Shame a prominent dashboard stat ([#994](https://github.com/drzero42/nexorious/issues/994)) ([bcdb524](https://github.com/drzero42/nexorious/commit/bcdb5242bd007050d69342a1cb180e4323d710e7)), closes [#967](https://github.com/drzero42/nexorious/issues/967)


### Bug Fixes

* apply ?pool= filter in /api/user-games/ids ([#997](https://github.com/drzero42/nexorious/issues/997)) ([#999](https://github.com/drzero42/nexorious/issues/999)) ([22c86d3](https://github.com/drzero42/nexorious/commit/22c86d3884ca42230277e6fe398d8e4b20210b20))
* apply time_to_beat filter in /api/user-games/ids ([#996](https://github.com/drzero42/nexorious/issues/996)) ([879e7b9](https://github.com/drzero42/nexorious/commit/879e7b966f82828176d351a5d702c6c06565bb89)), closes [#969](https://github.com/drzero42/nexorious/issues/969)
* parse JSON and use count(*) in VictoriaLogs alert rules ([#992](https://github.com/drzero42/nexorious/issues/992)) ([9348c6d](https://github.com/drzero42/nexorious/commit/9348c6df842a56c931951fda65eb512a108ff8c0)), closes [#966](https://github.com/drzero42/nexorious/issues/966)

## [0.14.0](https://github.com/drzero42/nexorious/compare/v0.13.0...v0.14.0) (2026-06-14)


### Features

* add dashboard.allowCrossNamespaceImport for crd mode ([#990](https://github.com/drzero42/nexorious/issues/990)) ([9ef0976](https://github.com/drzero42/nexorious/commit/9ef0976f217496583d38ca05c0de99b39e0c2581)), closes [#965](https://github.com/drzero42/nexorious/issues/965)


### Bug Fixes

* persist docker-compose storage volume and align memory with Helm ([#988](https://github.com/drzero42/nexorious/issues/988)) ([63de1ac](https://github.com/drzero42/nexorious/commit/63de1ac7365ec56c9233ac7dcdb30e3cdcb30e57)), closes [#964](https://github.com/drzero42/nexorious/issues/964)

## [0.13.0](https://github.com/drzero42/nexorious/compare/v0.12.0...v0.13.0) (2026-06-13)


### Features

* bulk pool-membership add endpoint ([#978](https://github.com/drzero42/nexorious/issues/978)) ([5bd4eef](https://github.com/drzero42/nexorious/commit/5bd4eefbe6c45eccc22c7c3b28c8d07919581348)), closes [#975](https://github.com/drzero42/nexorious/issues/975)
* multi-select play status filtering (library + pools) ([#980](https://github.com/drzero42/nexorious/issues/980)) ([a6df879](https://github.com/drzero42/nexorious/commit/a6df87942f8f55ae2df084d833dd3e4a6ee0ff78)), closes [#976](https://github.com/drzero42/nexorious/issues/976)
* per-game pool membership endpoint for Add-to-pool toggle ([#973](https://github.com/drzero42/nexorious/issues/973)) ([f42afef](https://github.com/drzero42/nexorious/commit/f42afefb187d571ae405242a1db8660fd027e9fa)), closes [#971](https://github.com/drzero42/nexorious/issues/971)
* Play Planning backend — pools data model, API, filter primitive, completion hook ([#968](https://github.com/drzero42/nexorious/issues/968)) ([1ed4dfd](https://github.com/drzero42/nexorious/commit/1ed4dfdcebc3bddbc1c5d1e2d750f33d02098fe3)), closes [#955](https://github.com/drzero42/nexorious/issues/955)
* Play Planning frontend — pools page, nav, add-to-pool ([#974](https://github.com/drzero42/nexorious/issues/974)) ([c5a255c](https://github.com/drzero42/nexorious/commit/c5a255cb582a2fe443dca2ff3c274b7db344e2d6)), closes [#956](https://github.com/drzero42/nexorious/issues/956)


### Bug Fixes

* **deps:** update go non-major ([#932](https://github.com/drzero42/nexorious/issues/932)) ([4b99730](https://github.com/drzero42/nexorious/commit/4b99730fd0cd18ff7a72f6796bb823428fb4e7db))
* smooth suggestion → Up Next optimistic move ([#979](https://github.com/drzero42/nexorious/issues/979)) ([effb587](https://github.com/drzero42/nexorious/commit/effb587fc2d76a5e6d83d4930378be9e2b471d8e)), closes [#977](https://github.com/drzero42/nexorious/issues/977)

## [0.12.0](https://github.com/drzero42/nexorious/compare/v0.11.1...v0.12.0) (2026-06-12)


### Features

* add --migrate flag to serve to run migrations on startup ([#950](https://github.com/drzero42/nexorious/issues/950)) ([36c02c4](https://github.com/drzero42/nexorious/commit/36c02c486743dbf82ba74c70f304db3fd3cf0624)), closes [#941](https://github.com/drzero42/nexorious/issues/941)
* add Loki + VictoriaLogs alert rules with opt-in Helm delivery ([#930](https://github.com/drzero42/nexorious/issues/930)) ([f75bf3c](https://github.com/drzero42/nexorious/commit/f75bf3c5e315de3d95f2207c932fcbb005219a9e))
* harden Helm chart for secret rotation and RWO storage ([#933](https://github.com/drzero42/nexorious/issues/933)) ([c10d0a7](https://github.com/drzero42/nexorious/commit/c10d0a7c17eb011de3ca9412f559ee03f5cee6c4))
* metrics-based alert rules (PrometheusRule + VMRule) ([#913](https://github.com/drzero42/nexorious/issues/913)) ([#938](https://github.com/drzero42/nexorious/issues/938)) ([34d04ef](https://github.com/drzero42/nexorious/commit/34d04efa5d033b8fb3ae6d9a74c13bc2586165eb))
* observability deployment — local Grafana stack + Helm ServiceMonitor & dashboard ([#940](https://github.com/drzero42/nexorious/issues/940)) ([8105aa8](https://github.com/drzero42/nexorious/commit/8105aa878f758eb8f19a53a3dc603ce4305d310e)), closes [#912](https://github.com/drzero42/nexorious/issues/912)
* OpenTelemetry metrics foundation + pprof endpoint ([#931](https://github.com/drzero42/nexorious/issues/931)) ([5ac1dcb](https://github.com/drzero42/nexorious/commit/5ac1dcbd2db1088bc8541624dd0bdd4f99ea5f03)), closes [#910](https://github.com/drzero42/nexorious/issues/910)
* opt-in OTLP tracing for the sync pipeline ([#934](https://github.com/drzero42/nexorious/issues/934)) ([3fd94c9](https://github.com/drzero42/nexorious/commit/3fd94c9ca0cb6036783cf72ec645df4ada2a667b))
* sharpen structured logging (correlation ids, leveling, taxonomy) ([#924](https://github.com/drzero42/nexorious/issues/924)) ([42546df](https://github.com/drzero42/nexorious/commit/42546dfdf7757cd7a3bef7c9729ec98740d48afb)), closes [#907](https://github.com/drzero42/nexorious/issues/907)


### Bug Fixes

* close logging gaps blocking log-based alert rules ([#927](https://github.com/drzero42/nexorious/issues/927)) ([4f2d91c](https://github.com/drzero42/nexorious/commit/4f2d91c0f1cd0eb3c9eaadaeb681762eeb26cbff))
* drain in-flight River jobs on graceful shutdown ([#959](https://github.com/drzero42/nexorious/issues/959)) ([bbb3faa](https://github.com/drzero42/nexorious/commit/bbb3faa6111823a74854469a63e937c49ca562f6)), closes [#947](https://github.com/drzero42/nexorious/issues/947)
* harden Helm/deploy observability schema and guards ([#958](https://github.com/drzero42/nexorious/issues/958)) ([06240ae](https://github.com/drzero42/nexorious/commit/06240aea581aa1ac122f658ca103ab1117feda80)), closes [#946](https://github.com/drzero42/nexorious/issues/946)
* harden HTTP surface and finish structured-logging sweep ([#957](https://github.com/drzero42/nexorious/issues/957)) ([2ec50ab](https://github.com/drzero42/nexorious/commit/2ec50ab338b94df81b2c73bf9b1bfe9a6ecc92cb)), closes [#945](https://github.com/drzero42/nexorious/issues/945)
* make alert rules fire and record hard-failed syncs in metrics ([#953](https://github.com/drzero42/nexorious/issues/953)) ([716536c](https://github.com/drzero42/nexorious/commit/716536c0e0a58faa3b6ba676345244fc8987c276)), closes [#944](https://github.com/drzero42/nexorious/issues/944)
* make TestLoad_ObservabilityDefaults hermetic against ambient OTel/pprof env ([#948](https://github.com/drzero42/nexorious/issues/948)) ([8bc997f](https://github.com/drzero42/nexorious/commit/8bc997f6b25896c1fc564db4d8c4e62fc05a40f8)), closes [#936](https://github.com/drzero42/nexorious/issues/936)
* make the logging pipeline see panic and River boundaries ([#952](https://github.com/drzero42/nexorious/issues/952)) ([adae3a5](https://github.com/drzero42/nexorious/commit/adae3a535ff29094ce434290e6e601eb461ce03d)), closes [#943](https://github.com/drzero42/nexorious/issues/943)
* scrub credential-bearing URL queries from logs and persisted errors ([#949](https://github.com/drzero42/nexorious/issues/949)) ([2943879](https://github.com/drzero42/nexorious/commit/2943879c4062d26eb54102089972b50985e3351c)), closes [#937](https://github.com/drzero42/nexorious/issues/937)
* tag retryInsert unsupported job_type log with validation category ([#929](https://github.com/drzero42/nexorious/issues/929)) ([3dbd990](https://github.com/drzero42/nexorious/commit/3dbd99012ae0f88c7959aa8306def99c421c2cf2)), closes [#928](https://github.com/drzero42/nexorious/issues/928)

## [0.11.1](https://github.com/drzero42/nexorious/compare/v0.11.0...v0.11.1) (2026-06-10)


### Bug Fixes

* make container image binary executable ([#922](https://github.com/drzero42/nexorious/issues/922)) ([1ceff88](https://github.com/drzero42/nexorious/commit/1ceff88b913ca8870c321a6b9f6756880394592d))

## [0.11.0](https://github.com/drzero42/nexorious/compare/v0.10.1...v0.11.0) (2026-06-10)


### Features

* native .deb/.rpm packages and release-only build pipeline ([#917](https://github.com/drzero42/nexorious/issues/917)) ([afa7179](https://github.com/drzero42/nexorious/commit/afa717946fb694a27c874929ec8a40e45da5c19b)), closes [#901](https://github.com/drzero42/nexorious/issues/901)
* notify when a newer version is available ([#914](https://github.com/drzero42/nexorious/issues/914)) ([a0c1c47](https://github.com/drzero42/nexorious/commit/a0c1c47b345bf0079e4d42051a3691b5d81880ba)), closes [#899](https://github.com/drzero42/nexorious/issues/899)
* show available updates in the version subcommand ([#916](https://github.com/drzero42/nexorious/issues/916)) ([307157e](https://github.com/drzero42/nexorious/commit/307157ec415ff22f820661aea940464fdb6ba574))


### Bug Fixes

* remove dead tag description field ([#895](https://github.com/drzero42/nexorious/issues/895)) ([#905](https://github.com/drzero42/nexorious/issues/905)) ([2148e8d](https://github.com/drzero42/nexorious/commit/2148e8d3228162c0b26205d08a58cd75e9c16923))

## [0.10.1](https://github.com/drzero42/nexorious/compare/v0.10.0...v0.10.1) (2026-06-09)


### Bug Fixes

* embed only user and admin guides in-app ([#902](https://github.com/drzero42/nexorious/issues/902)) ([aa03b95](https://github.com/drzero42/nexorious/commit/aa03b95bc38b795e5aca688a6bd9bc6bc7984158))
* include embedded docs in container build context ([#904](https://github.com/drzero42/nexorious/issues/904)) ([1cd607a](https://github.com/drzero42/nexorious/commit/1cd607a010ebb92bfb6e7a0000100e5be016c6c6))

## [0.10.0](https://github.com/drzero42/nexorious/compare/v0.9.0...v0.10.0) (2026-06-09)


### Features

* render docs/ guides in-app (embedded markdown viewer) ([#900](https://github.com/drzero42/nexorious/issues/900)) ([f7433f9](https://github.com/drzero42/nexorious/commit/f7433f9b35210db8be7d37d8db417bd1846b1d28)), closes [#887](https://github.com/drzero42/nexorious/issues/887)


### Bug Fixes

* clamp howlongtobeat values to NUMERIC(6,2) column max ([#882](https://github.com/drzero42/nexorious/issues/882)) ([e533dff](https://github.com/drzero42/nexorious/commit/e533dffe13258ce41fe7406f8668ab1f2f6042e5)), closes [#869](https://github.com/drzero42/nexorious/issues/869)
* default is_available to true in HandleCreatePlatform ([#886](https://github.com/drzero42/nexorious/issues/886)) ([ac671e0](https://github.com/drzero42/nexorious/commit/ac671e000f7ee470312ab98edf276a2410f9ae07)), closes [#880](https://github.com/drzero42/nexorious/issues/880)
* detect Epic DLC via metadata.mainGameItem ([#885](https://github.com/drzero42/nexorious/issues/885)) ([461ea86](https://github.com/drzero42/nexorious/commit/461ea863ff331c01f2a70e0d2d6d9e4be41358ad)), closes [#870](https://github.com/drzero42/nexorious/issues/870)
* maintenance start handlers create jobs row and return real job_id ([#892](https://github.com/drzero42/nexorious/issues/892)) ([6ea2c09](https://github.com/drzero42/nexorious/commit/6ea2c09ed5db62dd614daf4eec6b5c34ab708198)), closes [#890](https://github.com/drzero42/nexorious/issues/890)
* prevent stale completed maintenance job from re-appearing on start ([#889](https://github.com/drzero42/nexorious/issues/889)) ([a64a9dd](https://github.com/drzero42/nexorious/commit/a64a9dd5c0ac05fac71bb1db8fcd0f00430da38d)), closes [#884](https://github.com/drzero42/nexorious/issues/884)
* serialize job creation with advisory locks to close TOCTOU duplicate-job races ([#894](https://github.com/drzero42/nexorious/issues/894)) ([ecbe152](https://github.com/drzero42/nexorious/commit/ecbe152bb29b9934aee4fa8a0fa3eeeac6ef9213)), closes [#891](https://github.com/drzero42/nexorious/issues/891)

## [0.9.0](https://github.com/drzero42/nexorious/compare/v0.8.1...v0.9.0) (2026-06-09)


### Features

* deep-link to each storefront's product page from the game details page ([#871](https://github.com/drzero42/nexorious/issues/871)) ([bc1a8bf](https://github.com/drzero42/nexorious/commit/bc1a8bf572a5347361bc574858a94eb24ef0f4e0)), closes [#831](https://github.com/drzero42/nexorious/issues/831)
* link Recent Activity games to their library entry ([#825](https://github.com/drzero42/nexorious/issues/825)) ([#866](https://github.com/drzero42/nexorious/issues/866)) ([e4d91b1](https://github.com/drzero42/nexorious/commit/e4d91b180e87f5eb9c31cb2272306687fcf5e364))
* search IGDB games by bare numeric ID (no `igdb:` prefix) ([#873](https://github.com/drzero42/nexorious/issues/873)) ([e3bd6ca](https://github.com/drzero42/nexorious/commit/e3bd6caea870769d386fe296d0c79434edbb2c3f)), closes [#843](https://github.com/drzero42/nexorious/issues/843)
* set per-platform ownership/hours/acquired in the add-game wizard ([#876](https://github.com/drzero42/nexorious/issues/876)) ([3ca760e](https://github.com/drzero42/nexorious/commit/3ca760efa70c525179a1c28e19a2bf8eb5d48bbb)), closes [#858](https://github.com/drzero42/nexorious/issues/858)
* unify sync-source slugs with storefronts.name (remove epic/psn ↔ catalog mapping) ([#863](https://github.com/drzero42/nexorious/issues/863)) ([b239802](https://github.com/drzero42/nexorious/commit/b2398023917610af287ee8311f216eed48e3cff5))
* wishlist for games the user wants but doesn't own ([#879](https://github.com/drzero42/nexorious/issues/879)) ([e9a6c8c](https://github.com/drzero42/nexorious/commit/e9a6c8c00997995e483c9173e97d2388c9f18cf4)), closes [#867](https://github.com/drzero42/nexorious/issues/867)


### Bug Fixes

* allow adding duplicate platforms with different storefronts ([#848](https://github.com/drzero42/nexorious/issues/848)) ([#857](https://github.com/drzero42/nexorious/issues/857)) ([f21222d](https://github.com/drzero42/nexorious/commit/f21222da0be070515886fd1fd7706e52241aa165))
* **deps:** update go non-major ([#855](https://github.com/drzero42/nexorious/issues/855)) ([b36a0da](https://github.com/drzero42/nexorious/commit/b36a0da556126e9437f2a6ea00cc4fd9dea152e7))
* Humble Bundle connection card link and Enter-to-submit ([#868](https://github.com/drzero42/nexorious/issues/868)) ([#872](https://github.com/drzero42/nexorious/issues/872)) ([a1d55a9](https://github.com/drzero42/nexorious/commit/a1d55a99469589695846612eee5cea07b69324c6))
* identify edit-page platform rows by identity, not name ([#846](https://github.com/drzero42/nexorious/issues/846), [#847](https://github.com/drzero42/nexorious/issues/847)) ([#851](https://github.com/drzero42/nexorious/issues/851)) ([9e5691f](https://github.com/drzero42/nexorious/commit/9e5691f39855ca6aea440f9b0884efc668a136f9))
* name the storefront in the sync.diff "library changes" notification ([#874](https://github.com/drzero42/nexorious/issues/874)) ([35074e4](https://github.com/drzero42/nexorious/commit/35074e4aae6e695651ebbdbe3b762f772735c36a)), closes [#844](https://github.com/drzero42/nexorious/issues/844)
* persist and display per-platform acquired date ([#861](https://github.com/drzero42/nexorious/issues/861)) ([7fb6f23](https://github.com/drzero42/nexorious/commit/7fb6f232ca99b5f6770681425a315309b59615f9)), closes [#849](https://github.com/drzero42/nexorious/issues/849)
* reflect clicked star rating immediately on edit page ([#862](https://github.com/drzero42/nexorious/issues/862)) ([28cde10](https://github.com/drzero42/nexorious/commit/28cde1011481b152e75959d7e7078705e03e2d92))
* surface games already in library on Add Game search ([#856](https://github.com/drzero42/nexorious/issues/856)) ([#859](https://github.com/drzero42/nexorious/issues/859)) ([1cf5d25](https://github.com/drzero42/nexorious/commit/1cf5d25a876f6d7595ced71b3cb4e81da03e5ab3))

## [0.8.1](https://github.com/drzero42/nexorious/compare/v0.8.0...v0.8.1) (2026-06-05)


### Bug Fixes

* accept Darkadia CSV exports with extra feature-toggle columns ([#839](https://github.com/drzero42/nexorious/issues/839)) ([d613a5a](https://github.com/drzero42/nexorious/commit/d613a5a9ae4421c28b960e7a9fc35ea18668bda4))

## [0.8.0](https://github.com/drzero42/nexorious/compare/v0.7.0...v0.8.0) (2026-06-05)


### Features

* auto-dismiss import/export progress box on clean completion ([#833](https://github.com/drzero42/nexorious/issues/833)) ([f4157ef](https://github.com/drzero42/nexorious/commit/f4157efbad3cbd4cbe7fa4a2b0aee27087067a99))
* bring JSON import/export into compliance with v2.0 interchange spec ([#836](https://github.com/drzero42/nexorious/issues/836)) ([11b02d8](https://github.com/drzero42/nexorious/commit/11b02d81fe8d4c4d790884febf072c01965544a3))
* Darkadia CSV import ([#824](https://github.com/drzero42/nexorious/issues/824)) ([cec4547](https://github.com/drzero42/nexorious/commit/cec4547af85fbfaf22d344e2c899422031ac8b49))
* expand manual-workflow reference data ([#818](https://github.com/drzero42/nexorious/issues/818)) ([#829](https://github.com/drzero42/nexorious/issues/829)) ([d59107a](https://github.com/drzero42/nexorious/commit/d59107acfa976ee5ec8e9f8fb8a6c4f290efaf7b))
* **import:** drop Item Details box, add Retry Failed to progress actions ([#755](https://github.com/drzero42/nexorious/issues/755)) ([#811](https://github.com/drzero42/nexorious/issues/811)) ([660374d](https://github.com/drzero42/nexorious/commit/660374d3626568aac85a92f2a43059e53be2ff86))
* **notify:** notify on storefront credential expiry ([#751](https://github.com/drzero42/nexorious/issues/751)) ([#815](https://github.com/drzero42/nexorious/issues/815)) ([d5684d5](https://github.com/drzero42/nexorious/commit/d5684d54d90d22253a1bc2fdd4c0573bc97089d1))
* **sync:** add Humble Bundle sync source ([#766](https://github.com/drzero42/nexorious/issues/766)) ([#819](https://github.com/drzero42/nexorious/issues/819)) ([ebde66c](https://github.com/drzero42/nexorious/commit/ebde66ca44dbcc440bd975f3a640d995181e1f6c))


### Bug Fixes

* **admin:** give the activity date-range filter a visible label ([#816](https://github.com/drzero42/nexorious/issues/816)) ([1b01477](https://github.com/drzero42/nexorious/commit/1b01477c5bd21e212cbcb0bde7b2f9074ad6bfa4))
* **admin:** guard inverted date range in activity filter ([#812](https://github.com/drzero42/nexorious/issues/812)) ([8ed9d2f](https://github.com/drzero42/nexorious/commit/8ed9d2f55850782248b973171f273ee6d009930d))
* **api:** escape ILIKE wildcards in user-supplied filters ([#750](https://github.com/drzero42/nexorious/issues/750)) ([#814](https://github.com/drzero42/nexorious/issues/814)) ([ec0dfd3](https://github.com/drzero42/nexorious/commit/ec0dfd37833bbb36c859eed61548e0b69d4cecfb))
* interpret admin activity date filter in local timezone ([#795](https://github.com/drzero42/nexorious/issues/795)) ([be04f86](https://github.com/drzero42/nexorious/commit/be04f86f5ade4248576c54d7eb4c6f52f7f3c56b))
* make platform/tag selector dropdown lists scroll instead of clipping ([#834](https://github.com/drzero42/nexorious/issues/834)) ([2b3bcaa](https://github.com/drzero42/nexorious/commit/2b3bcaab8c83e617a94573fd08ee6fbaaa9b2334))
* **sync:** drop opaque account-ID line and fix Epic blank "Connected as" ([#802](https://github.com/drzero42/nexorious/issues/802)) ([8a6bde0](https://github.com/drzero42/nexorious/commit/8a6bde0475cf98c9810c3b10cffbccf26380e1a3))
* **sync:** prune dead account-ID fields from connection/status GET responses ([#803](https://github.com/drzero42/nexorious/issues/803)) ([d623da0](https://github.com/drzero42/nexorious/commit/d623da03b812be03edf15de8f0c87a26ad605ab2))
* **sync:** prune dead PSN response fields (region, is_verified) ([#806](https://github.com/drzero42/nexorious/issues/806)) ([a28c9f0](https://github.com/drzero42/nexorious/commit/a28c9f0fb3d26c779f3d7e74e5898b6dff939e79))
* **sync:** stop mirroring Steam credentials into preferences.steam ([#797](https://github.com/drzero42/nexorious/issues/797)) ([c82587a](https://github.com/drzero42/nexorious/commit/c82587acc3e0e255f200e1aed0eb36e4c93ff248))
* **sync:** stop storing dead access_token / user_id in GOG credentials blob ([#808](https://github.com/drzero42/nexorious/issues/808)) ([3616765](https://github.com/drzero42/nexorious/commit/361676502da7e37d02511c48fcb6bda66075c369))
* validate play_status against enum in Darkadia import path ([#837](https://github.com/drzero42/nexorious/issues/837)) ([a5aaccf](https://github.com/drzero42/nexorious/commit/a5aaccfe38f044e618cee39d910d857f28a05e81)), closes [#835](https://github.com/drzero42/nexorious/issues/835)

## [0.7.0](https://github.com/drzero42/nexorious/compare/v0.6.0...v0.7.0) (2026-06-03)


### Features

* **notify:** typed payload contract with handled decode errors ([#791](https://github.com/drzero42/nexorious/issues/791)) ([33269f4](https://github.com/drzero42/nexorious/commit/33269f4018d38c752217da45a98eff13283e051f))
* unify Recent Activity into one component over a generic changes table ([#754](https://github.com/drzero42/nexorious/issues/754)) ([74fe7be](https://github.com/drzero42/nexorious/commit/74fe7bec79db1bd561f9610688370e3c6a0ac442))


### Bug Fixes

* enable gosec and close restore path-traversal / decompression-bomb gaps ([#784](https://github.com/drzero42/nexorious/issues/784)) ([32a7ebe](https://github.com/drzero42/nexorious/commit/32a7ebee2f163befdc4da0a71c31212f6e465e9c)), closes [#781](https://github.com/drzero42/nexorious/issues/781)
* PSN sync imports only owned games, play history sets playtime only ([#776](https://github.com/drzero42/nexorious/issues/776)) ([aa9c597](https://github.com/drzero42/nexorious/commit/aa9c5979fe7b1e8901a323324ffddb5769c27d27))
* redirect running SPA on backend app-state change ([#771](https://github.com/drzero42/nexorious/issues/771)) ([#773](https://github.com/drzero42/nexorious/issues/773)) ([ef8dfb9](https://github.com/drzero42/nexorious/commit/ef8dfb9f9fdb9593b2058ad132eeee56f89a30ec))
* stop dropping Steam Mac platform during sync ([#770](https://github.com/drzero42/nexorious/issues/770)) ([858e837](https://github.com/drzero42/nexorious/commit/858e8374a48365363e1e039eb2eeee5f5fc39695))

## [0.6.0](https://github.com/drzero42/nexorious/compare/v0.5.0...v0.6.0) (2026-06-02)


### Features

* accept full GOG redirect URL when connecting sync ([#743](https://github.com/drzero42/nexorious/issues/743)) ([347fe2d](https://github.com/drzero42/nexorious/commit/347fe2d71ac2ae9328d21816b2180d0c94ef9616))
* add admin activity/events view ([#747](https://github.com/drzero42/nexorious/issues/747)) ([dc8b7bb](https://github.com/drzero42/nexorious/commit/dc8b7bb2d1c2246bb3ac31497f7e79354b63ab4b))
* add reset-password CLI command ([#744](https://github.com/drzero42/nexorious/issues/744)) ([2fd5b75](https://github.com/drzero42/nexorious/commit/2fd5b75bcee2805222e56326a371ae2030a0ffb0))
* add setup CLI command to create the first admin user ([#745](https://github.com/drzero42/nexorious/issues/745)) ([9c14b31](https://github.com/drzero42/nexorious/commit/9c14b31cd167388bcef09fde0be2420ec5c5b250))
* add web UI for managing API keys ([#746](https://github.com/drzero42/nexorious/issues/746)) ([9b53b19](https://github.com/drzero42/nexorious/commit/9b53b198db457666f97e4e3d4522a37f6269f6f3)), closes [#732](https://github.com/drzero42/nexorious/issues/732)
* print help instead of starting server on bare invocation ([#741](https://github.com/drzero42/nexorious/issues/741)) ([18ac3b4](https://github.com/drzero42/nexorious/commit/18ac3b44ea87f34eeb04e16e4cb9a7eea37a8521))


### Bug Fixes

* **deps:** update react monorepo ([#739](https://github.com/drzero42/nexorious/issues/739)) ([ed11dd3](https://github.com/drzero42/nexorious/commit/ed11dd3188089a5c456d22401197d2b169d467b0))

## [0.5.0](https://github.com/drzero42/nexorious/compare/v0.4.0...v0.5.0) (2026-06-01)


### Features

* add notifications ([#738](https://github.com/drzero42/nexorious/issues/738)) ([9dea81c](https://github.com/drzero42/nexorious/commit/9dea81cffc2735c5e9d9b8f03e586e2d5db782bd))
* CLI api-key subcommand for managing API keys ([#626](https://github.com/drzero42/nexorious/issues/626)) ([#733](https://github.com/drzero42/nexorious/issues/733)) ([104e8aa](https://github.com/drzero42/nexorious/commit/104e8aa27d12d8d7a240c76fd130f96100cc618b))
* CLI login/logout/whoami for API-key bootstrap ([#723](https://github.com/drzero42/nexorious/issues/723)) ([4bfbf2d](https://github.com/drzero42/nexorious/commit/4bfbf2d34e6eaba14b4f34971481ea061e4d24f5))
* unify import/export and sync job tracking ([#670](https://github.com/drzero42/nexorious/issues/670)) ([#722](https://github.com/drzero42/nexorious/issues/722)) ([cfe1108](https://github.com/drzero42/nexorious/commit/cfe11080e62b7d1d5b4a9835ac15c6bd75b76848))

## [0.4.0](https://github.com/drzero42/nexorious/compare/v0.3.1...v0.4.0) (2026-06-01)


### Features

* auto-promote play_status to in_progress when hours added ([#725](https://github.com/drzero42/nexorious/issues/725)) ([768db37](https://github.com/drzero42/nexorious/commit/768db37f3d89677db001940bab197327936c387d))

## [0.3.1](https://github.com/drzero42/nexorious/compare/v0.3.0...v0.3.1) (2026-06-01)


### Bug Fixes

* emit full socket path in createLocally DATABASE_URL ([#721](https://github.com/drzero42/nexorious/issues/721)) ([88cedc7](https://github.com/drzero42/nexorious/commit/88cedc77c0fd2d5934b8b935a057f33050767e9e)), closes [#720](https://github.com/drzero42/nexorious/issues/720)
* keep Continue button disabled when migration verification fails ([#715](https://github.com/drzero42/nexorious/issues/715)) ([dd51183](https://github.com/drzero42/nexorious/commit/dd51183a53bc98de96818fdcb4e61a37d80d88e9))
* route single-value URL filters through getOne helper ([#718](https://github.com/drzero42/nexorious/issues/718)) ([6494032](https://github.com/drzero42/nexorious/commit/6494032a319ea3c68926a6c974ae191d27d012a6)), closes [#649](https://github.com/drzero42/nexorious/issues/649)
* use background ctx for dispatch_complete gate write ([#719](https://github.com/drzero42/nexorious/issues/719)) ([01c16dc](https://github.com/drzero42/nexorious/commit/01c16dc07c7291de4b428c3e2376b5a459b0bc09)), closes [#699](https://github.com/drzero42/nexorious/issues/699)

## [0.3.0](https://github.com/drzero42/nexorious/compare/v0.2.0...v0.3.0) (2026-05-31)


### Features

* move sync schedule into header card ([#710](https://github.com/drzero42/nexorious/issues/710)) ([5868f11](https://github.com/drzero42/nexorious/commit/5868f118d05885730259fb0f604783463005e2eb))


### Bug Fixes

* add SESSION_COOKIE_SECURE config flag (default true) ([#703](https://github.com/drzero42/nexorious/issues/703)) ([1f9bb0f](https://github.com/drzero42/nexorious/commit/1f9bb0f2960e12a00a9578e70a0c9911b7decbb5))
* extract GameFiltersValue type to eliminate duplicate filter shape ([#705](https://github.com/drzero42/nexorious/issues/705)) ([23505a4](https://github.com/drzero42/nexorious/commit/23505a466d6d8274ff54a411ac368442a8efe5dc))
* play_status NULL handling — DB default, sync inference, and filter bug ([#706](https://github.com/drzero42/nexorious/issues/706)) ([#707](https://github.com/drzero42/nexorious/issues/707)) ([d0e064b](https://github.com/drzero42/nexorious/commit/d0e064ba350269a0a7035e144c005690c4c89484))
* set per-route page titles to fix mobile Firefox tab title bug ([#702](https://github.com/drzero42/nexorious/issues/702)) ([36ee7b9](https://github.com/drzero42/nexorious/commit/36ee7b93d8b75577982137188c9e0bd52cbbd13e))
* show Continue button after migration instead of auto-redirecting ([#714](https://github.com/drzero42/nexorious/issues/714)) ([b041eec](https://github.com/drzero42/nexorious/commit/b041eec3d3876349d20ab2f0f46a91ad3041db95))
* show platform name in edit form storefront cards and playtime breakdown ([#712](https://github.com/drzero42/nexorious/issues/712)) ([8f8c094](https://github.com/drzero42/nexorious/commit/8f8c094f63285d725a67812181e93a2b96d95e47))
* **test:** mock document.elementFromPoint in JSDOM setup ([22abe00](https://github.com/drzero42/nexorious/commit/22abe00c3f935efbfabba07b1b85b95f0ad77b1c))

## [0.2.0](https://github.com/drzero42/nexorious/compare/v0.1.3...v0.2.0) (2026-05-31)


### Features

* bumps minor, fix: bumps patch, and feat!: bumps major on the 0.x line. ([01e92a1](https://github.com/drzero42/nexorious/commit/01e92a1fc6b102c0f69eaf4e811bf77292b6dfea))
* clear library (user) and reset database (admin) ([#698](https://github.com/drzero42/nexorious/issues/698)) ([b22c846](https://github.com/drzero42/nexorious/commit/b22c846fd8ce2a95094f381fb1c2052ad5483083))


### Bug Fixes

* **jobs:** count pending_review items regardless of parent job status ([#696](https://github.com/drzero42/nexorious/issues/696)) ([019fdd8](https://github.com/drzero42/nexorious/commit/019fdd87bcd68b147c9d1a023e90cfb519f0192e))
* match platforms by igdb_platform_id in manual add flow ([#690](https://github.com/drzero42/nexorious/issues/690)) ([4e49e6b](https://github.com/drzero42/nexorious/commit/4e49e6b2c2a5f0054bd520cfbf14f4f0112429e9))
* **migrate:** clear lastError in TransitionToReady for structural invariant ([#694](https://github.com/drzero42/nexorious/issues/694)) ([8744451](https://github.com/drzero42/nexorious/commit/87444510a274a75c1696975a58c0e6b1e73a42e6))
* prevent dispatch_sync from permanently deadlocking the sync pipeline ([#692](https://github.com/drzero42/nexorious/issues/692)) ([9d0f2e1](https://github.com/drzero42/nexorious/commit/9d0f2e1ed026342c3d046d6767e77230f5916f88))
* stop caching /api/version and display it correctly in the sidebar ([d1dd682](https://github.com/drzero42/nexorious/commit/d1dd682b7a30d84eca4f558b59d80c41d25f328f))


### Miscellaneous Chores

* correct release version ([f65c220](https://github.com/drzero42/nexorious/commit/f65c2201a94b5ce799a5848358f330510a0d68dd))
* release 0.2.0 ([1de8643](https://github.com/drzero42/nexorious/commit/1de86432b8b1fdff2bdeef94691819a244bfa994))

## [0.1.3](https://github.com/drzero42/nexorious/compare/v0.1.2...v0.1.3) (2026-05-30)


### Features

* add version endpoint and sidebar version display ([#678](https://github.com/drzero42/nexorious/issues/678)) ([e48c052](https://github.com/drzero42/nexorious/commit/e48c0522ec870e516dde0939e3813a98a0f10170))


### Bug Fixes

* handle push failures gracefully in renovate rebase workflow ([#685](https://github.com/drzero42/nexorious/issues/685)) ([5e39761](https://github.com/drzero42/nexorious/commit/5e39761e4fdb967793333ecaddf4e732618e82f2))
* use case-insensitive ~ operator for IGDB exact-name queries ([#686](https://github.com/drzero42/nexorious/issues/686)) ([2b2670b](https://github.com/drzero42/nexorious/commit/2b2670b1768601fbc9d4317908e1508143840803)), closes [#680](https://github.com/drzero42/nexorious/issues/680)
* use persist-credentials false and direct remote set-url for PAT auth ([#684](https://github.com/drzero42/nexorious/issues/684)) ([2aaf546](https://github.com/drzero42/nexorious/commit/2aaf5467f19404ce11c8ef186ff5c90589e5b40c))

## [0.1.2](https://github.com/drzero42/nexorious/compare/v0.1.1...v0.1.2) (2026-05-29)


### Bug Fixes

* correct three bugs in HandleRematchExternalGame ([#673](https://github.com/drzero42/nexorious/issues/673)) ([66a6f7c](https://github.com/drzero42/nexorious/commit/66a6f7c33bfcbf26f61ed94993da14f72ac9a889))

## [0.1.1](https://github.com/drzero42/nexorious/compare/v0.1.0...v0.1.1) (2026-05-29)


### Features

* add release branch CI job and NixOS installation docs ([#666](https://github.com/drzero42/nexorious/issues/666)) ([45cdfb2](https://github.com/drzero42/nexorious/commit/45cdfb2c69f54c91fee13f76e455970dd68ffb9e)), closes [#654](https://github.com/drzero42/nexorious/issues/654)
* **ci:** build and upload release binaries on publish ([#663](https://github.com/drzero42/nexorious/issues/663)) ([8869bd9](https://github.com/drzero42/nexorious/commit/8869bd9d8bd204603145ec98b8b068b99488bbe4))


### Bug Fixes

* **ci:** remove package-name to fix release-please component mismatch ([#660](https://github.com/drzero42/nexorious/issues/660)) ([81e58cb](https://github.com/drzero42/nexorious/commit/81e58cb23def00eb108b8e3279c34a1719a04187))
* **ci:** use PAT for release-please to allow downstream workflow triggers ([#662](https://github.com/drzero42/nexorious/issues/662)) ([21fa2f1](https://github.com/drzero42/nexorious/commit/21fa2f1b8435951ec0760e4069c36c07e2263f17))

## 0.1.0 (2026-05-28)

Initial release.

## Changelog

All notable changes to this project will be documented in this file. The
format and version bumping are managed by [release-please](https://github.com/googleapis/release-please);
do not edit this file by hand.
