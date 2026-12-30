---
sidebar:
  order: 1
---

# Getting started

Nexorious is built around a simple idea: a **library** of the games you own and a **wishlist** of the ones you want. You fill both either by hand, a game at a time, or in bulk by **syncing** a storefront account — and whatever you add is enriched automatically with cover art and details from IGDB, so you rarely type more than a title.

If you've just got an account, here's your first ten minutes:

1. **Sign in** with your username and password.
2. **Choose how to fill your library.** If your collection already lives on Steam, GOG, Epic, PlayStation, Humble Bundle, or Amazon Games, go to **Sync** and connect an account — for most people that's the quickest way to get going, since it pulls your whole purchase history in at once. If you only want to track a handful of titles, use **Add Game** to search for them instead. You can do both, and add more anytime.
3. **Match the games a sync could not.** A sync brings most games in automatically; the few it can't match wait in an **Unmatched** list on the storefront's page for you to match or skip. Syncs keep running meanwhile, and the next one tries to match them again.
4. **Explore your Library.** Browse, search, and filter your collection, and start tracking where you are with each game using its **play status**.

The rest of this guide is reference detail — read the parts you need when you need them.

## Signing in and getting around

Open your Nexorious server in a browser and sign in with the username and password you were given (or that you created when first setting up the server). Sessions last a while, so you usually won't have to sign in again every visit. If you have turned on [Two-factor sign-in](#two-factor-sign-in), you are also asked for a code after your password.

Once you're in, everything is reachable from the sidebar on the left (it collapses into a menu on narrow screens):

