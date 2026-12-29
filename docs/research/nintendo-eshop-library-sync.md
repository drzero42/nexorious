# Nintendo eShop library sync: research

Can Nexorious sync the digital Nintendo Switch and Switch 2 games a user owns, as asked in
[#2019](https://github.com/drzero42/nexorious/issues/2019)? Gathered 2026-12-18 from the source
of the projects named below, their READMEs and Nexorious's own code. On 2026-12-19 the open
questions were tried with a real Nintendo Account that has digital Switch purchases; those
results are in [Tests with a real account](#tests-with-a-real-account-2026-12-19), and they
override the desk research where the two differ.

Markers used below:

- **[tested]**: observed with the real account (see the tests section).
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by another project's README, issue or write-up, not checked here.
- **[inferred]**: my conclusion, not stated in any source.
- **[unverified]**: a claim I could not confirm against a primary source.

## Summary and recommendation

**Feasible, and an ordinary storefront sync.** Nintendo has no public library API. Two
undocumented routes exist. The desk research found that each had half of what a sync needs;
the tests showed that route 2's sign-in reads route 1's data:

| | Virtual Game Cards portal | Nintendo Account session token |
|---|---|---|
| Returns | The digital games the account has, Switch and Switch 2, with add-on and lending flags | Play history: title, system, minutes, first and last played |
| Answers #2019 | Yes | No. It lists what was played, not what is owned |
| Sign-in | Browser cookies on `accounts.nintendo.com` | OAuth with PKCE; a session token that lasts two years **[tested]** |
| Reads the card list | Yes | Yes: its ID token works with the card list's GraphQL **[tested]** |
| Prior art | Playnite's Nintendo plugin, Galactic Library | nintendo-go |

The recommendation:

- **Sign in with route 2, read the card list with its ID token.** No browser cookies, no
  page scraping. The session token is stored once at sign-in: it lasts two years and is not
  replaced when used **[tested]**.
- **Write our own Go client** in `internal/services/`, as for most storefronts. No existing
  project can be a dependency ([Which code to build on](#which-code-to-build-on)).
- **Keep the sync on the server.** A game list supplied by the Browser helper would go against
  [ADR 0015](../adr/0015-the-browser-helper-talks-only-to-the-page.md): the helper hands over a
  sign-in and nothing else.
- **Treat it like the other unofficial storefronts** (decided 2026-12-18): the same warning on
  the Connection card and the same sync schedules, nothing stricter.
- **Owned games first, hours played later** (decided 2026-12-19). The same session token reads
  play history, which joins to the card list by id **[tested]**, so play time can be added
  without a second sign-in.

## What Nexorious already has

- The Storefront `nintendo-eshop` and the Platforms `nintendo-switch` and `nintendo-switch-2`
  are seeded, each Platform linked to the Storefront (`20260620000001_baseline.tx.up.sql`)
  **[code]**.
- A new storefront's library client implements `storefrontadapter.Adapter`, and its Connection
  is owned by `internal/storefront` **[code]**. Neither needs changing **[inferred]**.
- The Browser helper's rules can read a cookie, a landing URL or a JSON page
  (`extension/src/storefronts.js`) **[code]**.

## Route 1: the Virtual Game Cards portal

Nintendo shows an account's digital games as virtual game cards at
`https://accounts.nintendo.com/portal/vgcs/`. Playnite's Nintendo plugin reads that list
([NintendoAccountClient.cs](https://github.com/XenorPLxx/playnite-library-nintendo/blob/e7a2bd00e62c7e95d23c6afe23e4afb1a29aec2d/Services/NintendoAccountClient.cs))
**[code]**:

1. The user signs in to Nintendo in Playnite's embedded browser. The plugin saves the cookies of
   `accounts.nintendo.com`, `ec.nintendo.com` and their API hosts.
2. On each sync it fetches the portal page with those cookies and a desktop Chrome user agent.
3. It reads three JSON blocks out of the page. They hold an ID token, the GraphQL URL, a client
   id, and the account's country and language.
4. It posts the `getVgcs` GraphQL query to that URL with the header
   `x-nintendo-savanna-client-id`, 300 cards a page, until `offsetInfo.total` is reached.

Galactic Library names the GraphQL host as `https://wb.lp1.savanna.srv.nintendo.net/graphql` and
the block that holds the state as the element `state` with a `data-json` attribute
([nintendo-capture.js](https://github.com/GalacticHamster/Galactic-Library/blob/2f8edd0ae8bbba0896b1f11f3a8f9c33b83ecd88/src/providers/nintendo-capture.js))
**[code]**. It does not call Nintendo itself: it watches the requests the portal page makes
while the user has it open.

The GraphQL request itself carries no cookies **[tested]**. Its credentials are two:

- The ID token, passed as the query variable `idToken`, not as a header. The portal's lasts
  15 minutes **[tested]**.
- The header `X-Nintendo-Savanna-Client-Id`. Without it the GraphQL answers `No API key found`
  (error 5202, `UNAUTHORIZED`) **[tested]**. The value is in the portal page; it names the
  portal, not the account, so it is the same for every user **[inferred]**. A server that
  never fetches the portal page has to ship it as a constant.

The portal page also sets Akamai bot-manager cookies (`_abck`, `bm_sz`, `ak_bmsc`)
**[tested]**. A server fetching the page could be challenged **[inferred]**; with route 2's
sign-in it never needs to.

What a card carries **[code]**:

| Field | Use |
|---|---|
| `applicationId`, `applicationName`, `publisher` | The game. Nintendo's id and a title in the account's language |
| `apparentPlatform`, `hasReleasedNxApplication`, `hasReleasedOunceApplication` | Switch (`NX`) or Switch 2 (`OUNCE`). One card can be both |
| `hasReleasedApplication`, `hasReleasedAddOnContents`, `hasReleasedUpgrade` | Whether the card holds the game, add-on content, or an upgrade |
| `ownerNaId`, `userNaId`, `isLending`, `isPartialLending`, `lendingExpireDatetime` | Whether the card is the account's own or borrowed from a family member |
| `isHidden` | A hidden card. Playnite's query asks for `isHidden: false` only |
| `insertedNsDeviceId` | The console the card is loaded on right now. Absent when the game is not on any console, which says nothing about ownership **[tested]** |

What the plugin had to work around **[code]**:

- The query takes a language in Nintendo's own form (`es-419`, `zh-Hant`). The plugin maps the
  portal's language to it, reads the mapping from Nintendo's `common.js` when it can, and
  retries in English when the query fails.
- It strips trademark signs and the words "full game" from titles before matching.
- It drops cards that are add-on content only, as a setting, and keeps one card per
  `applicationId`.

## Route 2: the Nintendo Account session token

[nintendo-go](https://github.com/robtme/nintendo-go/tree/699a12f924185b6ec81916398a0eed458d6ef391)
signs in the way Nintendo's phone apps do **[code]**:

1. Open `https://accounts.nintendo.com/connect/1.0.0/authorize` with client id
   `5c38e31cd085304b` (its source calls it the My Nintendo account application), a PKCE
   challenge and `response_type=session_token_code`.
2. The sign-in ends on a page whose "Select this person" button links to
   `npf5c38e31cd085304b://auth#session_token_code=…`. A browser cannot open that link, so the
   user copies its address. A user already signed in to Nintendo in the browser goes straight
   to this page **[tested]**.
3. Exchange the code and the PKCE verifier for a session token. It is a JWT whose `exp` is two
   years after it was issued **[tested]**.
4. Exchange the session token for an access token and an ID token, valid for 15 minutes, as
   often as needed. The response never carries a new session token **[tested]**.

With the access token it reads the play history from `app-api.znej.nintendo.com`: for each title
a `titleId`, name, platform, first and last played, days played and minutes played **[code]**.

This sign-in fits Nexorious well **[inferred]**: it is the two-step flow itch.io and Amazon
Games already use, the PKCE verifier can travel in the attempt id, and the Browser helper can
take the button's link instead of the user copying it (tested below).

Play history alone does not answer #2019 **[tested]**: it includes cartridge games, demos,
free-to-start games and Nintendo Switch Online apps, and leaves out purchases the user never
started. Joined to the card list it gives hours played.

The project is three commits old, created in August 2026, and calls itself experimental.

## Tests with a real account (2026-12-19)

One Nintendo Account with digital Switch purchases, one Switch console, no Switch 2, no family
group. A throwaway Go probe outside the repository did the route 2 sign-in and the requests;
the portal was recorded as a HAR in Firefox.

**The card list with route 2's tokens.** The `getVgcs` query, sent with route 2's ID token as
`idToken`:

| Token | `X-Nintendo-Savanna-Client-Id` | Result |
|---|---|---|
| ID token | the portal's | Every card, identical to the portal's own response |
| ID token | none | `No API key found` (5202, `UNAUTHORIZED`) |
| Access token | the portal's | `JWT_VERIFY_FAILED` (9711) |
| Access token | none | `JWT_VERIFY_FAILED` (9711) |

The ID token's audience is route 2's client `5c38e31cd085304b`, not the portal's; the GraphQL
does not check which client a token was issued to. The ID token also carries a `country`
claim, which the query's `country` variable needs.

**The session token.** Issued with an `exp` two years ahead. Exchanging it for tokens twice
returned only access and ID tokens, so it is not replaced on use. Whether Nintendo revokes it
earlier, on a password change for example, was not tested.

**The cards.**

- A game bought and never started has a card.
- Free games the account "bought" in the eShop have cards.
- A game with only add-on content bought digitally, the game itself on a cartridge, has a card
  with `hasReleasedApplication: false` and `hasReleasedAddOnContents: true`. The portal labels
  it "Downloadable content" and shows no game card for it. A game bought digitally together
  with its add-on has one card with both flags true.
- A game deleted from the console keeps its card, without `insertedNsDeviceId`.
- The page's own count query reports lent, borrowed and hidden cards separately; the account
  had none of them.

**Play history joined to the cards.** Every card whose game was played has a play history entry
with `titleId` equal to its `applicationId`, under the same name. Cards never started have no
entry. One game the owner believes was started once has no entry either: whether play history
drops very short sessions was not tested. Play history's `platform` for a Switch game is
`HAC`, the console's product code.

## Play history in the sync (2026-12-21)

Client `5c38e31cd085304b` is the Nintendo Store app (`com.nintendo.znej`), whose API has the play
history. The sync reads it with the access token from the same session token exchange that gives
the ID token **[code]**:

```
GET https://app-api.znej.nintendo.com/api/v2.0/users/me/play_histories
Authorization: Bearer <access token>
gentry-locale: en-GB
User-Agent: com.nintendo.znej/3.0.3 (iOS/26.0.1)
```

Without `gentry-locale` the API answers 400, and it refuses a request without a User-Agent
**[code]**. The answer's `playHistories` holds one entry per title and console: `titleId`,
`titleName`, `platform` (`deviceType` in an older revision of the API), `firstPlayedAt`,
`lastPlayedAt`, `totalPlayedDays` and `totalPlayedMinutes` **[code]**. The request has only been
checked against nintendo-go's code, not sent by Nexorious with a real account.

Switch 2 play history has not been seen with a real account. What is known of it:

- `BEE` is the Switch 2 console's code, not the application's: it says where a game was played
  **[unverified]**.
- A Switch 2 Edition keeps the Switch 1 game's `0100…` id **[unverified]**.
- Switch 2 exclusives have `0400…` ids **[unverified]**.
- Whether one id can have both a `HAC` and a `BEE` entry, or a game's entry moves to the console
  it was last played on, is untested **[unverified]**.

The sync gives a game owned for one console all its minutes, and splits a game owned for both by
`HAC` and `BEE`. It logs at debug level the `platform` values it sees and each `titleId` with
entries for both consoles, so a Switch 2 owner's sync can confirm or refute the split.

## The Browser helper and the sign-in link (2026-12-19)

A prototype for #2044 added a Nintendo eShop rule to the Browser helper and offered its
Handoff on the Nintendo eShop card, in the way Amazon Games does. Tested in Firefox 162.0.1 and Chrome 159.0.8154.107 with the
account above; the card connected in both **[tested]**.

- **The link is a real `<a href>`** **[tested]**. A script the helper injects into the
  Nintendo tab finds the "Select this person" button's link in the page. The rule still looks
  in every frame and follows a click into open shadow roots, in case Nintendo's page changes.
- **The helper takes the link the user clicks, not the first on the page.** The page's title
  suggests it can list several people, and with only one account that could not be tested
  **[unverified]**. Reading a link as soon as the page loads would then hand over the first
  person, maybe the wrong one. So the rule listens for a click on a "Select this person"
  button, keeps that button's link and stops the browser from following it. The next check
  hands the link over and the Handoff closes the tab. Neither browser showed a prompt or an
  error for the custom scheme **[tested]**. The user makes the same choice as in the copy flow.
- **Signed in and signed out both work** **[tested]**. Firefox started signed in to Nintendo
  and went straight to "Select this person". Chrome started signed out: the tab went through
  Nintendo's sign-in and stayed open until "Select this person" was clicked.
- **Within ADR 0015** **[code]**. The Nexorious page passes the attempt's `loginUrl` as the
  Handoff's `signInUrl`; the rule opens it only when it is https on `accounts.nintendo.com`,
  and hands back the link, which the card sends as `link` with the attempt id, as the copy flow
  does. The helper sends nothing over the network and never logs the link.
- **No manifest change** **[tested]**. `scripting` is already declared in both browsers and
  `https://*/*` is already an optional host permission; Firefox already declares the
  `authenticationInfo` and `websiteContent` data collection. The first Nintendo Handoff asks
  for access to `accounts.nintendo.com`, as the first Handoff for any Storefront asks for its
  host. So what the store listings show about permissions does not change.
- **The store listings name Nintendo** (decided). Their description names the Storefronts the
  helper works with, so the Nintendo eShop is added once the helper release with its rule is
  published. That accepts the store-complaint risk under Risks.

## Owned add-ons: not readable (2026-12-25)

Can a sync tell which add-ons (DLC) an account owns, as asked in
[#2080](https://github.com/drzero42/nexorious/issues/2080)? **No query found that works with the
stored sign-in names them.** Tested with the sync's own session token and API key, on an account
with one card that holds a game and add-on content and two that hold add-on content only.

- **The cards carry only flags** **[tested]**. `hasReleasedAddOnContents` and its `Nx` and `Ounce`
  forms say that a card holds add-on content, not which or how much.
- **The portal knows no more** **[tested]**. Opening a card sends
  `vgcViewV2(idToken, vgcViewId, language)`, which returns the same `VgcView` type as the list,
  with the same fields. The card's page shows only "Downloadable content".
- **The list of owned titles is refused** **[tested]**.
  `account.rights.titleIds(idToken, limit, offset) { titleIds offsetInfo { total } }` looks like
  the title IDs an account has rights to **[inferred]**. It answers `FORBIDDEN` (5203, "You cannot
  consume this service") with the portal's API key. No other key was tried: that would be working
  around a refusal, with an account that holds the user's purchases.
- **The shop catalog says what exists, not what is owned.** It lists a game's DLC with title IDs
  ([nsuid-mapper](https://github.com/maixiang-sh/nsuid-mapper/blob/594c7de8e437a84942dedf98f856be9382b0d305/src/upstreams/savanna.ts))
  **[code]**. No field for ownership was found on a DLC **[tested]**.

The GraphQL refuses introspection and blanks its error messages, so field names were guessed and
checked by the position of the errors **[tested]**. A field nobody guessed cannot be ruled out.

## Which code to build on

| Project | State | As a dependency |
|---|---|---|
| [Playnite Nintendo plugin](https://github.com/XenorPLxx/playnite-library-nintendo/tree/e7a2bd00e62c7e95d23c6afe23e4afb1a29aec2d) | C#, maintained since 2021 | No. Wrong language, built on Playnite's embedded browser, and the repository has no licence, so its code cannot be ported line by line |
| [Galactic Library](https://github.com/GalacticHamster/Galactic-Library/tree/2f8edd0ae8bbba0896b1f11f3a8f9c33b83ecd88) | Browser extension, GPL-3.0, created October 2026 | No. It runs inside the portal page |
| [nintendo-go](https://github.com/robtme/nintendo-go/tree/699a12f924185b6ec81916398a0eed458d6ef391) | Go, Apache-2.0, three commits | No. Too young to depend on, and it has no card list |

So Nexorious writes its own client, as it does for Steam, GOG, Humble Bundle and the Microsoft
Store. The client is small: a PKCE exchange, a token refresh and one paginated query. What the
projects give is the protocol: the query, the page size and the language mapping from
Playnite's plugin, the sign-in flow from nintendo-go, and the ownership rules Galactic Library
proposes in its
[audit](https://github.com/GalacticHamster/Galactic-Library/blob/2f8edd0ae8bbba0896b1f11f3a8f9c33b83ecd88/docs/audits/console-integration-2026-10-15/NINTENDO_INTEGRATION_AUDIT.md).

The many long-lived Nintendo projects (nxapi, s3s, splatnet2statink) talk to the Nintendo Switch
Online app's API: friends, presence and Splatoon data. None of them reads the games an account
owns, and their sign-in needs a third-party service to compute a value Nintendo's app sends
**[reported]**. They matter here only as a track record, below.

## What a sync has to decide

- **Add-on-only cards** **[tested]**. A card with `hasReleasedApplication: false` holds add-on
  content for a game the account does not own digitally, typically one owned on a cartridge.
  It is not a Copy of the game.
- **Where the game is installed** **[tested]**. `insertedNsDeviceId` changes when a game is
  deleted from or loaded on a console. It must not decide ownership.
- **Borrowed cards** **[unverified]**. A card lent by a family member is not owned.
  `ownerNaId` against `userNaId`, or `isLending`, looks like the test.
- **Hidden cards** **[unverified]**. A sync that asks for visible cards only must not treat a
  hidden game as removed.
- **Switch and Switch 2** **[unverified]**. A card with both an `NX` and an `OUNCE` application
  may be one Copy or two, and an upgrade pack is neither.
- **Matching.** A card has no id IGDB knows, only a title in the account's language, so matching
  is by name. Play history carries the same id, so hours played need no second match
  **[tested]**.
- **Coverage.** Wii U and 3DS eShop purchases are in neither route.

## Risks

**An account ban is unlikely.** Unofficial clients of the Switch Online app's API have polled it
every one to five minutes for years, and nxapi's README says no one has been banned for using
them **[reported]**. In September 2023 Nintendo said unofficial Splatoon 3 apps break its terms
and add load to its servers, and suspended a small number of users from SplatNet 3 only, not
from their accounts
([nxapi README](https://github.com/samuelthomas2774/nxapi/blob/47c9d35d9d51d33e62dd6d3733b616e0ad31b02b/README.md),
[s3s #146](https://github.com/frozenpandaman/s3s/issues/146)) **[reported]**. What a ban would
cost is higher than on other storefronts: a banned Nintendo Account loses its digital purchases.
The route chosen here has no track record of its own: nintendo-go uses its sign-in, and
Playnite's plugin reads the card list with a different sign-in.

**A takedown of the project is unlikely.** Nintendo's known takedowns are of emulators, key
dumpers and its own leaked material. I found none against a client of its account or shop APIs;
nxapi, nso-api and Playnite's plugin are all on GitHub **[inferred]**. The Japanese Splatoon
apps of 2023 got cease-and-desist letters **[reported]**, and that is the likelier form of a
complaint: one that asks for the Nintendo sync to be removed.

Two things are specific to Nexorious **[inferred]**:

- The source ships the client id of a Nintendo app and the portal's API key.
- A Nintendo rule in the Browser helper puts `nintendo.com` in an add-on on addons.mozilla.org
  and the Chrome Web Store. A complaint to a store could take the helper down for every
  Storefront.

**Breakage.** The sync combines a phone app's sign-in with a website's API. Either side can
change on its own, and the API key could change with the portal **[inferred]**.

## Still open

Answered by the tests: whether the card list accepts route 2's ID token (it does), how long the
portal's cookies and ID token last (no longer needed), whether the session token lasts two years
and is replaced on use (two years by its `exp`, not replaced), whether play history joins to
the card list (by id), and whether the Browser helper can take the "Select this person" link in
Firefox and in Chrome (it can, from the user's click).

Left, none of which blocks a first version:

1. What do a borrowed card, a hidden card, a Switch 2 card, a Switch 2 upgrade and a game with
   both editions look like in the card list?
2. Does the card list include a redeemed code and a delisted game?
3. Does Nintendo revoke the session token before it expires, for example on a password change
   or a sign-out of all devices?
4. Is the API key the same for every account and region?
5. Can the "Select this person" page list several people, and does the helper then hand over
   the one clicked?
