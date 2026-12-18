# Nintendo eShop library sync: research

Can Nexorious sync the digital Nintendo Switch and Switch 2 games a user owns, as asked in
[#2019](https://github.com/drzero42/nexorious/issues/2019)? Gathered 2026-12-18 from the source
of the projects named below, their READMEs and Nexorious's own code. **Nothing here was tried
with a signed-in Nintendo Account.** The gaps that leaves are in [Still open](#still-open), and
a spike with a real account has to close them before the feature is designed.

Markers used below:

- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by another project's README, issue or write-up, not checked here.
- **[inferred]**: my conclusion, not stated in any source.
- **[unverified]**: a claim I could not confirm against a primary source.

## Summary and recommendation

**Feasible, on one condition: a sign-in that lasts.** Nintendo has no public library API. Two
undocumented routes exist, and they return different things:

| | Virtual Game Cards portal | Nintendo Account session token |
|---|---|---|
| Returns | The digital games the account has, Switch and Switch 2, with add-on and lending flags | Play history: title, system, minutes, first and last played |
| Answers #2019 | Yes | No. It lists what was played, not what is owned |
| Sign-in | Browser cookies on `accounts.nintendo.com` | OAuth with PKCE; a session token said to last about two years |
| Fit with a server-side sync | Poor, unless the cookies last and work from the server | Good |
| Prior art | Playnite's Nintendo plugin, Galactic Library | nintendo-go |

The recommendation:

- **Spike first, with a real account.** The portal route gives the right data with the wrong
  kind of sign-in; the token route gives the right kind of sign-in with the wrong data. The
  spike finds out whether the token can read the card list, and if not, whether the portal
  cookies last long enough for a scheduled sync.
- **Write our own Go client** in `internal/services/`, as for most storefronts. No existing
  project can be a dependency ([Which code to build on](#which-code-to-build-on)).
- **Keep the sync on the server.** A game list supplied by the Browser helper would go against
  [ADR 0015](../adr/0015-the-browser-helper-talks-only-to-the-page.md): the helper hands over a
  sign-in and nothing else.
- **Treat it like the other unofficial storefronts** (decided 2026-12-18): the same warning on
  the Connection card and the same sync schedules, nothing stricter.

## What Nexorious already has

- The Storefront `nintendo-eshop` and the Platforms `nintendo-switch` and `nintendo-switch-2`
  are seeded, each Platform linked to the Storefront (`20260620000001_baseline.tx.up.sql`)
  **[code]**.
- A new storefront's library client implements `storefrontadapter.Adapter`, and its Connection
  is owned by `internal/storefront` **[code]**. Neither needs changing for either route
  **[inferred]**.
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
while the user has it open, so it shows nothing about using the route from a server.

What a card carries **[code]**:

| Field | Use |
|---|---|
| `applicationId`, `applicationName`, `publisher` | The game. Nintendo's id and a title in the account's language |
| `apparentPlatform`, `hasReleasedNxApplication`, `hasReleasedOunceApplication` | Switch (`NX`) or Switch 2 (`OUNCE`). One card can be both |
| `hasReleasedApplication`, `hasReleasedAddOnContents`, `hasReleasedUpgrade` | Whether the card is a game, add-on content only, or an upgrade |
| `ownerNaId`, `userNaId`, `isLending`, `isPartialLending`, `lendingExpireDatetime` | Whether the card is the account's own or borrowed from a family member |
| `isHidden` | A hidden card. Playnite's query asks for `isHidden: false` only |

What the plugin had to work around **[code]**:

- The query takes a language in Nintendo's own form (`es-419`, `zh-Hant`). The plugin maps the
  portal's language to it, reads the mapping from Nintendo's `common.js` when it can, and
  retries in English when the query fails.
- It strips trademark signs and the words "full game" from titles before matching.
- It drops cards that are add-on content only, as a setting, and keeps one card per
  `applicationId`.

Not known:

- How long the cookies last, and whether Nintendo accepts them from another IP address or user
  agent than the browser's **[unverified]**.
- How long the ID token in the page lasts. The plugin fetches the page anew on every sync, so
  it never had to find out **[inferred]**.

## Route 2: the Nintendo Account session token

[nintendo-go](https://github.com/robtme/nintendo-go/tree/699a12f924185b6ec81916398a0eed458d6ef391)
signs in the way Nintendo's phone apps do **[code]**:

1. Open `https://accounts.nintendo.com/connect/1.0.0/authorize` with client id
   `5c38e31cd085304b` (its source calls it the My Nintendo account application), a PKCE
   challenge and `response_type=session_token_code`.
2. The sign-in ends on a page whose "Select this person" button links to
   `npf5c38e31cd085304b://auth#session_token_code=…`. A browser cannot open that link, so the
   user copies its address.
3. Exchange the code and the PKCE verifier for a session token, said to last about two years
   **[reported]**.
4. Exchange the session token for an access token and an ID token, valid for 15 minutes, as
   often as needed.

With the access token it reads the play history from `app-api.znej.nintendo.com`: for each title
a `titleId`, name, platform, device type, first and last played, days played and minutes played
**[code]**. A game played on two systems is one entry per system **[reported]**.

This sign-in fits Nexorious well **[inferred]**: it is the two-step flow itch.io and Amazon
Games already use, the PKCE verifier can travel in the attempt id, and the Browser helper could
read the button's link instead of the user copying it.

The data does not answer #2019 **[inferred]**. Play history includes cartridges, borrowed games,
demos and Nintendo Switch Online titles, and leaves out every purchase the user has not started.
It could fill in hours played for games the card list finds.

The project is three commits old, created in August 2026, and calls itself experimental.

## The question that decides the design

Both routes sign in at `accounts.nintendo.com`, and both end up with an ID token. If the card
list's GraphQL accepts the ID token that route 2's session token yields, Nintendo sync is an
ordinary storefront sync: a two-year token, no cookies and no page scraping. Nothing I read
shows whether it does **[unverified]**: the portal's token is issued to the portal, and the
GraphQL may check which client a token was issued to.

If it does not, route 1 stands or falls on how long the cookies last.

## Which code to build on

| Project | State | As a dependency |
|---|---|---|
| [Playnite Nintendo plugin](https://github.com/XenorPLxx/playnite-library-nintendo/tree/e7a2bd00e62c7e95d23c6afe23e4afb1a29aec2d) | C#, maintained since 2021 | No. Wrong language, built on Playnite's embedded browser, and the repository has no licence, so its code cannot be ported line by line |
| [Galactic Library](https://github.com/GalacticHamster/Galactic-Library/tree/2f8edd0ae8bbba0896b1f11f3a8f9c33b83ecd88) | Browser extension, GPL-3.0, created October 2026 | No. It runs inside the portal page |
| [nintendo-go](https://github.com/robtme/nintendo-go/tree/699a12f924185b6ec81916398a0eed458d6ef391) | Go, Apache-2.0, three commits | No. Too young to depend on, and it has no card list |

So Nexorious writes its own client, as it does for Steam, GOG, Humble Bundle and the Microsoft
Store. The client is small on either route: a page fetch and one paginated query, or a PKCE
exchange and a token refresh. What the projects give is the protocol: the query, the header, the
page size and the language mapping from Playnite's plugin, the sign-in flow from nintendo-go,
and the ownership rules Galactic Library proposes in its
[audit](https://github.com/GalacticHamster/Galactic-Library/blob/2f8edd0ae8bbba0896b1f11f3a8f9c33b83ecd88/docs/audits/console-integration-2026-10-15/NINTENDO_INTEGRATION_AUDIT.md).

The many long-lived Nintendo projects (nxapi, s3s, splatnet2statink) talk to the Nintendo Switch
Online app's API: friends, presence and Splatoon data. None of them reads the games an account
owns, and their sign-in needs a third-party service to compute a value Nintendo's app sends
**[reported]**. They matter here only as a track record, below.

## What a sync has to decide

None of these was checked against a real account; Galactic Library's audit lists the same
points as unverified.

- **Borrowed cards.** A card lent by a family member is not owned. `ownerNaId` against
  `userNaId` looks like the test.
- **Add-on-only cards.** A card with add-on content and no application is not a Copy of the
  game.
- **Hidden cards.** A sync that asks for visible cards only must not treat a hidden game as
  removed.
- **Switch and Switch 2.** A card with both an `NX` and an `OUNCE` application may be one Copy
  or two, and an upgrade pack is neither.
- **Matching.** A card has no id IGDB knows, only a title in the account's language, so matching
  is by name.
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
Neither route here has that track record of its own: route 1 has Playnite's plugin, route 2 has
nintendo-go.

**A takedown of the project is unlikely.** Nintendo's known takedowns are of emulators, key
dumpers and its own leaked material. I found none against a client of its account or shop APIs;
nxapi, nso-api and Playnite's plugin are all on GitHub **[inferred]**. The Japanese Splatoon
apps of 2023 got cease-and-desist letters **[reported]**, and that is the likelier form of a
complaint: one that asks for the Nintendo sync to be removed.

Two things are specific to Nexorious **[inferred]**:

- Route 2 ships the client id of a Nintendo app in the source.
- A Nintendo rule in the Browser helper puts `nintendo.com` in an add-on on addons.mozilla.org
  and the Chrome Web Store. A complaint to a store could take the helper down for every
  Storefront.

**Breakage.** Route 1 reads Nintendo's page markup and already needs a language workaround.
Expect it to break more often than a token API.

## Still open

For the spike, with a real Nintendo Account that has digital purchases, in this order:

1. Does the card list's GraphQL accept an ID token from route 2's session token? Try the
   portal's client id header with it, and the query without the header.
2. If not: how long do the portal's cookies last, and does a request from a server with those
   cookies get the page or a sign-in redirect? Leave a captured session unused overnight and
   for a week.
3. How long does the ID token in the portal page last?
4. Does the session token really last about two years, and does using it replace it?
5. Can the Browser helper read the "Select this person" link, in Firefox and in Chrome?
6. What do a borrowed card, an add-on-only card, a hidden card, a Switch 2 upgrade and a game
   with both editions look like in the card list?
7. Does the card list include a never-played purchase, a redeemed code, a free game and a
   delisted game?
8. Does play history's `titleId` equal the card list's `applicationId`, so hours played can be
   joined to a card?
