# Steam library sync: research

Research for [#2081](https://github.com/drzero42/nexorious/issues/2081): what the Steam sign-in
the Connection stores can read, which call lists the DLC an account owns, and what links a DLC
to its base game. Checked 2026-12-25 against one real account, with the Web API key and SteamID
its Steam Connection stores, with a list saved from a browser signed in to the store, and with
the account's own refresh token.

Markers used below:

- **[measured]**: seen here, on a real account or on the public store.
- **[inferred]**: my conclusion, not stated by Valve or any source.
- **[reported]**: said by a third party, not checked here.
- **[not measured]**: an open point this research did not test.

## Summary

- **The Web API key cannot list owned DLC.** `IPlayerService/GetOwnedGames` returns games only,
  whatever flags it is given, and every other call that could tell refuses a user's key.
  **[measured]**
- **A signed-in store session can.** `https://store.steampowered.com/dynamicstore/userdata/`
  lists the ID of every app the account owns, DLC included, in `rgOwnedApps`. **[measured]** It
  answers only to the store's session cookie, a sign-in Nexorious stores only when the user adds one (#2081).
- **What an app is, and its base game, need no sign-in.**
  `IStoreBrowseService/GetItems` on `api.steampowered.com` answers for 100 apps a call, with no
  key: each app's type, name, platforms and `related_items.parent_appid`. **[measured]**

So importing owned Steam DLC is possible, at the price of a second Steam sign-in: a stored
refresh token the server renews the store cookie from. That renewal is measured below and
works. The credential is close to full account access, so #2081 made it optional: the Web API
key stays the sign-in, and the user may add the refresh token for DLC.

## The sign-ins

| Sign-in | Stored today | Reads |
|---|---|---|
| Web API key + SteamID | Yes; never expires | The games the account owns, with playtime. No DLC. |
| Store session cookie (`steamLoginSecure` on `store.steampowered.com`) | No; made for each sync | Every owned app ID, DLC included. Lasts ~24 h. |
| Refresh token (`steamRefresh_steam` on `login.steampowered.com`) | Yes, when the user adds one | Mints a store cookie on demand; lasts ~200 days. |
| None | n/a | Any app's type, name, platforms and parent. |

The Browser helper research left Steam on the manual key because the key never expires and a
captured sign-in gained nothing
([browser-extension-sign-ins.md](browser-extension-sign-ins.md)). Owned DLC is the first thing
only the store session reads.

## Renewing the store session

The store cookie (`steamLoginSecure`) lasts about 24 hours, so a sync cannot rely on a stored
one. It is minted from a longer-lived refresh token, the `steamRefresh_steam` cookie
`login.steampowered.com` sets at sign-in. On the account checked the refresh token's own
`rt_exp` was 211 days out; other projects report about 200. **[measured]** **[reported]**

A server mints a fresh store cookie from the refresh token in two requests, with no browser and
no password: **[measured]**

1. `POST https://login.steampowered.com/jwt/finalizelogin`, multipart, with `nonce` the refresh
   token's JWT (the part after `<steamid>||`), a fresh `sessionid`, and a `redir`. It answers a
   `steamID` and a `transfer_info` list, one entry per Steam domain.
2. `POST` the `store.steampowered.com` entry's `url` with its `nonce`, `auth` and the `steamID`.
   The reply sets a fresh `steamLoginSecure`, good for about 24 hours.

Measured 2026-12-25 against the account's own refresh token:

- **It works from a server**, with no browser: the minted cookie read the account's 914 owned
  apps. **[measured]**
- **The token is not tied to the address it was issued on.** A token issued on one network
  minted a working cookie from another. **[measured]**
- **The token does not rotate on this path.** The same refresh token minted a cookie twice in a
  row; `finalizelogin` handed back no new one. So a sync stores the token once and reuses it
  until it expires. **[measured]**
- **The nonce is the JWT alone** (the part after `<steamid>||`); sending the whole cookie value
  is refused with `AccessDenied`. **[measured]**

The refresh token is set only when the sign-in chose to stay signed in, and it is `HttpOnly`,
so it is read from a request's `Cookie` header, not from the page's scripts. **[measured]**
Storing it is storing a credential close to full account access, where the Web API key is
read-only: that is why it is optional.

## Handing over the refresh token with the Browser helper

A cookie found in the browser may hold a token Steam has ended, so a Handoff has Steam check it
first (#2143). Requests made without an account, 2026-12-25: **[measured]**

| Request to `login.steampowered.com` | Answer |
|---|---|
| `/jwt/refresh?redir=<store sign-in page>`, no cookie | 302 to the store's sign-in page |
| the same, with a made-up token in `steamRefresh_steam` | the same 302, and the cookie is deleted |
| `/favicon.ico` | 200 |
| `/`, `/robots.txt` or an unknown page | 302 |

The helper may read the tab's address on `login.steampowered.com` only, so it cannot tell the
store from the blank page a tab opens on. It opens the icon, which stays on the host, sends the
tab from there to `/jwt/refresh`, and takes the cookie once the address can no longer be read.

Run in Chromium and Firefox on the desktop, with a made-up cookie: Steam deleted it before the tab
left the host, so the Handoff kept waiting, and it handed over the next cookie set. **[measured]**

Run in Firefox on the desktop, already signed in to a real account: Steam kept the cookie and sent
the tab on, and the Handoff added the store sign-in. **[measured]**

## Owned games: the Web API key

`GET https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/` with `key` and `steamid`
is the library the sync reads. On the account checked: **[measured]**

| Call | Apps | DLC among them |
|---|---|---|
| `include_appinfo=true`, as the sync calls it | 461 | none of the account's owned DLC |
| plus `include_played_free_games`, `include_free_sub`, `skip_unvetted_apps=false`, `include_extended_appinfo` | 463 | none |
| `appids_filter` set to two owned DLC app IDs | `{"response":{"game_count":0}}` | none |

`include_extended_appinfo` adds `has_dlc` to a game's entry (also `has_market`, `has_workshop`,
`capsule_filename`). It says the game has DLC in the store, not that the account owns any.
**[measured]**

An owned DLC and an app the account does not own get the same answer from `appids_filter`, so
the call cannot be used to ask about one DLC either. **[measured]**

The other calls that could tell refuse a user's key: **[measured]**

| Call | Answer |
|---|---|
| `IStoreBrowseService/GetDLCForApps` (with or without `steamid`) | 401 |
| `ISteamUser/CheckAppOwnership` | 403 |
| `ISteamUser/GetPublisherAppOwnership` | 403 |
| `IPlayerService/GetSingleGamePlaytime` | 403 |

Whether `GetDLCForApps` accepts the store session's token in place of a key, and what it then
returns, is **[not measured]**.

## Owned apps: the store session

`GET https://store.steampowered.com/dynamicstore/userdata/` answers one JSON object. Its
`rgOwnedApps` is a flat list of app IDs, with no type and no title; `rgOwnedPackages` lists the
owned packages the same way. **[measured]**

Without a store session it answers 200 with the same keys and every list empty, so an expired
session looks like an account that owns nothing. **[measured]** A reader must tell the two
apart, or a sync with a dead session would remove every Owned extra. On the account checked a
signed-in answer always holds the games `GetOwnedGames` lists, so an `rgOwnedApps` that lacks
them is a dead session. **[inferred]**

The answer is reported to be cached by Steam, so a purchase can take a while to show.
**[reported]**

On the account checked: **[measured]**

- `rgOwnedApps` holds 914 app IDs; `GetOwnedGames` with every flag holds 463. All 463 are among
  the 914, so the session's list is a superset of the key's.
- Of the 451 apps only the session lists:

| The store's answer for the app | Apps |
|---|---|
| Type 4 (DLC), with a parent | 262 |
| No store record (see [Apps the store does not know](#apps-the-store-does-not-know)) | 177 |
| Type 11 (soundtrack), with a parent | 6 |
| Type 0 (game): two with a parent, two without | 4 |
| Type 14, with a parent | 1 |
| Type 2 (a mod) | 1 |

## What an app is: the store browse call

`GET https://api.steampowered.com/IStoreBrowseService/GetItems/v1/?input_json=<JSON>` needs no
key and no session. **[measured]** The request names the apps and what to return:

```json
{
  "ids": [{"appid": 1232257}, {"appid": 397540}],
  "context": {"language": "english", "country_code": "DK"},
  "data_request": {"include_basic_info": true, "include_platforms": true}
}
```

It returns one `store_items` entry per app asked for. `id` is always the app asked for; `appid`
is the same for an app with a record, but `0` for most without one. The other fields that
matter: **[measured]**

| Field | On a game | On a DLC |
|---|---|---|
| `success` | `1` | `1` |
| `type` | `0` | `4` |
| `name` | the game's title | the DLC's title |
| `related_items.parent_appid` | absent | the base game's app ID |
| `platforms` | `windows`, `mac`, `steamos_linux` booleans (a false one is left out) | same |

100 apps in one call are answered in about 0.4 s; 300 are refused with HTTP 400, likely for the
length of the URL. **[measured]** The 914 owned apps take ten calls, the 451 the key does not
list take five.

Other types seen: `11` on soundtracks, `2` on a mod, and `14` on five old apps (the Civilization
IV titles, Wasteland 2: Director's Cut, Eufloria). **[measured]**

### The type is not a safe test alone

- **A game can be typed DLC.** "The Vanishing of Ethan Carter Redux" is type 4 with the original
  game as its parent, yet it is a game of its own and `GetOwnedGames` lists it. **[measured]**
- **A DLC can be typed game.** "Sleeping Dogs: Ghost Pig" and "Saints Row IV - Reverse Cosplay
  Pack" are type 0, each with a parent. **[measured]**

What holds for both: an app that `GetOwnedGames` lists is a game in the library, and an owned
app it does not list that has a parent is an extra of that parent. **[inferred]**

### Apps the store does not know

190 of the 914 owned apps (13 of them in the key's library) are answered with `success: 15`
and no type, name or parent, from Denmark and from the US alike. The store's `appdetails`
answers `success: false` for the ones tried. **[measured]** They are apps without a store
record: delisted, hidden, or never sold on their own. **[inferred]** They have no title to show
and no parent to import under.

### A game's own DLC list is not complete

The lists that go from a game to its DLC leave DLC out: **[measured]**

- The store's `appdetails` for The Witcher 3 (292030) lists four DLC and leaves out Blood and
  Wine (378648), which names 292030 as its `fullgame`.
- `appdetails` for Borderlands 3 (397540) lists two DLC, both season passes; the account owns
  17 apps of type 4 whose parent is 397540, the four campaign DLC among them.
- `IStoreBrowseService/GetDLCForAppsSolr` (no key) returns the same short lists.

So the link is read from the DLC, never from the game.

## The parents on the account checked

All 263 owned apps of type 4 have a `parent_appid`, and every parent is a game `GetOwnedGames`
lists. **[measured]** The parent's title is then already in the library answer. A parent the
account does not own (none here) would need its title from one more `GetItems` call.
**[inferred]**

## Rules for the Steam Owned extras

- An Owned extra is an app in `rgOwnedApps` that `GetOwnedGames` does not list and that the
  store answers for with a `parent_appid`. Its type is not checked: IGDB decides what is DLC, so
  a soundtrack is listed and never imported. **[inferred]**
- Its external ID and its Store ID are its own app ID; its parent is `parent_appid`, with the
  parent's title from the library answer or the store.
- An app the store does not know, or one with no parent, is not an Owned extra.
- Its platforms come from its `platforms`.
- A sync costs one `userdata` call and one `GetItems` call per 100 owned apps the key does not
  list. Neither grows with the number of games.
- An `rgOwnedApps` with none of the library's games is a failed call, not an empty list. Any
  failed call fails the whole list: the sync removes an Owned extra that is missing from it.

## Not measured

- Whether `/jwt/refresh` deletes a real token Steam has ended, as it does a made-up one.
- Whether signing out of Steam in the browser ends the token Nexorious stored.
- How stale `userdata` can be after a purchase. Steam is **[reported]** to cache it.
- Whether `GetItems`' `platforms` equal what the sync reads from `appdetails` today, one call a
  game. If they do, the library's platforms could come from the batched call too. **[inferred]**