- **Dashboard** — a landing page with a summary of your collection (see [The dashboard](#the-dashboard)).
- **Library** — your full collection, where you search, filter, and sort.
- **Wishlist** — games you want but don't own yet.
- **Add Game** — search IGDB and add a game to your library or wishlist.
- **Sync** — connect your Steam, PlayStation, GOG, Epic, Humble Bundle, and Amazon accounts so your purchases flow in automatically.
- **Tags** — your own labels for organising games.
- **Import / Export** — bring a collection in from a file, or take yours out.

Your username sits at the top, with links to your **Profile** and to log out.

If you ever see a banner saying IGDB isn't configured or its credentials are invalid, search and metadata enrichment won't work until whoever runs the server fixes it — that's an admin task, covered in the Admin Guide.

### The Command menu

The Command menu takes you to any page, finds any game or pool, changes the game you're looking at, and starts a sync or an export, without leaving the keyboard. Press **Ctrl K** (**⌘ K** on a Mac) on any page, also while you're typing in a text field, or click **Search or go to…** at the top of the sidebar. On a phone, tap the search icon in the top bar: handy in a shop, when you wonder whether you already own a game, and on what. The shortcut does nothing while another dialog is open.

Move with the arrow keys, press **Enter** to pick, and **Esc** to close. Opened empty, the menu lists:

- **The current game** — what you can do with it, under its title (see [below](#acting-on-a-game)).
- **Go to** — every page in the sidebar, your profile, and the sync page of each storefront you've connected.
- **Do** — **Add Game**, **Sync** for each connected storefront, and **Export as JSON** or **CSV**. A sync or an export starts at once, and an export opens the Import / Export page, where you download the file. One that can't start right now, for example because it is already running, is greyed out. **Keyboard shortcuts** lists [every shortcut](#keyboard-shortcuts).

An item that has a shortcut of its own shows it.

Type to find games in your library and wishlist by title, DLC and every version included, and pools by name. A game shows its play status and the platforms you have it on, or that it's on your wishlist. Titles match [as they do in the library](library.md#searching-by-title), except that your notes aren't searched. Titles that start with what you typed come first, and at most 20 games are shown. When you go back from a game you opened this way, you return to the game whose page you were on, or else to your library.

The last item, **Add '…'**, opens Add Game with what you typed already filled in.

#### Acting on a game

On a game's page, the menu starts with actions on that game. In the library, on the wishlist and in a pool, it does so for the game that has the keyboard focus: move to one with **Tab** or [**J** and **K**](#keyboard-shortcuts), then open the menu.

- **Set play status…** — pick a [status](library.md#tracking-your-progress), and the menu closes. A status that finishes the game [takes it out of its pools](planning.md#when-you-finish-a-game).
- **Set rating…** — pick 1 to 5 stars, or no rating.
- **Love** or **Unlove**.
- **Pools…** and **Tags…** — a checklist of your pools or tags. Check one to add it, uncheck it to remove it; each change is saved at once, and the list stays open for more. Type a name that doesn't exist yet to create it.
- **Add platform…**, for a game in your library — pick the platform, then the storefront or **No storefront**. The platforms IGDB lists for the game come first, and what you already have isn't offered, nor are platforms you've [turned off](#platforms). The new copy is marked as owned, with no hours or acquired date.
- **Set ownership…**, **Set hours played…** and **Set acquired date…**, for a game you have on a platform — change that one thing about a copy and leave the rest as it is. Type the hours or the date and press **Enter**; **Clear** removes the date. Hours that a Steam sync keeps up to date can't be set, as on the edit page.
- **Remove platform…** — asks first, then removes a copy with its hours and acquired date. The game stays in your library, even without any copy left.
- **Move to library**, for a game on your wishlist — asks [which platforms you got it on](library.md#wishlist).
- **Edit** — opens the game's edit page.
- **Edit notes** — opens it with the cursor in your notes.
- **Remove** — asks first, then removes the game from your collection.

If you have several copies of the game, an action on a copy asks which one first.

**Esc** goes back one step, and from the first step to the menu, or closes it if you opened the step with [its own shortcut](#keyboard-shortcuts). The menu keeps to the game you opened it on, even if a change takes that game out of the list behind it. The actions aren't offered while you're on a game's edit page, and they never act on the games you've ticked in the library.

### Keyboard shortcuts

Single keys take you around the app without opening the Command menu. Press **?** on any page to see them all.

| Keys | What they do |
|---|---|
| **G** then **D**, **L**, **W** or **A** | Go to the Dashboard, Library, Wishlist or Add Game |
| **G** then **S**, **T**, **P**, **H** or **I** | Go to Sync, Tags, Planning, Library Health or Import / Export |
| **J** / **K** | Next / previous game in the library, on the wishlist or in a pool, or pool on the Planning page |
| Arrow keys | Move from the focused game or pool by row and column |
| **Enter** / **Esc** | Open the focused game or pool / drop the focus |
| **Space** | On the drag handle of a pool, or of a game in a pool: pick it up, and drop it again. The arrow keys move it, **Esc** puts it back. **Shift Tab** goes from a pool or game to its handle |
| **S** / **P** / **T** | Set the play status / choose the pools / choose the tags of the game |
| **L** | Love or unlove the game |
| **E** | Edit the game |
| **/** | Go to the search box on the Library, Tags, Add Game and User Management pages |
| **?** | Show every shortcut |
| **Ctrl Enter** (**⌘ Enter** on a Mac) | Save a game's edit page, also from the notes, or submit the form you're in. In the notes, **Shift Enter** starts a new line within a paragraph |

**S**, **P**, **T**, **L** and **E** act on the same game as [the Command menu](#acting-on-a-game): the one whose page is open, or the one with the keyboard focus in a list.

**J** and **K** start at the first game or pool and stop at the end of the page. In a pool they run through the queue, the candidates and the suggestions. When a change takes the focused game out of the list, the focus moves to the next one, and **Back** on a game's page returns you to that game in its list, as the one on a pool's page does to that pool.

On a storefront's sync page, **J**, **K** and the arrow keys move through the Unmatched games, **M** finds a match and **X** skips: see [Reviewing matches](sync.md#reviewing-matches).

The single keys do nothing while you're typing in a text field, while a dialog or menu is open, or together with Ctrl, Alt or ⌘. If they get in your way, for example with speech input, turn off **Keyboard shortcuts** in your [profile](#your-account). **Ctrl K**, **Ctrl Enter**, **Enter** and **Space** keep working.

### The dashboard

The dashboard shows the games you're playing now, your totals, how your games are spread over the play statuses, your top genres and a few personal stats. It also has three shelves of games from your library:

- **Almost there** — games with 1 to 5 achievements left to unlock, the highest percentage first.
- **100% achievements** — games where you've unlocked every achievement, the most played first. If an update adds achievements to a game, it leaves this shelf until you've unlocked those too.
- **Loved** — the games you've marked as loved, the most played first.

Each shelf shows up to 20 games, and **Show all** opens the full list in your library. Like the library, the shelves leave out DLC and games marked **Not Interested**. A shelf with no games isn't shown.

To make the dashboard your own, press **Customize** at the top. Drag a section by its handle to move it, and uncheck the ones you don't want to see. From the keyboard, press Space on a handle, move the section with the arrow keys, and press Space again to drop it. Changes are saved as you make them and follow you to every device you sign in on. **Reset to default** brings every section back in the original order.

### Installing it on your phone

Nexorious can be installed on a phone like an app, so it opens full screen from its own icon. On Android, open the browser menu and choose **Install app** (or **Add to Home screen**). On an iPhone or iPad, tap **Share** in Safari, then **Add to Home Screen**.

On an iPhone or iPad, the installed app keeps its own sign-in, separate from Safari's, so it asks you to sign in once more after you install it.

If your browser doesn't offer to install it, ask whoever runs the server: installing needs the server to be reached over HTTPS.

## Your account

Open **Profile** from the user menu to manage your own account.

- **Username** — you can change it. The page checks as you type whether the new name is free. Changing it signs you out, so you'll log back in with the new name.
- **Password** — change it by entering your current password and a new one (at least 8 characters). A strength indicator gives you a rough sense of how good the new password is. Changing your password also signs you out. Your API keys keep working unless you tick **Also revoke all my API keys**: tick it when someone else may have had access to your account, since anyone who got into it could have created a key. Scripts and tools that use a revoked key stop working until you give them a new one.
- **Two-factor sign-in** — asks for a code from an authenticator app after your password (see [below](#two-factor-sign-in)).
- **Language** — the language of the interface and your notifications. **Browser default** follows your browser's language (English when your browser's language has no translation); choosing a language keeps it on every device you sign in on. The interface is available in English and Spanish (Español). The sign-in screen always follows your browser. Notifications sent to your notification channels use the language chosen here. With **Browser default**, they use the language of the browser you last opened Nexorious in, the same for every channel, and English until you have opened it in one. The Activity page and test notifications follow the interface. The reason given inside a failure notification is translated when Nexorious knows the cause; raw error text stays in English.
- **Deal region** — the country whose prices you see: for the games you [track the price of](price-tracking.md), and in the PSprices links on wishlisted games.
- **Platforms** — which platforms you're offered when you choose one (see [below](#platforms)).
- **Price tracking** — the storefronts, platforms and minimum discount you start [tracking a game's price](price-tracking.md) with, and how often prices are checked.
- **Keyboard shortcuts** — turns the [single-key shortcuts](#keyboard-shortcuts) on or off, on every device you sign in on. They are on to begin with.
- **API keys** — create keys here if you want to talk to Nexorious from a script or the command-line tool. Each key has a name, a scope, and an optional expiry. A **read** key can only read your data — any attempt to create, change, or delete is rejected — which makes it safe to hand to a script or third-party tool that only needs to look. (It can still search IGDB, which only reads, and connect an [AI agent](ai-chats.md) that gets only the read tools.) A **write** key has full access. A key's full value is shown only once when you create it, so copy it then. You can revoke a key at any time.
- **Notifications** — set up where you want to be notified and what about (see [Notifications](notifications.md)).

At the bottom is a **Clear Library** action. It removes every game from your collection in one go and can't be undone, so it asks you to type a confirmation first. It clears your games — it doesn't delete your account.

### Platforms

The **Platforms** section of your profile decides which platforms you're offered: when you add a game, move one to your library or give it another copy, and in the platform filter of your library and pools, whose storefront filter lists only the storefronts that go with those platforms. The platforms are in groups, such as PlayStation or Nintendo. Older and less common ones, such as Sega Saturn, Commodore 64 and Google Stadia, are off until you tick them. Untick a platform to stop seeing it, or untick a group for all of its platforms at once. Every change is saved right away and applies on every device you sign in on.

A platform you have games on is ticked and can't be turned off. If you turned a platform off and a sync or an import then adds a game on it, it's on for as long as you have a game there. Games on your wishlist don't count, as they have no platform yet.

Turning a platform off only shortens the lists. It changes nothing about your games, and syncs, imports, your stats, [`nexctl`](nexctl.md) and [AI agents](ai-chats.md) still work with every platform.

Every list for choosing a platform ends with **Choose which platforms you see**, which opens the same choices on top of what you're doing. When you close them, the list is up to date and what you had filled in is still there.

### Two-factor sign-in

With Two-factor sign-in on, your password alone is no longer enough to sign in: you also enter a 6-digit code from an authenticator app on your phone, such as Aegis, Google Authenticator or the one in your password manager. It is worth turning on when your server can be reached from the internet.

**To turn it on**, press **Turn on** in the **Two-factor sign-in** section of your profile and enter your password. Scan the QR code with your authenticator app, or type in the secret shown below it, then enter the code the app shows. Nothing changes until that code is accepted. Your other sessions are then signed out, and you can choose to revoke your API keys too.

**Save your Recovery codes.** You get 10 of them, and they are shown only once. Each one works once in place of a code from the app, for when you have lost your phone, so keep them somewhere else than on it. Press **New Recovery codes** to replace them; the old ones stop working.

**When you sign in**, enter your password, then the code. You are asked once per session, on every device. After 5 wrong codes in a row, no code is accepted for 15 minutes.

**To turn it off**, press **Turn off** and enter your password and a code from the app or a Recovery code. To move to a new authenticator app, turn it off and on again.

If you have lost both your authenticator app and your Recovery codes, ask an admin to turn it off for you.

API keys are not affected: scripts, `nexctl` once it is logged in, and AI agents never need a code.
