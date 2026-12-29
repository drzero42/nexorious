# itch.io library sync: research

Research for [#1877](https://github.com/drzero42/nexorious/issues/1877): how a headless
Nexorious server could bring in the games a user owns on itch.io, and how that would fit the
Storefront sync design. Gathered 2026-12-15 from itch.io's API and creator docs, IGDB's API
docs, and the source of the projects named below. Nothing was tried against a real account.

RetroAchievements, the other source the issue asks for, is independent of this one and has its
own note: [RetroAchievements](retroachievements.md).

**Corrections, 2026-12-16.** Checks against itch.io with the shared app and a second account
([#1954](https://github.com/drzero42/nexorious/issues/1954)) settled or corrected the following.
Where the text below disagrees, these hold:

- **Free games.** A free (pay-what-you-want) game gives a key only when the user pays
  something; skipping payment gives none. A paid game at 100% off gives a key when claimed.
- **The empty page** is `"owned_keys": {}`, an empty object, and that is also the answer for
  an empty library. go-itchio decodes it as an empty list.
- **A dead token** answers `403 {"errors":["invalid key"]}`, not 401. A missing scope also
  answers 403.
- **The credential (Q1)** is an OAuth token from one shared Nexorious OAuth app, with the scopes
  `profile:owned` and `profile:me`, the PKCE code flow and the out-of-band redirect. A second
  approval returns the same token with the wider scope; disconnecting does not revoke it
  ([ADR 0017](../adr/0017-one-shared-itch-io-oauth-app.md)).
- **The client (Q5)** is go-itchio, on our traced `http.Client`.
- Bundles (Q2): only claimed games. Non-games (Q3): only `classification` `game`. Platforms
  (Q4): a game of `type` `html` gets a new Web browser platform; one with no platform gets
  PC (Windows).

**Store IDs, 2026-12-25.** IGDB's store records for itch.io were read with real credentials
for [#2126](https://github.com/drzero42/nexorious/issues/2126), and itch.io games are now
looked up in them. This settles open question 5 and replaces what
[Matching to IGDB](#matching-to-igdb) said was unknown; the findings are in
[IGDB's itch.io records](#igdbs-itchio-records-2026-12-25).

Markers used below:

- **[doc]**: stated in itch.io's or IGDB's own documentation or terms.
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by another project or a search result, not checked here.
- **[inferred]**: my conclusion, not stated in any source.
- **[measured]**: read from IGDB's API on the date given.

Pinned commits: itchio/go-itchio `e8e075062c41`, itchio/butler `92d7dd6bad8d`, lutris/lutris
`6269f65b95f1`, JosefNemec/PlayniteExtensions `886468f65724`.

## Summary and recommendation

**itch.io fits the existing Storefront sync almost exactly.** It works like Steam: the user
pastes a key, and the server reads one documented endpoint, `GET https://api.itch.io/profile/owned-keys`,
paged until a page comes back empty. Each key carries the game's itch.io id, title, URL, cover
and platform traits **[doc]**. It would be a Connection plus a library adapter. Three gaps
belong in the UI text:

- Games in a bundle of more than 15 projects are owned but have no key until the user claims
  each one, so owned-keys leaves them out **[doc]**.
- Free games downloaded without paying have no key at all **[doc]**.
- Purchases made while signed out are missing until the user links them to the account
  **[doc]** **[inferred]**.

The credential is the main risk. A settings-page API key can call every endpoint. For a
developer account that includes pushing builds and reading buyers' emails **[doc]** **[code]**.
OAuth with PKCE and the `profile:owned` scope would give a read-only, non-expiring token
instead. It has no client secret and offers a copy-and-paste out-of-band redirect **[doc]**.
That makes it workable for a self-hosted app, at the cost of registering one shared OAuth app.

Recommendation: build **itch.io as a Storefront Connection and adapter**, modelled on Steam.
Before choosing between a pasted key and an OAuth token, settle the key-scope question (Q1),
and the library question in [Use a library or write a client?](#use-a-library-or-write-a-client).

Claims in the issue that turned out wrong or partly wrong:

- No endpoint is called `my-owned-keys`. The endpoint is `/profile/owned-keys` **[doc]**.
- owned-keys has no `p_windows`/`p_osx`/`p_linux`/`p_android` booleans. Platforms come as a
  `traits` array (`"p_windows"`, `"p_linux"`, `"p_osx"`). The booleans, `p_android` included,
  appear only in the legacy `my-games` endpoint, which lists games the user *develops* **[doc]**.
- "Including bundle claims" holds only for games already claimed. Unclaimed games from large
  bundles are missing **[doc]**.

## Auth

- **API key from the settings page.** The user creates it at `https://itch.io/user/settings/api-keys`
  and the server sends it as `Authorization: Bearer <key>` **[doc]**
  ([server-side API](https://itch.io/docs/api/serverside), "Authentication").
  - "API keys are long-lasting credentials that can be revoked by users" **[doc]**.
  - "API keys that you generate from your user settings are unscoped — they have access to all
    endpoints" **[doc]**.
  - `GET https://api.itch.io/credentials/info` reports a credential's `type` and `scopes` **[doc]**.
- **What an unscoped key can do beyond reading:**
  - create, edit and delete collections;
  - read the purchases and download keys of games the user develops, buyers' emails included;
  - start downloads of owned files **[doc]** (server-side API;
    [OAuth scopes](https://itch.io/docs/api/oauth)).
  - go-itchio also wraps the wharf build-upload endpoints (`POST /wharf/builds`, …) **[code]**
    ([endpoints_wharf.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/endpoints_wharf.go#L143-L144)).
    So a developer's settings key can push builds to their games **[inferred]**.
  - No purchase endpoint exists in the docs or in go-itchio **[inferred]**.
- **OAuth** **[doc]** ([OAuth docs](https://itch.io/docs/api/oauth)):
  - **App and flow.** Apps are registered in the user's settings. "There is no client secret.
    PKCE is required for every client." Authorization is at `https://itch.io/user/oauth`, the
    token at `https://api.itch.io/oauth/token`.
  - **Scopes.** They include `profile:me`, `profile:owned` ("List the games the user has
    purchased or claimed. Grants access to https://api.itch.io/profile/owned-keys"),
    `profile:collections` and `game:view:uploads`.
  - **Redirect.** The `redirect_uri` must match the app's settings. With
    `urn:ietf:wg:oauth:2.0:oob` the user is shown the code to copy and paste, and it "is useless
    to anyone who doesn't also hold your `code_verifier`".
  - **Lifetime.** "The token doesn't expire and there is no refresh token." It is revoked with
    `POST https://api.itch.io/oauth/revoke`, or by the user from the same settings page.
  - **Device grant.** A device (QR) grant exists but is "only available to approved clients".
  - **For a self-hosted server** **[inferred]**: one public `client_id` registered for
    Nexorious could ship in the binary, since there is no secret to protect. The out-of-band
    paste flow avoids a per-instance redirect URI. It is the same paste-a-code shape as
    Epic's Connection today.
  - Not checked: whether an app can register the out-of-band URI next to another one.
- **Storing it.** Either credential is a non-expiring bearer secret. It would be stored
  encrypted like every Connection ([`internal/storefront`](../../internal/storefront/doc.go))
  **[inferred]**.

## The owned-games endpoint

- `GET https://api.itch.io/profile/owned-keys` **[doc]**
  ([server-side API](https://itch.io/docs/api/serverside), "profile:owned"):
  - "Lists the download keys the user owns, from purchases, claims, bundles and gifts. Keys are
    sorted newest first. Only keys for published games are returned."
  - Parameters: `page` (from 1), `per_page` (default 50, max 500) and `game_ids` (up to 50).
  - "A page can contain fewer than `per_page` keys even when more pages follow. Keep requesting
    pages until one comes back empty."
  - "A user can own more than one key for the same game", for example a purchase and a bundle
    claim. Deduplicate by `game_id`.
  - Each key has `id`, `game_id`, `purchase_id` (set only for purchases), `downloads`,
    `created_at`, `updated_at` and `game`.
  - `game` has `id`, `title`, `url`, `cover_url`, `type`, `classification`, `min_price`,
    `traits` (e.g. `["p_windows","p_linux","p_osx","can_be_bought"]`), `created_at`,
    `published_at` and `user` (the developer).
  - No playtime and no achievements.
  - The key's `created_at` is the date the user got the game, purchase or claim **[inferred]**.
- **First-party client.** go-itchio's `ListProfileOwnedKeys` calls the same path with `page`,
  `per_page` and `game_ids` against `https://api.itch.io` **[code]**
  ([endpoints_profile.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/endpoints_profile.go#L38-L64)).
  - Its `Game` type turns the `traits` into a `Platforms` struct with Windows, Linux and macOS
    only **[code]**
    ([types.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/types.go#L105-L111)).
  - Whether a `p_android` trait is ever returned is unknown.
- **butler**, the itch app's backend, pages from 1 until a page has no keys, capped at 5000 keys
  **[code]**
  ([fetch_profileownedkeys.go](https://github.com/itchio/butler/blob/92d7dd6bad8d9db11d9b23dcf8a9d0c1f3a11a1b/endpoints/fetch/fetch_profileownedkeys.go#L26-L68)).
- **Lutris** notes in a comment that the last page can come back as `{}` rather than an empty
  list **[code]**
  ([itchio.py](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/itchio.py#L293-L313)).
  A decoder should accept both **[inferred]**. *Corrected:* the empty page is
  `"owned_keys": {}` (checked 2026-12-16).

## What owned-keys misses

- **Unclaimed games in large bundles.** "Bundles containing more than 15 projects defer key
  generation"; "itch.io generates a project's download key the first time the buyer claims it";
  "Unclaimed projects don't show up in the primary library view by default" **[doc]**
  ([Bundles](https://itch.io/docs/creators/bundles)).
  - The charity bundles the issue mentions are of this kind, so a user who never claimed their
    items sees few of them **[inferred]**.
  - itch.io discourages claiming everything: "mass-claiming has only downsides" **[doc]**. An
    auto-claim is therefore a poor fit.
  - go-itchio has undocumented endpoints for this: `GET /profile/owned-bundles` ("capped at
    100", sale bundles excluded), `GET /bundles/{id}/bundle-games` and
    `POST /bundles/{id}/claim-game` **[code]**
    ([endpoints_profile.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/endpoints_profile.go#L90-L103),
    [endpoints_bundles.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/endpoints_bundles.go#L7-L51)).
  - butler reads owned bundles and their games to work out ownership without claiming **[code]**
    ([fetch_profilebundleownerships.go](https://github.com/itchio/butler/blob/92d7dd6bad8d9db11d9b23dcf8a9d0c1f3a11a1b/endpoints/fetch/fetch_profilebundleownerships.go)).
    These endpoints are not in the public reference.
- **Free games.** "When someone downloads a free project a download key is not created. Someone
  will not own a game just by downloading it for free" **[doc]**
  ([Download keys](https://itch.io/docs/creators/download-keys)).
  - A free game the user paid $0 or more for through the purchase dialog does get a key
    **[doc]**. *Corrected:* only when the user pays something; skipping payment gives none.
    A paid game at 100% off gives a key when claimed.
  - Lutris also reads the user's collections for this reason, and uses only a collection named
    "lutris" when one exists **[code]**
    ([itchio.py](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/itchio.py#L419-L440)).
- **Purchases made while signed out** are tied to an email address until the user links them
  **[doc]** ([Already bought](https://itch.io/docs/buying/already-bought)). Until then they are
  presumably not in owned-keys **[inferred]**.
- **Unpublished or removed games** are not returned **[doc]**.
  - So a game the developer unpublishes would look "Removed from storefront" to a sync
    **[inferred]**.
- **Not only games.** `classification` can be a tool, comic, book, soundtrack or asset pack,
  and `type` can be `html` **[doc]**.
  - Lutris keeps only `classification == "game"` **[code]**
    ([itchio.py](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/itchio.py#L436-L440)).
  - Playnite filters by a per-classification setting **[code]**.

## Rate limits and terms

- The API docs give no rate limit **[doc]**. go-itchio limits itself to 8 requests a second
  with a burst of 15, after a 2019 note that the server allowed "8 reqs/s and a burst of 20"
  **[code]**
  ([rate_limiter.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/rate_limiter.go#L10-L22)).
- One owned-keys page of up to 500 covers most libraries, so a sync is a handful of requests
  **[inferred]**.
- The [terms](https://itch.io/docs/legal/terms) (updated 2023-04-15) have no clause on API use
  or third-party clients **[doc]**. `https://itch.io/docs/legal/api-terms` does not exist.

## Matching to IGDB

- IGDB's `external_games` has `external_game_source`, `uid`, `url` and `game`. The deprecated
  `category` enum lists `itch_io = 30` **[doc]**
  ([IGDB external game](https://api-docs.igdb.com/#external-game)).
- What IGDB stores as the `uid` for itch.io was not documented and could not be checked
  without IGDB credentials when this was written. It is itch.io's numeric game id: see
  [IGDB's itch.io records](#igdbs-itchio-records-2026-12-25).
- When this was written Nexorious matched a sync's External games by title only, and the IGDB
  client had no `external_games` lookup. Both changed with
  [#2121](https://github.com/drzero42/nexorious/issues/2121); since #2126 an itch.io game is
  looked up by its id before the title search.

### IGDB's itch.io records (2026-12-25)

All of IGDB's source 30 ("Itchio") records were read
(`fields uid,url,game,game.game_type; where external_game_source = 30`) **[measured]**:

- **Count:** 25,021 records.
- **`uid`:** itch.io's numeric game id in every record, the id `owned-keys` gives a game and
  the adapter stores as the External id **[code]**
  ([internal/services/itchio/client.go](../../internal/services/itchio/client.go)).
- **`url`:** every record has one, the game's page (`https://<developer>.itch.io/<game>`).
- **One game each:** every record names a game, the 25,021 uids are distinct, and no uid names
  two games. So a uid found here always names exactly one IGDB game.
- **Game types:** 24,658 are main games; the largest of the rest are remakes (62), expanded
  games (56), bundles (54), ports (41), remasters (39) and mods (37).

So the adapter sends the game id as the Store ID, and a sync matches an undecided game to the
game its id names before precedent and the title search. itch.io's Store IDs are not loose:
one id is one game's page.

Not measured: how much of a real library the records cover. 25,021 records is a small part of
itch.io's catalog, so most games of a library with many small or jam games will still name no
game and go on to the title search **[inferred]**. With a connected library,
`SELECT store_id_result, count(*) FROM external_games WHERE storefront = 'itch-io' GROUP BY 1`
after a sync gives the share.

## Prior art

| Project | Credential | How it lists the library | Bundles | Source |
|---|---|---|---|---|
| Lutris | Pasted settings key, stored in a plain file | `owned-keys` paged until empty, plus collections; `still_cover_url` before `cover_url`; platforms from `traits` | None | [itchio.py](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/itchio.py#L125-L176) **[code]** |
| Playnite ItchioLibrary | The itch desktop app's sign-in | butler daemon JSON-RPC: `Profile.List`, then `Fetch.ProfileOwnedKeys`, again with `fresh: true` when stale; always sets platform `pc_windows` | Through butler | [Butler.cs](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/ItchioLibrary/Butler.cs#L397-L408), [ItchioLibrary.cs](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/ItchioLibrary/ItchioLibrary.cs#L206-L240) **[code]** |
| itch app / butler | OAuth or key | `owned-keys` plus the bundle-ownership index | Owned bundles read; claims only at install | [butler](https://github.com/itchio/butler/blob/92d7dd6bad8d9db11d9b23dcf8a9d0c1f3a11a1b/endpoints/fetch/fetch_profileownedkeys.go) **[code]** |

Playnite's route needs the desktop app, so it is no use headless **[inferred]**. Heroic and
GameHub were not examined.

## Use a library or write a client?

The one Go module for the itch.io API is itch.io's own
[itchio/go-itchio](https://github.com/itchio/go-itchio). No other Go client was found.

### Option A: use go-itchio

- **Official and maintained.** It is itch.io's module, MIT-licensed, last committed 2026-12-09
  **[code]**.
- **It fits our HTTP setup.** `Client` exposes `HTTPClient`, `UserAgent`, `Limiter` and a
  `*slog.Logger` as public fields, so we could pass our traced `http.Client` and name the
  client **[code]**
  ([itchio.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/itchio.go#L18-L58)).
- **It handles retries and rate limiting.** It retries with back-off of 1, 2, 4, 8 and 16
  seconds and limits itself to 8 requests a second **[code]**
  ([itchio.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/itchio.go#L36-L45),
  [rate_limiter.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/rate_limiter.go#L10-L22)).
- **It already wraps the undocumented bundle endpoints**, if Q2 decides to read them **[code]**.
- **It pulls in a lot for one call.** Its `go.mod` requires `getlantern/idletiming`,
  `itchio/httpkit`, `mitchellh/mapstructure`, `pkg/errors` and a 2019 `golang.org/x/time`,
  plus indirect `getlantern/*`, `go.uber.org/zap` and `certifi/gocertifi` **[code]**
  ([go.mod](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/go.mod)).
  How much of that ends up linked into the binary was not checked. Each change to it also means
  a new `goVendorHash` in `flake.nix` ([AGENTS.md](../../AGENTS.md#nix)).
- **Its types drop data we want.** `Platforms` keeps only Windows, Linux and macOS, so an
  Android trait would be lost **[code]**
  ([types.go](https://github.com/itchio/go-itchio/blob/e8e075062c41ad9a0edb26f051221d74dc49f5af/types.go#L105-L111)).
  `Game.Classification` is kept **[code]**.
- **Most of it is unused here.** It is built for the itch desktop app: builds, uploads, wharf,
  collections. Nexorious would call one endpoint **[inferred]**.

### Option B: write a thin client

- **Small.** One authenticated GET, paged until empty, decoding `{}` as an empty page, and
  deduplicating by `game_id` **[inferred]**. That is less than `internal/services/steam` does
  today.
- **We decode what we need.** The raw `traits` (Android included) and `classification`,
  without going through go-itchio's `Platforms` **[inferred]**.
- **It uses the same HTTP, tracing and error handling as the other storefront clients**
  **[inferred]**.
- **We own keeping it current.** owned-keys is documented, so the risk is low, but a change
  would be ours to notice **[inferred]**.
- go-itchio stays useful as a reference for paging, retries and the 8 requests a second
  limit.

My leaning is option B, with go-itchio as the reference **[inferred]**. Option A becomes more
attractive if Q2 decides to read the undocumented bundle endpoints, since go-itchio already
wraps them.

## Fit with Nexorious

- **Connection.** `itch-io` is already a seeded Storefront, linked to PC (Windows), Mac,
  PC (Linux) and Android **[code]**
  ([baseline migration](../../internal/db/migrations/20260620000001_baseline.tx.up.sql)).
  - A Connection would be a typed stored value, like `SteamCredentials`: the key or token and
    the account's display name from `GET /profile/me`.
  - Connecting would verify it the way `ConnectSteam` does
    ([internal/storefront/steam.go](../../internal/storefront/steam.go)) **[inferred]**.
  - Neither credential expires or rotates, so there is no refresh to write back
    ([internal/storefront/refresh.go](../../internal/storefront/refresh.go)) **[inferred]**.
- **Adapter.** `GetLibrary` yields one `ExternalGameEntry` per game
  ([storefrontadapter.go](../../internal/services/storefrontadapter/storefrontadapter.go)):
  - External id: itch.io's `game_id`.
  - Title from the game; Ownership status owned.
  - Platforms from the `traits`.
  - No playtime and no achievements.
  - A 401 maps to `ErrCredentials` **[inferred]**. *Corrected:* a dead token answers 403, and
    any 403 maps to `ErrCredentials`.
- **Defaults to decide.** An entry with no platform trait (an HTML5 game or a ROM) becomes PC
  (Windows) by the sync's default **[code]**
  ([internal/worker/tasks/sync.go:194-201](../../internal/worker/tasks/sync.go)). Whether that
  is right for browser games and ROMs is a question.
- **Removed from storefront.** A game the developer unpublishes leaves owned-keys and is marked
  unavailable by the sync's sweep **[code]**
  ([docs/sync.md](../sync.md), step 4). Whether that should read as "Removed from storefront" is
  a question.
- **Store links.** The game's `url` is a product page, so a store link needs no resolver
  **[inferred]**.

## Open questions

For the maintainer:

1. **(Q1) Which credential?**
   - A pasted settings key: simple, but it calls every endpoint, including build pushes for
     developers.
   - An OAuth `profile:owned` token: read-only, but someone must register and own one
     Nexorious OAuth app.
2. **(Q2) Bundles.** List only claimed games and say so in the UI, or also read the
   undocumented `owned-bundles` / `bundle-games` endpoints to show unclaimed bundle games?
3. **(Q3) Non-games.** Skip tools, comics, soundtracks and asset packs by `classification`?
4. **(Q4) Platforms.** Default an entry with no platform trait to PC (Windows), as sync does
   today, or something else for browser games?
5. **(Q5) Library.** go-itchio or our own client (see
   [Use a library or write a client?](#use-a-library-or-write-a-client))?

The issue reporter offered to test against their own accounts. These would answer the rest:

1. Compare the number of games on the library page with what
   `GET https://api.itch.io/profile/owned-keys?per_page=500` returns (paged until empty), for an
   account with a large bundle. How many bundle games are missing?
2. Does a game claimed from a bundle, and one bought for $0 or more, both appear? Does a free
   game downloaded without the dialog appear (expected: no)?
3. What does the last page look like: `{"owned_keys":[]}` or `{}`?
4. Does any owned game carry a `p_android` trait?
5. ~~With an IGDB client: `fields uid,url,game,name; where external_game_source = 30; limit 20;`
   on `external_games`. Is the `uid` itch.io's numeric game id?~~ Answered 2026-12-25: yes
   (see [IGDB's itch.io records](#igdbs-itchio-records-2026-12-25)).
6. Of their itch.io games, how many does a plain IGDB title search find?

## Sources

itch.io:

- [API overview](https://itch.io/docs/api/overview),
  [server-side API reference](https://itch.io/docs/api/serverside),
  [legacy server-side API](https://itch.io/docs/api/serverside-legacy),
  [OAuth](https://itch.io/docs/api/oauth)
- [Bundles](https://itch.io/docs/creators/bundles),
  [Download keys](https://itch.io/docs/creators/download-keys),
  [Already bought](https://itch.io/docs/buying/already-bought),
  [Terms](https://itch.io/docs/legal/terms)
- itchio/go-itchio at `e8e075062c41`: `go.mod`, `itchio.go`, `endpoints_profile.go`,
  `endpoints_bundles.go`, `endpoints_wharf.go`, `types.go`, `rate_limiter.go`
- itchio/butler at `92d7dd6bad8d`: `endpoints/fetch/fetch_profileownedkeys.go`,
  `fetch_profilebundleownerships.go`
- lutris/lutris at `6269f65b95f1`: `lutris/services/itchio.py`
- JosefNemec/PlayniteExtensions at `886468f65724`: `source/Libraries/ItchioLibrary/`

IGDB:

- [IGDB API docs, External Game](https://api-docs.igdb.com/#external-game)

Nexorious (at `9a4fab6f`): `internal/storefront`, `internal/services/storefrontadapter`,
`internal/services/steam`, `internal/worker/tasks/sync.go`, `internal/services/igdb`,
`docs/sync.md`, `GLOSSARY.md`.
