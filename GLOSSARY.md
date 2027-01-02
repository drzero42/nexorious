# Nexorious

A self-hosted tracker for a personal video-game collection: the games a user owns, wants, and plays, kept in step with their storefront libraries.

## Collection

**Game**:
One video game, whatever platforms, storefronts and editions the user has it on. It is counted and listed once.
_Avoid_: game for a platform release, an edition, or a storefront's copy of a game (an External game)

**DLC**:
A Game that adds to another Game, its parent game: one IGDB types as DLC or Expansion, linked to the parent game. A DLC is its own entry in the library, with its own play status. Episodes, cosmetic packs, ports, mods and seasons are not DLC, even when IGDB links them to a game: an episode is part of how its game was released, so it counts as a game.
_Avoid_: add-on for a cosmetic pack; DLC for a port or a mod

**Owned extra**:
An item a Storefront lists as bought for a Game, its parent game: an expansion, a costume, an unlock key. It is DLC only when IGDB has it as DLC: its Store ID names one DLC there, or its title matches a DLC of that parent game or of the game the parent game is a Version of. Only then is it imported, as a DLC in the library. The others are never shown.
_Avoid_: DLC or add-on for an Owned extra not known to be DLC

**Version**:
One of several IGDB games that are the same Game: an edition such as a Game of the Year edition, a port, an expanded game or an update, each linked step by step to one original. Each version the user has is its own entry in the library, with its own play status; the library can show each game once, by one of its versions. A remake or remaster is a Game of its own, not a version of the game it remakes, and DLC is never a version.
_Avoid_: edition for an IGDB version (an Edition is a storefront's same-title External games); version for a remake or remaster

## Background work

**Job**:
One run of background work started by a user or the system (a sync, an import, an export, or a maintenance refresh), tracked from creation until it has Ended.
_Avoid_: task, run, River job (the queue's unit of execution, of which one Job may have many)

**Job item**:
One unit of work inside a Job: one external game in a sync, one game in an import, one game or one storefront in a refresh, one Seller in a Price check, one Game in a Track all.
_Avoid_: task, row, entry

**Job kind**:
The sort of a Job (sync, import from a given source, export, metadata refresh, store-link refresh, Price check, Track all), which decides how its items are worked and what happens when it ends.
_Avoid_: job type (one input to the kind, not the whole of it)

**Dispatch**:
The first phase of a Job, in which its items are created. A Job cannot complete until its dispatch is done, even if every item created so far has Ended. An export has no items: its dispatch is all of its work.

**Item status**:
While a Job item is Open, its status says who acts next: a worker (`pending`) or, for an import item that is Unmatched, the user (`pending_review`). A sync item never waits on the user. It never records a decision: a Resolution is kept apart from it.

**Possible match**:
An IGDB game a worker considered for a Job item but could not choose with confidence. They are offered to the user while the import item is Unmatched.
_Avoid_: candidate (a game in a pool not yet in its Queue), suggestion, IGDB candidate

**Resolution**:
The IGDB game the user chose for an Unmatched import item. Resolving lets the item end. For a sync game the user's choice is its Match.

**Skip**:
The decision not to add a game to the library: the user's, or the sync's when it judges a title not to be a game and finds no match for it. It ends the game's Open item; in a sync it also stands for later syncs, until the user removes it. In a sync it applies to the game's whole Set of editions, or to one Edition alone when the user asks.

**Ended**:
A Job or Job item whose work is over: completed, failed, skipped (items only), or cancelled. Nothing acts on it again unless the user asks for a Retry. A Job item that has not ended is **Open**: `pending` or `pending_review`.
_Avoid_: finished (a game's play status), terminal, done, unfinished

**Completion**:
The moment a Job becomes completed: its dispatch is done and none of its items wait on a worker or on the user.

**Cancel**:
A user stopping a Job before completion. Its Open items are cancelled with it.

**Fail**:
A Job ending because of an error. Its Open items are cancelled, as with Cancel.

**Ending effects**:
What follows from a Job being completed or failed, or coming to wait on the user: its notifications, a sync's diff, an import's pools. They happen because the Job reached that point, never as part of an item's work.

**Retry**:
Handing a Job's failed items back to a worker. Retrying reopens a completed Job until its next Completion. A failed or cancelled Job cannot be retried.

**Diff**:
The record of what a Job did: what it wrote to the library and what it saw in the storefront. It lists each game once (ADR 0007).
_Avoid_: changes (the table), changelog (the app's release notes)

## Storefront sync

**Sync**:
A Job that brings the library of one Storefront into the Collection, Acquiring the Games found there. It runs on a connected Storefront's schedule or when the user asks. A Battle.net Sync has no Connection: it runs only on a library the user's browser hands over (ADR 0027).
_Avoid_: service (the Storefront you connect), refresh, import (a one-off from a file)

**Connection**:
A user's stored sign-in to a Storefront, made when the user connects it. A Sync needs one, except Battle.net's; disconnecting removes it.
_Avoid_: credentials (what a Connection stores), account, integration

**Browser helper**:
The Nexorious add-on for the user's web browser that hands a Storefront sign-in, or for Battle.net the Handed-over library, from the browser to Nexorious.
_Avoid_: extension, add-on, plugin (in user-facing text)

**Handoff**:
One round of the Browser helper getting something from the browser and giving it to Nexorious: a Storefront sign-in, to make or renew a Connection or to add a sign-in to one (Steam's store sign-in), or, for Battle.net, the Handed-over library, which starts a Sync. The user starts it and approves it each time.
_Avoid_: capture, import, sync

**Handed-over library**:
The games of a Storefront account as the user's own browser read them and gave them to Nexorious, for a Storefront Nexorious may not connect to (Battle.net, ADR 0027). A Sync of such a Storefront runs on one and starts only when one is handed over: by a Handoff, or pasted by the user. It holds no sign-in.
_Avoid_: upload, import, paste (one way of handing it over)

**Pairing**:
The user telling the Browser helper which Nexorious may ask it for Handoffs.
_Avoid_: linking, registering

**External game**:
A game as it appears in a connected storefront's library, matched to at most one IGDB game.
_Avoid_: storefront game

**Match**:
The IGDB game an External game points to. A sync's search finds it, or the user chooses one for an Unmatched game.
_Avoid_: rematch (for a first match)

**External id**:
The storefront's own identifier for an External game, such as a Steam appid. A sync uses it to recognise the game again; it is not the External game's id, which Nexorious assigns.
_Avoid_: external game id (the External game's own id)

**Store ID**:
The ID IGDB keeps for the product of an External game or an Owned extra in its store records, such as a Steam appid or a PlayStation Store concept. It is the External id for most storefronts; a PlayStation Store game's External id is its title ID, and one concept can be the Store ID of several of the user's games.
_Avoid_: IGDB store ID, concept ID (outside the PlayStation Store)

**Store link**:
The storefront's product page for an External game.
_Avoid_: store URL, store page link

**Store search link**:
A search on the storefront for an External game's title, offered in place of a Store link the storefront gives no way to find. Only Epic Games Store games get one.
_Avoid_: search URL, fallback link

**Same-title game**:
An External game of the same user and storefront with the same title as another, whatever its match and skip. Same-title games that also agree on their Decision are Editions of each other; the others are not, but a game without a Decision can take one of theirs as its Precedent.
_Avoid_: duplicate, related game

**Edition**:
The editions of an External game are the External games of the same user and storefront that have the same title, the same match and the same skip. Nothing stores which games are editions: two games are editions for as long as they agree. A sync gives a game without a decision the decision of the oldest same-title game that has one; Match, Skip and Unskip act on every edition unless the user decides one edition alone, which makes it differ and so leaves the set; the storefront list shows the editions as one entry.
A Listing's edition is something else: there, "edition" is the everyday word for what a Seller sells (Standard, Deluxe).
_Avoid_: child game, parent, sibling, family

**Set of editions**:
An External game together with all its Editions. Match, Skip and Unskip act on the whole set unless the user decides one edition alone, the storefront list and the ignored list show it as one entry, and the review badge and the sync status count count it once. A sync lists a set once under "Removed from storefront", when its last available edition leaves; while a Same-title game without a Decision is still available it is not listed, since that game is about to join the set.
_Avoid_: family, group, duplicates

**Decision**:
An External game's match and its skip, together. A game has a decision when it is matched or skipped, and none when it is neither. Editions share one decision.
_Avoid_: resolution (the user's choice for an Unmatched import item), item status (it never records a decision)

**Precedent**:
The decision a sync gives an External game that has none: that of the oldest same-title game (same user, storefront and title) that has one. A game takes its precedent instead of being searched, and before it would be left Unmatched. A game whose store ID names one IGDB game is matched to that game instead: precedent applies only when the store ID names no game or several, or was never looked up.
_Avoid_: inheriting, the parent's match

**Settle**:
After a sync's search matches an External game with confidence, or the sync matches it by its store ID, its same-title games that the same sync left Unmatched without a decision take that match by precedent and are written to the Library. Only a match is taken: a game whose precedent is a skip stays Unmatched.
_Avoid_: reclaiming River jobs left running at startup (`joblifecycle.ReclaimRunning`), which was also called settle before #1451

**Unmatched**:
A game the user still has to match or skip. An External game is Unmatched when it is not skipped, points to no IGDB game and its sync item has not failed: a sync could not choose its match, the user unskipped it before it was ever matched, or a sync stopped before reaching it. It stores this state (ADR 0019) and keeps no Job waiting: it waits for the user's Match or Skip, for a later sync to match it while it is still in the storefront library, or to take the decision of a same-title game that has one. An import item is Unmatched while its status is `pending_review`: it keeps its import's Job waiting until the user resolves or skips it, as an import keeps no record of its rows besides its items.
_Avoid_: pending review, needs review

**Rematch**:
A Match of an External game that already has one, to a different IGDB game. The library is updated at once; a Rematch is not a Job.
_Avoid_: resolve (a Resolution is the user's choice for an Unmatched import item)

**Unskip**:
Removing a Skip from an External game and its Editions, or from one Edition alone when the user asks. A matched game is written to the Library at once; one that was never matched becomes Unmatched.
_Avoid_: unignore, restore (undoes an Ignore in Library health)

## Price tracking

**Seller**:
Who a Listing is bought from: a Storefront itself, or a key seller whose product redeems on a Storefront. A Storefront's own Seller goes by the Storefront's name. A key seller has a name of its own, the same in every language, that says where the key redeems: "Humble Bundle (Steam key)".
_Avoid_: shop, store, vendor

**Listing**:
One product a Seller offers for a Game on the Wishlist, such as "Hades II on Steam". Choosing the Listing also chooses the edition (Standard, Deluxe). A Game can have any number of Listings, each a different product, and each may have a maximum price in its own currency.
_Avoid_: Store link (which belongs to an External game), offer, deal

**Price target**:
What the user is willing to pay for a Game on the Wishlist: a minimum discount on the Game, and the maximum prices on its Listings. It is met when either holds on any Listing.
_Avoid_: price alert, threshold

**Wanted Platforms**:
The Platforms a user wants a Game on the Wishlist on: those chosen for that Game or, until then, the user's default ones, which a tracked Game keeps when the default changes. Only products for one of them become Listings.
_Avoid_: preferred platforms, target platforms

**Wanted Storefronts**:
The Storefronts a user would buy a Game on the Wishlist from: those chosen for that Game or, until then, the user's default ones, which a tracked Game keeps when the default changes. Only products there become Listings.
_Avoid_: preferred stores, tracked stores

**Price check**:
A Job that looks up the current price of every Listing of one user.
_Avoid_: price sync, price refresh

**Track all**:
A Job that starts tracking every Game on one user's Wishlist that isn't tracked, with their defaults and without asking which product to follow.
_Avoid_: bulk track, mass tracking

**Deal region**:
The country whose prices a user sees, one per user.
_Avoid_: locale, store region

**Gone**:
What a Listing is when its product can no longer be bought from the Seller in any region, even if its page still exists. A product that is only not sold in the Deal region is not Gone.
_Avoid_: delisted, unavailable

## Import and export

**Import**:
A Job that brings Games from a file into the Collection once, merging with what is already there. Unlike a Sync, it does not repeat.
_Avoid_: migration, sync

**Import source**:
Where an Import's file comes from: a Nexorious export, vglist, or CSV from another tracker.
_Avoid_: format (JSON or CSV, the file type), provider

**Preset**:
A known tracker's CSV layout, such as Darkadia or Grouvee, which a CSV Import recognises by its header row and reads with no setup.
_Avoid_: format (JSON or CSV, the file type), template, profile

**Mapping**:
The user's statement of which column of a CSV file holds which field, for a CSV Import with no Preset.
_Avoid_: column config, schema

**Export**:
A Job that writes the user's whole Collection to a file, as JSON (complete) or CSV (a flatter summary).
_Avoid_: backup (an admin's copy of the whole server)

## Library health

**Library health**:
The set of Checks run over a user's collection to find data that looks wrong or out of date.
_Avoid_: library smells (a Smell is one tier of Checks, not the whole feature), doctor (the name of the `nexctl` command, not of the feature)

**Check**:
One rule in Library health, such as "Wishlisted yet owned". It flags the games that break it, and belongs to one of two tiers: Inconsistency or Smell.
_Avoid_: detector, smell (a tier of Checks, not one Check)

**Flagged game**:
A game that a Check currently reports. It stays flagged until its data no longer breaks the Check, or until it is Ignored for that Check.
_Avoid_: finding, issue, flagged item

**Inconsistency**:
The tier of Checks whose Flagged games have data that is wrong and probably needs fixing.

**Smell**:
The tier of Checks whose Flagged games have data that looks out of date or incomplete and might be worth updating, but is not wrong.
_Avoid_: suggestion (a pool's matching game), nudge

**Apply**:
Running an auto-fixable Check's fix on some or all of its Flagged games. It is always scoped to one Check. Checks that are not auto-fixable leave the fix to the user.
_Avoid_: fix all, apply suggestion (a Suggestion belongs to a pool)

**Ignore**:
Telling one Check to stop flagging one game. Other Checks still apply to the game. **Restore** undoes it. For the Check of a match its store disagrees with, an Ignore covers one storefront entry instead, until its store names another game.
_Avoid_: dismiss, un-dismiss

## Collection

**IGDB game**:
A game as recorded in IGDB, the shared catalogue Nexorious takes titles, covers and other details from. Many users' Games can point to the same IGDB game.
_Avoid_: game (the user's own record), title, metadata

**Game**:
A user's own record of one IGDB game: their play status, rating, notes, tags and Copies. A user has at most one Game per IGDB game.
_Avoid_: user game, entry, title

**Collection**:
All of a user's Games: the Library and the Wishlist together.
_Avoid_: account, catalogue

**Library**:
The Games in a user's Collection that are not on the Wishlist.
_Avoid_: owned games (a Library Game's Copies may be borrowed, rented or no longer owned)

**Wishlist**:
The Games a user wants but has not Acquired. A Game leaves the Wishlist when it is Acquired.

**Custom cover**:
An image a user chose for one of their Games, shown to them instead of the IGDB game's cover.
_Avoid_: artwork, cover override

**Copy**:
One way a user has a Game, as in a Copy of Celeste: one Platform and, optionally, the Storefront it came from, with its own Ownership status, acquired date and hours played. A Game can have several Copies, on different Platforms or on one Platform from different Storefronts: Celeste on PC from Steam, on PC from Epic, and on Nintendo Switch as a cartridge is three Copies of Celeste.
_Avoid_: platform (the hardware a Copy runs on), platform row, platform entry, ownership

**Platform**:
What a user has a Game on, such as PC (Windows) or PlayStation 5. One Platform can have several Copies of a Game, from different Storefronts, such as Steam, GOG and Epic on PC (Windows). A headset, add-on, or regional or related model IGDB lists on its own counts as the Platform it belongs to: PlayStation VR as PlayStation 4, Super Famicom as Super Nintendo (SNES), Amiga CD32 as Amiga.
_Avoid_: storefront (where a Copy came from), system, console

**Storefront**:
Where a Copy came from, such as Steam, GOG, the PlayStation Store, or Physical for a disc or cartridge. A Copy may have none recorded.
_Avoid_: platform (what a Copy runs on), store, shop, launcher

**Play history**:
A Storefront's record of the Games an account has played, with how long and when, or with their achievement counts. It lists what was played, not what is owned, so a sync can add hours or achievement counts to a Copy from it but never takes it as showing that a Copy exists.
_Avoid_: activity, playtime (the hours themselves)

**Achievement progress**:
How many of a Game's achievements the user has unlocked, out of how many there are, taken from its Copy with the highest share unlocked. A Game whose Copies have no achievement counts has none.
_Avoid_: completion (Completed is a play status), progress (a play status synonym)

**Ownership status**:
How the user has a Copy: owned, borrowed, rented, through a subscription, or no longer owned.

**Acquire**:
Recording that the user got a Game, by adding one or more Copies, whether by hand, through a sync or through an import. An Acquired Game is in the Library, and leaves the Wishlist if it was there.
_Avoid_: promote (a Candidate entering a Queue), buy

**Move to library**:
The user's action of Acquiring a Game on their Wishlist by hand, choosing its Copies. `nexctl` and MCP call it `acquire`.
_Avoid_: add to library (for a Game not yet in the Collection), mark as owned

**Remove**:
Taking a Game out of the Collection, with its Copies. The IGDB game is untouched.
_Avoid_: delete (for things that cease to exist, such as a tag or a pool)

**Loved**:
A user's mark that a Game is a favourite.
_Avoid_: favorite, favourite, starred

**Tag**:
A label of the user's own choosing, attached to Games. Deleting a Tag leaves the Games alone.
_Avoid_: label, category

## Play status

**Play status**:
Where the user is with a Game: Not Started, In Progress, Completed, Mastered, Dominated, Shelved, Dropped, Not Interested, or Replaying. A Game has one play status, whatever its Copies.
_Avoid_: progress, state

**Not Interested**:
The play status of a Game the user owns but never means to play. Unlike Dropped, the user never started it; unlike Not Started, it is not waiting to be played.
_Avoid_: junked, won't play, ignored (an Ignore in Library health), skipped (a Skip in a sync), dismissed

**Replaying**:
The play status of a Game the user is playing through again, after beating it before. It means a replay in progress, not a plan to replay: a game the user means to replay goes in a pool. When the replay ends, the game goes back to the Beaten status it had.
_Avoid_: replay (as a status name), want to replay

**Finished**:
A game whose play status means the user has no further plans to play it: Completed, Mastered, Dominated, Dropped, or Not Interested. A game leaves every pool when it becomes Finished; the user can still add a Finished game to a pool to plan playing it again.
_Avoid_: ended (a Job's state), terminal, done

**Beaten**:
A Finished game the user played through: Completed, Mastered, or Dominated, but not Dropped or Not Interested.
_Avoid_: finished (also includes Dropped and Not Interested), completed (one of the three statuses)

## Planning

**Pool**:
A named collection of games the user plans to play, in their library or wishlist. A game can be in several pools at once.
_Avoid_: list, backlog

**Queue**:
The ordered part of a pool: the games the user has placed in the order they mean to play them. Its first game is **Play Next**.
_Avoid_: up next

**Candidate**:
A game in a pool that is not in its Queue yet. Promoting it places it in the Queue; demoting it takes it back out.
_Avoid_: candidate for any other meaning (an ambiguous name's possible matches, IGDB games offered in match review)

**Suggestion**:
A game from the user's library or wishlist that matches a pool's filter but is not in the pool yet. Finished games are never Suggestions.
_Avoid_: match, recommendation

## Notifications

**Channel**:
A place a user's notifications are sent: a Shoutrrr channel or a Push channel. Which events reach it is decided by the user's subscriptions, the same for every channel.
_Avoid_: target, destination

**Shoutrrr channel**:
A Channel given as a Shoutrrr URL the user typed, such as an ntfy, Gotify or Pushover address.
_Avoid_: URL channel, service

**Push channel**:
A Channel that is one browser on one device, where a user turned on push notifications. It belongs to the last user who turned it on there, and ends when that user logs out in that browser.
_Avoid_: browser channel, device, web push subscription

**Blocked destinations**:
The addresses the server refuses to connect to when sending a notification, set by the admin for the whole server: the server's own machine and link-local addresses (`local`, the default), those and private networks (`private`), or none (`none`).
_Avoid_: destination policy, SSRF guard

## Administration

**Backup**:
A copy of the server's database and cover art, taken by the admin, on a schedule, or by Nexorious itself before a step it cannot undo.
_Avoid_: export (one user's games), dump, snapshot

**Pre-migration backup**:
The Backup Nexorious takes before an upgrade's migrations change the database; the way back to the release that ran before the upgrade.
_Avoid_: pre-upgrade backup

**Pre-restore backup**:
The Backup Nexorious takes before a restore replaces the database; the way back when the restored database turns out wrong.
_Avoid_: rollback backup

## Signing in

**Two-factor sign-in**:
Signing in that needs an Authenticator code or a Recovery code after the password, turned on by the user for themselves.
_Avoid_: 2FA (in user-facing text), MFA, account security

**Authenticator code**:
The 6-digit code from the user's authenticator app.
_Avoid_: OTP, token

**Recovery code**:
A one-time code that stands in for an Authenticator code when the authenticator app is lost.
_Avoid_: backup code (a Backup is something else)

## Navigation

**Command menu**:
The search box a user opens from anywhere in the app to go to a page, find a Game or Pool by name, or act on what they are looking at.
_Avoid_: command palette, quick switcher, omnibar, search (the filter on the Library)

## Documentation

**Guide**:
A page of the user or admin documentation. Each Guide has one text, read on nexorious.org for the latest release or in an install's Help.
_Avoid_: docs, manual

**Help**:
The Guides as an install serves them, written for the version it runs (ADR 0016).
_Avoid_: the guides (when meaning the copy an install serves), docs
