# Microsoft Store (Xbox) library sync: research

Research for [#752](https://github.com/drzero42/nexorious/issues/752): how a headless Nexorious
server could bring in the games a user owns on the Microsoft Store, on Xbox consoles and on
Windows. Gathered 2026-12-18 from the source of the projects named below, Microsoft's
documentation, and one issue thread. The research itself tried nothing against a signed-in
account; its only live check was asking Microsoft for a device code, which needs no account
([Sign-in](#q2-sign-in)). The sync was then built and run on two real accounts the same day, and
what that showed is in [Measured on real accounts](#measured-on-real-accounts). Where that
section and an older one disagree, it is the one to trust.

This note replaces the spike notes that issue #752 and `docs/sync.md` carried until now. Those
were written from a test against an account with no modern purchases, and several of their
conclusions do not hold ([What the earlier spike got wrong](#what-the-earlier-spike-got-wrong)).

Markers used below:

- **[doc]**: stated in Microsoft's own documentation.
- **[code]**: verified by reading the source at the pinned commit.
- **[measured elsewhere]**: another project states it measured this on a real account. Not
  checked here.
- **[reported]**: stated by another project or a person, with no claim of measurement.
- **[probed]**: checked here against Microsoft's servers, without signing in.
- **[inferred]**: my conclusion, not stated in any source.
- **[measured]**: seen here, with the sync signed in to a real account.

Pinned commits:

| Project | Commit | Language, licence |
|---|---|---|
| sharkusmanch/playnite-xbox-owned-library | `79706333f18f` | C#, MIT |
| mubaraknumann/unifideck | `87e553cc0902` | Python, GPL-3.0 |
| ggdeals/browser-extension | `416d1ab83168` | TypeScript, MPL-2.0 |
| botchris/game-vault | `d90d75e2fcb0` | Go, PolyForm Noncommercial 1.0.0 |
| GreenFuze/MyGamesAnywhere | `8a46d03629cc` | Go, Apache-2.0 |
| df-mc/go-xsapi | `cf40b6038db5` | Go, MIT |
| ToMuchNeverEnuf/XboxOwnershipFilter | `d38fa099a9c1` | C#, MIT |
| mrtnkl/gamefibre | `9499395ae4ea` | Kotlin, no licence |
| irori-app/irori | `a869a5b1c745` | Rust, GPL-3.0 |
| xodus-gaming/xodus | `4ba69362e263` | Rust, GPL-3.0 |
| Geocld/XStreaming | `36d51e149827` | TypeScript, AGPL-3.0 |
| HeIIoImJoe/Xeneon-Control-Center | `e78bfb4392eb` | C#, MIT |
| KlugesBuch1/xbox-live-protocol | `0f17186fa65c` | Rust, MIT |
| tr4nt0r/python-xbox | `639f45ccc78a` | Python, MIT |
| 312-dev/matrix-xbox-bridge | `5d1239d55f47` | Go, AGPL-3.0 |
| JGtm/halo-api | `92dbfe73c6b8` | Go, AGPL-3.0 |
| OpenXbox/xal-rs | `36d31f0ee6ea` | Rust, MIT |
| JosefNemec/PlayniteExtensions (archived) | `886468f65724` | C#, MIT |

## Summary and recommendation

**Listing the games a consumer owns, from their own Microsoft sign-in and with no app
registration of ours, is something several open-source projects do today.** They agree on one
recipe, which is simpler than the one the earlier spike arrived at:

1. Sign in with the device-code flow, using xbox.com's own public client id. The user enters a
   short code at `microsoft.com/link` **[code]** **[probed]**.
2. Exchange the token for an Xbox user token, then for two XSTS tokens: one for
   `http://xboxlive.com` (to learn the user's id) and one for `http://mp.microsoft.com/` (for the
   store). No device token and no request signing **[code]**.
3. `POST https://collections.mp.microsoft.com/v7.0/collections/query`, paged, and filter the
   result down to games on our side **[code]**.
4. Resolve product ids to titles and platforms through the anonymous display catalog **[code]**.

What it gives: the modern digital library (Xbox One, Xbox Series and Windows purchases) and Games
with Gold grants, told apart **[measured elsewhere]**. What it does not give: Game Pass titles,
and purchases from the Xbox 360 era **[measured elsewhere]**.

There is nothing to import for this. No Go module lists owned games, and no command-line client
in the style of legendary or nile exists ([Q1](#q1-is-there-something-to-build-on)). The client
would be written by hand, ported from an MIT-licensed C# implementation of about 600 lines.

Recommendation: **build the sync from this recipe.** The requests, the response structure and
the rule for telling items apart are all in the source of projects that ship them, so none of it
has to be discovered. What nobody here has seen is the recipe working on an account of ours, and
how well the rule holds across many kinds of account
([Not yet verified on a real account](#not-yet-verified-on-a-real-account)). The first is checked
while building; the second only shows once people use it.

## How the sync should work

Decided 2026-12-18, from the findings below. Where a later section lists alternatives, these
are the ones chosen.

**Connecting**

- The user connects with a short code: Nexorious shows a code and the address
  `microsoft.com/link`, the user enters the code there in any browser, and the Connection is
  made. Nothing is pasted back, and the Browser helper is not involved.
- Nexorious signs in as xbox.com's own public client. Neither the maintainers nor a self-hoster
  register an app with Microsoft.
- The Connection stores a refresh token. Every Sync renews it and stores the new one.
- When Microsoft refuses the refresh token, the Connection needs a new sign-in, and the user is
  told so, as for any other Storefront. A Connection left unused for about 90 days is expected
  to end this way, and Microsoft can end one sooner, for example when the user changes their
  password **[doc]**.

**What a Sync brings in**

- **Only what the account owns.** The games come from Collections. A title the user has played
  but does not own is not added. Adding those is a possible later change.
- **A purchase** becomes a Copy that is owned.
- **A Games with Gold grant** becomes a Copy held through a subscription, since it is playable
  only while the subscription lasts.
- **Left out:** subscriptions themselves, trials and demos, revoked or expired items, in-game
  currency, and anything that is neither a game nor an add-on.
- **Add-ons** are Owned extras, not games: an owned product whose catalog entry names the game it
  belongs to, and each add-on in a DLC bundle or an edition the account owns. IGDB decides which
  of them are DLC of their game ([Add-ons](#add-ons)).
- **No Game Pass titles** in the first version.
- **Backward-compatible Xbox 360 purchases** are brought in, as Xbox 360 games that are owned:
  found through play history and confirmed by xbox.com's own answer, with the same sign-in
  ([Measured on real accounts](#measured-on-real-accounts)). Order history is not used.
- **A game the account only played** (from a disc, for example) is not brought in.
- **An incomplete answer brings in nothing.** If the list of what the account owns cannot be read
  to its end, or the Xbox 360 answers cannot be read, the Sync fails. It never treats the games it
  did not see as no longer owned.

**What each game carries**

- **External id:** the Store's product id.
- **Title:** from the Store's public catalog.
- **Platforms:** PC (Windows) for a product with a Windows package, and an Xbox Platform for one
  with a console package. A product with both gets both. The console generation comes from the
  catalog. An Xbox 360 game gets Xbox 360 alone.
- **Store link:** the product id, which gives the product's page.
- **Hours played and last played:** none. Xbox does not provide hours, and Nexorious stores no
  last-played time from any Storefront, so play history adds nothing to a game the account owns.

**How it is built**

- The client is written by hand in Nexorious. No Go module covers these calls, and the path needs
  no request signing, which is what the one sign-in module offers
  ([A Go module](#a-go-module)).
- It talks to Microsoft directly. No hosted service sits between the user and Microsoft.

**If Microsoft closes this path**

- If signed requests become required, `df-mc/go-xsapi` provides them.
- If the short-code sign-in is refused for xbox.com's client, two fallbacks exist: the Xbox
  app's client, if it turns out to return the same list, and a Handoff of xbox.com's own
  sign-in through the Browser helper. The second is expected to be worse: it needs the Browser
  helper installed just to connect, and Microsoft documents a 24-hour lifetime for refresh tokens
  issued to a web page **[doc]**, against 90 days here. Not tested against xbox.com.

## Measured on real accounts

Measured 2026-12-18 with the sync as built, on a new account made for the test and on one
long-lived account with Xbox 360 history. All **[measured]**.

**Sign-in and the list of owned games**

- The device-code sign-in as xbox.com's client, the token chain without signing or a device
  token, and the v7 Collections call with an `xuid` beneficiary work as described in
  [Q2](#q2-sign-in) and [Q3](#q3-ownership).
- A free game claimed in the Store arrives as an ordinary owned game.
- Microsoft gives accounts games nobody asked for: both accounts held Candy Crush Saga. The sync
  brings such a game in like any other. Leaving them out was considered and dropped: hiding
  games a user does not care about is not this sync's job.
- The long-lived account's Xbox 360 purchases were absent from Collections, as other projects
  reported.

**The catalog**

- `Properties.XboxConsoleGenCompatible` names the console generations a product runs on
  (`ConsoleGen8` Xbox One, `ConsoleGen9` Xbox Series), so the generation does not depend on play
  history. A console package with no generation named was seen on an old phone-era game.
- A standard edition can be a bundle with no packages of its own; its parts are in
  `BundledSkus[].BigId`.
- An id the catalog does not know gives `200` with no products, not an error.
- Every backward-compatible Xbox 360 product looked at has a `Properties.PackageFamilyName`
  starting `Xbox360BackwardCompatibil.`. The catalog lists both newer generations for it. Its
  title can be a short form of the game's name.
- `https://www.microsoft.com/store/productId/<id>` redirects to the product's page.

**Xbox 360 purchases**

- **Order history** (`purchase.mp.microsoft.com/v7.0/users/me/orders`, Store token) answered,
  but held only the modern claim: purchases made on the Xbox 360's own marketplace are not in
  it. It also carries payment details. The sync does not call it.
- **Play history** (`titlehub.xboxlive.com/users/xuid(<xuid>)/titles/titlehistory/decoration/detail`,
  Xbox token, `x-xbl-contract-version: 2`) lists each played title with `devices`. A
  backward-compatible Xbox 360 title has `Xbox360`, `XboxOne` and `XboxSeries` there, whatever it
  was played on, and Store product ids under `detail.availabilities[].ProductId`. A title with
  `Xbox360` alone has no product id and cannot be checked.
- **xbox.com's answer** (`emerald.xboxservices.com/xboxcomfd/productActions/<id>?locale=en-US`,
  Store token, `x-ms-api-version: 1.0`) now refuses a request without an `MS-CV` header with
  `400`; the project it was learned from sends none. With the header it answered for every
  candidate. Reading it as owned when it offers `Install` and neither `BuyToOwn` nor
  `NotSoldSeparately` gave the right answer for every candidate the account's owner could vouch
  for: the digital purchases were owned, the games played from disc were not, a current game
  the account has was owned and one it lacks was not.
- **Not found this way:** a digital purchase never played on the account, and a purchase of a
  game that is not backward compatible.

**Not seen on either account:** a paid modern purchase, a Games with Gold item, a trial, an
add-on labelled as a game, and a Collections list longer than one page.

### Add-ons

Looked at 2026-12-23, for importing owned DLC (#2078). The account used owns no DLC, so how
Collections lists a bought add-on is not measured; the rest comes from the public catalog and
Microsoft's documentation.

- **Collections names no parent.** No item carries a parent product or title. The keys seen on
  the account: `acquiredDate`, `additionalIds`, `autoRenew`, `beneficiary`,
  `effectiveBeneficiaries`, `endDate`, `externalReferences`, `fulfillmentData`, `isCacheable`,
  `isTrial`, `itemId`, `localTicketReference`, `modifiedDate`, `musicTracksInfo`, `orderId`,
  `orderLineItemId`, `ownershipType`, `productFamily`, `productId`, `productKind`,
  `productTitleId`, `purchasedCountry`, `purchaser`, `quantity`, `recurrenceId`,
  `sharingSource`, `skuId`, `skuType`, `startDate`, `status`, `tags`, `transactionId`
  **[measured]**.
- **Collections lists more than games:** `Game`, `Durable`, `Application`, `Pass` and
  `TVEpisode` were seen **[measured]**. Microsoft documents `Application`, `Durable`, `Game` and
  `UnmanagedConsumable` **[doc]**.
- **A free `Durable` the catalog does not know** (in the US, Danish, UK and German markets) was
  on the account, with `quantity` 0 and no order **[measured]**.
- **The catalog names an add-on's game.** An add-on's entry has
  `MarketProperties[].RelatedProducts[]` with `RelationshipType` `addOnParent` and the game's
  product id: "Forza Horizon 5 Rally Adventure" (`9PCR7TSM1S96`, `Durable`) names
  `9NNX1VVR3KNQ`, the `Game` "Forza Horizon 5". Of about 160 products looked at, every add-on,
  consumable and currency pack named one, and none of 76 `Game` products did **[probed]**.
- **The parent can be another product than the edition owned.** Forza Horizon 5's add-ons name
  `9NNX1VVR3KNQ`; the Standard, Deluxe and Premium Editions are other products **[probed]**.
- **Which kinds DLC is sold as.** Most add-ons are `Durable`. Some DLC is `Consumable`: "Gears 5
  Ultimate Add-On" and several season passes. So is some currency (Diablo IV Platinum, Starfield
  Creation Credits); other currency is `UnmanagedConsumable` (Sea of Thieves Ancient Coins)
  **[probed]**. Leaving out consumables would lose DLC, so only `UnmanagedConsumable` is left
  out, and IGDB, which lists no currency as DLC, decides the rest **[inferred]**.
- **The add-ons labelled as games are DLC bundles.** "Forza Horizon 5 Premium Add-Ons Bundle",
  "Forza Motorsport Premium Add-Ons Bundle", "Starfield Premium Edition Upgrade" and "Minecraft
  Dungeons Ultimate DLC Bundle" are `Game` products that name no parent. Their
  `BundledSkus[].BigId` are add-ons, each naming its game. An edition ("Forza Horizon 5 Premium
  Edition") bundles the game and add-ons alike **[probed]**.

Not known: whether Collections labels a bought add-on `Durable` as the catalog does, whether it
lists the add-ons of a bundle or an edition one by one besides the bundle, and whether it lists
consumables at all. The sync reads the add-ons of both, each once, so either answer works.

## What the earlier spike got wrong

The spike recorded in issue #752 tested against an account whose only purchases are from the
Xbox 360 era. It got an empty `200` from its ownership call and attributed that to the account.

| Earlier conclusion | What the sources show |
|---|---|
| Ownership comes from `v8.0/collections/b2bLicensePreview` with an XSTS token for `http://licensing.xboxlive.com` | Microsoft documents that endpoint as "for calls from partner services" **[doc]**. In Geocld/XStreaming issue 263 the maintainer made that call on an account with purchases and got an empty list, and was told the relying party must be `http://mp.microsoft.com` **[reported]**. The projects that list a real library call `v7.0/collections/query` with that relying party **[code]** |
| Every call must carry a device token and an ECDSA `Signature` header | Not on this path. Five implementations run the user token → XSTS → collections chain unsigned **[code]**. Signing is needed for the Xbox apps' own sign-in (SISU) and for `licensing.xboxlive.com`, neither of which this needs |
| The connect flow has to be "sign in, paste the address" | Device code works with first-party client ids **[probed]**, and suits a server better |
| `acquisitionType` tells purchases (`Single`) from Game Pass (`Recurring`) | On the v7 endpoint it is "always null" **[measured elsewhere]**. Game Pass titles are not in the result at all |
| The `MBI_SSL` scope no longer works | Only tested with the legacy client `0000000048093EE3`. Several projects ship `MBI_SSL` with the Xbox app's client `000000004C12AE6F` **[code]** |

Still true: Xbox 360-era purchases are absent from Collections **[measured elsewhere]**, and
titlehub gives a last-played time but no hours **[code]**.

## Q1. Is there something to build on?

### A Go module

**For sign-in only.** `df-mc/go-xsapi/v2` (MIT, v2.0.3, last commit 2026-12-16) is the Xbox
sign-in behind gophertunnel. It does the device-code flow, the device token, SISU and request
signing, hands out an XSTS token for any relying party (`Session.XSTSToken`), and can save and
restore a session **[code]**. Its data packages cover achievements, presence and profiles. It has
no titlehub, Collections or catalog call **[code]**.

It solves the part that the recipe above does not need. It would become useful if Microsoft
started requiring signed requests on this path.

Other Go code read, none of it a fit **[code]**:

- `tadhunt/xblive` and `Arrayscape/ASG-XBLive`: profile lookups, and both need the caller's own
  app registration.
- `312-dev/matrix-xbox-bridge` (`pkg/xbl`) and `JGtm/halo-api` (`xblauth`): readable sign-in
  code, AGPL, no library data.
- `robtme/xbox-dvr`: goes through the hosted OpenXBL service, not Microsoft.
- `awa/go-iap` (`microsoftstore`): the publisher's service-to-service flow, which a user cannot
  use.

### A Go application that does it

- **botchris/game-vault** `internal/adapters/outbound/xbox/provider.go` is the same use case as
  ours: a self-hosted Go app, no app registration, owned games. It uses the Xbox app's client
  with `MBI_SSL` and a pasted redirect address, then the v7 Collections call **[code]**. Two
  limits: its licence (PolyForm Noncommercial) rules out copying, and its tests use invented
  fixtures, so nothing in the repository shows it returning a real library.
- **GreenFuze/MyGamesAnywhere** `server/plugins/xbox-source/main.go` (Apache-2.0) is a clean
  titlehub play-history client, with response types worth porting **[code]**. It does not attempt
  ownership, and it signs in through its own app registration with a client secret.

### A command-line client

**None that can run on a server.** `xodus-gaming/xodus` (`xodus-cli`) downloads and licenses
games but has no library command, and `uxandai/launchme`'s helper built on it has
`library --out`, but both sign in through a webview window that imitates Windows' built-in login
**[code]**.

### Implementations in other languages

These are the useful finds. All are from 2026.

| Project | What it is | Use |
|---|---|---|
| sharkusmanch/playnite-xbox-owned-library | A Playnite extension that adds owned PC games the built-in plugin misses | The smallest complete implementation: `Services/XboxAuth.cs`, `Services/OwnedLibraryClient.cs`. MIT, so it can be ported |
| mubaraknumann/unifideck | A Steam Deck plugin joining several stores | The best notes, stated as measured on a real account: `py_modules/unifideck/stores/microsoft/ownership/`. GPL-3.0: read, do not copy |
| ggdeals/browser-extension | GG.deals' collection import | An independent second implementation of the same recipe: `src/integrations/xbox/client.ts` |
| ToMuchNeverEnuf/XboxOwnershipFilter | A Playnite extension separating purchases from Game Pass | A different way to authenticate the same endpoint ([Q3](#q3-ownership)), and careful classification of grants |
| irori-app/irori | A launcher, with code ported from xodus | The Xbox PC app's own library endpoint, the only one that attributes a game to Game Pass |

sharkusmanch and unifideck share constants and filter patterns, so they count as one source, not
two **[inferred]**.

### Write-ups

- Microsoft's Collections documentation, for field meanings and the rate limit:
  <https://docs.xbox.com/reference/microsoft-store-apis/xstore-v8-query-for-products>. It
  documents v8 and v9 for publishers. The v7 `collections/query` endpoint is not documented for
  consumers anywhere found.
- `xodus-gaming/xodus` `docs/xbox/*.md`: protocol notes on sign-in, licensing and downloads.
- `KlugesBuch1/xbox-live-protocol`: 76 routes captured from the Xbox PC app, nine of them
  titlehub. One commit, no stars, and it leaves purchases out of scope. A titlehub reference only.
- `tr4nt0r/python-xbox`: the maintained successor to OpenXbox's `xbox-webapi-python`, pinned by
  Home Assistant. Typed models for titlehub, the catalog and achievements. No Collections.
- Halaburda00/ludarium `docs/adr/0038`: records that an integration built on play history
  reported 87 entries on one account, 85 of them lapsed Game Pass, and none of the 13 games
  actually owned **[reported]**.

### Hosted services

OpenXBL (xbl.io) offers play history, achievements and stats behind an API key, not owned games
**[reported]**. The user signs in to that service with their Microsoft account, which puts a third
party between the user and Microsoft. Not a fit.

## Q2. Sign-in

### The recipe

From sharkusmanch `Services/XboxAuth.cs` **[code]**:

1. `POST https://login.microsoftonline.com/consumers/oauth2/v2.0/devicecode` with
   `client_id=1f907974-e22b-4810-a9de-d9647380c97e` and `scope=XboxLive.signin offline_access`.
   The answer carries a user code, a verification address and a polling interval.
2. Poll `…/consumers/oauth2/v2.0/token` with the device code until the user has approved. The
   answer is an access token and a refresh token.
3. `POST https://user.auth.xboxlive.com/user/authenticate`, header `x-xbl-contract-version: 1`,
   with `RpsTicket: "d=" + access_token`, `AuthMethod: RPS`, `SiteName: user.auth.xboxlive.com`,
   relying party `http://auth.xboxlive.com`.
4. `POST https://xsts.auth.xboxlive.com/xsts/authorize` with the user token and
   `SandboxId: RETAIL`, once per relying party:
   - `http://xboxlive.com`, for the user id (`xid`) and for titlehub.
   - `http://mp.microsoft.com/`, for Collections.
5. Data calls carry `Authorization: XBL3.0 x=<user hash>;<XSTS token>`.

GG.deals does the same with the same client id through the older endpoints,
`login.live.com/oauth20_connect.srf` and `oauth20_token.srf` **[code]**.

### Which client ids answer

Asked for a device code on 2026-12-18, without signing in **[probed]**:

| Client | Endpoint | Scope | Result |
|---|---|---|---|
| `1f907974-e22b-4810-a9de-d9647380c97e` (xbox.com) | `login.microsoftonline.com/consumers/…/devicecode` | `XboxLive.signin offline_access` | Code issued |
| same | `login.live.com/oauth20_connect.srf` | same | Code issued |
| `000000004C12AE6F` (Xbox app) | `oauth20_connect.srf` | `service::user.auth.xboxlive.com::MBI_SSL` | Code issued |
| `000000004424da1f` (Xbox PC app) | `oauth20_connect.srf` | same | Code issued |
| `38cd2fa8-66fd-4760-afb2-405eb65d5b0c` (Playnite's built-in plugin) | `oauth20_connect.srf` | `Xboxlive.signin Xboxlive.offline_access` | Refused: `invalid_client` |

Issued codes named `https://www.microsoft.com/link`, expired after 900 seconds, and asked for a
5-second polling interval. A code being issued shows the client may use the flow. It does not
show what a token from it can read.

The ticket prefix follows the scope: `d=` for `XboxLive.signin` tokens, `t=` for `MBI_SSL` tokens
**[code]**.

### Refresh tokens

- Microsoft's identity platform documentation says a refresh token is replaced on every use, the
  old one is not revoked, and a public client's lasts 90 days **[doc]**. That page is written for
  work accounts; nothing specific to consumer accounts was found.
- unifideck notes that a refresh token stayed valid after use **[measured elsewhere]**.
- Every implementation stores the new refresh token after each refresh **[code]**.

So: store each new refresh token, and treat `invalid_grant` as a Connection that needs a new
sign-in **[inferred]**. A Connection unused for 90 days probably expires **[inferred]**.

### Registering our own app

Not needed, and likely not possible for this purpose. python-xbox and Home Assistant sign in
through the user's own app registration with `XboxLive.signin` **[code]**, which is the route
that asks every self-hoster to register an app. And unifideck's note that Collections results
depend on the calling app ([Q3](#q3-ownership)) suggests a third-party app would get an empty
list **[inferred]**.

## Q3. Ownership

### The consensus call

From sharkusmanch `Services/OwnedLibraryClient.cs` and unifideck `ownership/collections_api.py`
**[code]**:

```
POST https://collections.mp.microsoft.com/v7.0/collections/query
Authorization: XBL3.0 x=<user hash>;<XSTS token for http://mp.microsoft.com/>
MS-CV: <correlation id>
Content-Type: application/json

{"maxPageSize": 100,
 "excludeDuplicates": true,
 "market": "<country>",
 "validityType": "All",
 "beneficiaries": [{"identityType": "xuid", "identityValue": "<xuid>",
                    "localTicketReference": "<any label>"}]}
```

- **Paging:** the answer's `continuationToken` goes into the next request's body, until it is
  empty. Page size is 100 in three implementations and 1000 in two.
- **Size:** the result holds every kind of product, not only games. One account measured 3,258
  items **[measured elsewhere]**. The server ignores a product-type filter, so filtering happens
  on our side **[reported]**.
- **Rate limit:** Microsoft documents 100 queries per five minutes per user for the Collections
  service **[doc]**.
- **A partial list is dangerous.** Both reference implementations refuse to act on one, because a
  sync that saw half a library would mark the rest as no longer owned **[code]**.

### Telling items apart

The rule sharkusmanch and unifideck share **[code]**, which unifideck says "matched the console's
own 'Owned games' and 'Games with Gold' tabs title for title" on 2026-10-02
**[measured elsewhere]**:

| Item | Meaning |
|---|---|
| `productId` starts with `CFQ7TTC0`, or `productKind` is `Pass` | A subscription itself, not a game |
| `productKind` is not `Game` | Not a game |
| `status` is not `Active` | Revoked or expired |
| `isTrial` is true, or `skuType` is `Trial` | A trial |
| `licensingRequired` is true | A Games with Gold grant, playable only while subscribed |
| anything else | Owned |

Some add-ons are labelled `Game`. Both projects also drop a product whose catalog entry has
`Properties.IsDemo`, or whose title matches a pattern for add-ons, soundtracks and passes
**[code]**.

### Where the implementations disagree

- **Client id.** unifideck's notes: "Results are partitioned by the calling app: the
  login.live.com client Unifideck used up to 0.7.5 gets `[]`; xbox.com's client gets the real
  library" **[measured elsewhere]**. game-vault calls the same endpoint with the Xbox app's
  client `000000004C12AE6F` **[code]**, with nothing to show it returned items. Which earlier
  client unifideck meant was not established.
- **Beneficiaries.** An `xuid` entry (the consensus), an empty list meaning the signed-in user
  (game-vault), or a Microsoft account ticket with no `Authorization` header at all (below).
- **`validityType`.** `All` with a status filter on our side, or `Valid`.
- **`acquisitionType`.** unifideck says it is always null on v7. game-vault filters on
  `Recurring` as its Game Pass marker.
- **Which kinds are games.** `Game` only, or `Game`, `Durable` and `Application`
  (XboxOwnershipFilter).

### Two other ways to the same data

**A Microsoft account ticket in the body.** XboxOwnershipFilter and gamefibre skip Xbox Live
entirely: they get a ticket for the scope `service::collections.mp.microsoft.com::MBI_SSL` and
send it as an `msa` beneficiary **[code]**. gamefibre gets that ticket from a refresh token
issued to the Xbox app's client, which a server could do. XboxOwnershipFilter's comments say the
Xbox Live route "returns InvalidXToken against collections", which contradicts five other
projects; it probably used a different relying party or client **[inferred]**.

**The Xbox PC app's backend.** irori and unifideck read
`https://beige.xboxservices.com/PCGAFD/entitlements` **[code]**. It is the only source that says
*why* a game is playable: `satisfiedByProductId` names the Game Pass plan, and `sharingSource`
marks family sharing. It covers the PC library only **[reported]**, and its ticket comes from the
SOAP device sign-in Windows uses, which is a much larger thing to build.

### What is missing from Collections

- **Game Pass titles.** Absent **[measured elsewhere]**. Only the subscription itself appears.
- **Xbox 360-era purchases.** Absent **[measured elsewhere]**. unifideck's
  `ownership/backcompat.py` recovers the backward-compatible ones from three other sources
  **[code]**: candidates from `purchase.mp.microsoft.com/v7.0/users/me/orders` and from titlehub
  titles played on an `Xbox360` device, each confirmed by
  `emerald.xboxservices.com/xboxcomfd/productActions/{productId}`, xbox.com's own backend. Its
  comments say this was "validated 12/12". A 360 title claimed through Games with Gold and never
  played cannot be found this way.
- **Family sharing, EA Play, Ubisoft+.** Not exposed on this route.

## Q4. Titles and platforms

`GET https://displaycatalog.mp.microsoft.com/v7.0/products?bigIds=<ids>&market=<country>&languages=<language>,neutral`,
anonymous, 20 ids per call **[code]**.

- **Title:** `LocalizedProperties[0].ProductTitle`.
- **Platforms:** each package's `PlatformDependencies[].PlatformName`. `Windows.Desktop` and
  `Windows.Universal` are Windows; `Windows.Xbox` is console.
- **Play Anywhere:** `DisplaySkuAvailabilities[].Sku.Properties.XboxXPA`.
- **Bundles** carry no packages of their own; their contents are in `BundledSkus[].BigId`.
- **A bad id can shorten a whole batch.** XboxOwnershipFilter retries the missing ids one at a
  time **[code]**.

The catalog says Xbox or Windows, not which console generation. That comes from titlehub's
`devices` (`Xbox360`, `XboxOne`, `XboxSeries`), which only exists for a title the user has
played **[inferred]**.

## Q5. Play history

`GET https://titlehub.xboxlive.com/users/xuid(<xuid>)/titles/titlehistory/decoration/<fields>`
with the XSTS token for `http://xboxlive.com` and `x-xbl-contract-version: 2` **[code]**.
MyGamesAnywhere asks for `achievement,image,gamepass,detail,ProductId,TitleHistory` and
`maxItems=1000`.

- It lists titles the user has started, on any device, whether owned, subscribed or borrowed.
- Per title: `titleId`, `name`, `devices`, `productId`, `gamePass.isGamePass`,
  `titleHistory.lastTimePlayed`, images and achievement totals **[code]**.
- No hours played. No project read fetches them **[code]**.
- `productId` is the same kind of id Collections returns, so last-played can be attached to an
  owned game by it **[inferred]**. No project read does this join.

It is not a list of owned games, and treating it as one fills a library with lapsed Game Pass
titles (ludarium's note above).

## Q6. Risks

- **An undocumented endpoint on someone else's client id.** The v7 Collections call is not
  documented for consumers, and we would sign in as xbox.com's client. GG.deals' own comment:
  "Microsoft can restrict this client's Collections access." This is the same footing as the GOG
  and Epic Games Store connections.
- **Little measurement of our own.** The sync has run on two accounts
  ([Measured on real accounts](#measured-on-real-accounts)). The classification rule for Games
  with Gold and trials still rests on other projects.
- **xbox.com's own backend.** The Xbox 360 ownership answer comes from a service made for
  xbox.com's pages, and it changed what it requires at least once in 2026. When it changes
  again, a Sync for an account with Xbox 360 play history fails until the client is fixed.
- **A young body of work.** The projects that do this are months old. None has an issue tracker
  with breakage reports, which says little either way.
- **A library that is only part of the picture.** A user whose Xbox games are mostly Game Pass or
  Xbox 360 purchases would connect and see little.

## Not yet verified on a real account

Written before the sync was run. Items 1, 6 and 7 are answered in
[Measured on real accounts](#measured-on-real-accounts): yes; yes for product ids, while
`devices` says what can run a title, not what it was played on; and yes for `productActions`,
no for order history. Items 2 to 5 were not looked at.

On an account with modern purchases:

1. Does the consensus call return the library, with the item shape described here?
2. Does the Xbox app's client (`000000004C12AE6F`) return the same list as xbox.com's, or an
   empty one?
3. Is `acquisitionType` null? Does `licensingRequired` mark Games with Gold?
4. Does an empty `beneficiaries` list behave the same as an `xuid` entry?
5. How long does an unused refresh token last, and does the old one keep working after a refresh?

On an account with only Xbox 360-era purchases:

6. Does titlehub's `productId` join to catalog products, and do `devices` give the console
   generation?
7. Do the order history and `productActions` calls find backward-compatible purchases, and do
   they work with the same sign-in?

## Still open

- Whether Game Pass titles should ever be synced, and from where (titlehub's flag covers only
  played titles).
- Whether Xbox 360 purchases that are not backward-compatible, or were never played on the
  account, can be found anywhere.
- Whether games the account has only played should be offered to the user, for example as
  physical Copies. Play history cannot tell a disc the user owns from a borrowed one.
- The market to query with. Implementations pass the user's country or a fixed `US`; whether the
  list changes with it is not established.
