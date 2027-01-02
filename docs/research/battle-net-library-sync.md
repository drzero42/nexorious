# Battle.net library sync: research

Research for [#1687](https://github.com/drzero42/nexorious/issues/1687): how a headless
server could list the games a user owns on Battle.net. Gathered 2026-12-15 from Blizzard's
developer docs and the source code of the projects named below. The same day, the open
questions were tested by hand on a throwaway Battle.net account with no games; those results
are in [Tests on a throwaway account](#tests-on-a-throwaway-account-2026-12-15), and they
override the desk research where the two differ.

Updated 2027-01-02 with a second round: three more projects were read (openbnet, butaca and
the Playnite extension's new home), the game-ticket question was settled from openbnet's
code, and a read from inside the user's own browser was tested
([Tests in the Browser helper](#tests-in-the-browser-helper-2027-01-02)). That round changed
the recommendation.

Markers used below:

- **[tested]**: observed on the throwaway account (see the tests section).
- **[code]**: verified by reading the source at the linked commit.
- **[doc]**: stated in Blizzard's own documentation.
- **[reported]**: stated by another project's write-up or README, measured on a real account
  by them, not checked here.
- **[inferred]**: my conclusion, not stated in any source.

## Summary and recommendation

**Recommendation: no Battle.net Connection.** Nexorious stores no Battle.net sign-in and
never connects to Battle.net. The user's own signed-in browser reads the two account-website
lists when the user asks for a sync, and hands the games to Nexorious: the Browser helper
does it in one step, and pasting the two JSON pages is the fallback without it. The decision
is recorded in
[ADR 0027](../adr/0027-a-battle-net-sync-has-no-connection.md); the helper's part is
[#1920](https://github.com/drzero42/nexorious/issues/1920).

Why not a stored sign-in like the other Storefronts:

- **The EULA is the problem.** §1.C forbids connecting to Battle.net with third-party
  software and collecting its data that way ([Q5](#q5-risks)). A Connection means the
  Nexorious server signs in to Battle.net as the user, unattended, for as long as the
  Connection exists. With a handed-over library the only program that talks to Battle.net is
  the user's browser, reading pages the user can open by hand, when the user asks. The EULA
  does not expressly allow that either; it is what Nexorious can avoid, not something
  Blizzard has approved.
- **No stored sign-in holds up anyway.**
  - Blizzard's official OAuth API gives no list of owned games, issues 24-hour access tokens
    and documents no refresh token ([Q1](#q1-the-official-api-developbattlenet)) **[tested]**.
  - A copied website session dies in under 2 hours unused
    ([Still open](#still-open)) **[tested]**, so it needs a keep-alive request every few
    minutes, for ever: the opposite of a read at a browser's rate.
  - The one sign-in that lasts, the "game ticket", becomes a website session only through
    Battle.net's login server. That is the connection the EULA names most plainly, it
    stops to demand a security checkpoint page after idle time, and it is the one openbnet
    keeps switched off until the user accepts the risk
    ([Q3](#bgs-battlenets-protobuf-rpc-and-the-game-ticket-login)) **[code]**.

What the games come from is the same in every project that lists owned Battle.net games: the
private endpoints behind the account website, `account.battle.net/api/games-and-subs` and
`/api/classic-games`, read with that website's session. Playnite, both GOG Galaxy plugins,
DroidDeck and openbnet read them through an embedded browser window; game-vault and backlogia
from a pasted `Cookie` header; butaca from JSON the user's browser fetched.

What the second round settled:

- **A read from inside the page works** in Firefox and Chrome, with host permission for
  `account.battle.net` only **[tested]**.
- **`titleId` is the game's program code** as four ASCII bytes, so an unknown title still has
  a stable, readable id and the static catalog is only needed for names IGDB can match
  ([Q3](#account-website-api-what-everyone-uses)) **[code]**.
- **Games can leave an account** ([Q6](#q6-can-a-game-leave-an-account)), so this is a Sync
  and not an Import: a Sync keeps each Match and Skip, and notices a game that left.
- **The "5 of 22" report counts free-to-play titles as owned**, so it says little about
  whether bought games are missing ([Q3](#account-website-api-what-everyone-uses)).

Where the first round's questions stand:

1. **How long the cookie session survives.** *Under 2 hours unused **[tested]**; whether that
   is an idle limit or a fixed age was never measured and no longer matters.*
2. **Whether a game bought but never launched appears** in `games-and-subs`. *Yes, reported
   by a user in [#1687](https://github.com/drzero42/nexorious/issues/1687) on 2026-12-24: their
   only game, The Outer Worlds 2 (`titleId` 4280907), bought and never installed, is listed
   with `gameAccountStatus`, `gameAccountName`, `gameAccountRegion` and
   `lastPlayedDateMillis` all `null`; `classic-games` is empty. Whether the list is complete
   for a larger library is still open.*
3. **Whether `streaming.titles` (Blizzard's official "playable titles" API) can be requested
   by an ordinary developer client.** *No: Blizzard silently drops the scope **[tested]**.*
4. **Whether the "game ticket" (`ST=`) login can feed a sync.** *Only through the login
   server (above); rejected.*

Still unknown, and only a real account can answer:

- How a game had through Game Pass looks in `games-and-subs`, and whether anything tells it
  from a bought one.
- What a `classic-games` entry looks like on an account that has one.
- Whether `games-and-subs` is complete for a library of more than one game.

### The server-side route that was not chosen

The first round recommended a cookie-paste Connection modelled on
[botchris/game-vault](https://github.com/botchris/game-vault), a self-hosted Go server:

1. The user signs in on `account.battle.net` in their own browser (2FA and captcha happen
   there) and pastes the `Cookie` request header into the server once.
2. The server calls `GET https://account.battle.net/api/games-and-subs` and
   `/api/classic-games` with those cookies.
3. When the short-lived site session expires, the server renews it by following
   `/oauth2/authorization/account-settings`, which signs the site in again from Battle.net's
   longer-lived single-sign-on cookie, and stores the renewed cookies. A keep-alive request
   about every 15 minutes stops the session from expiring when idle.

Testing showed that step 1 as game-vault describes it is not enough: the cookies the renewal
needs have path `/login`, so they are not in the `Cookie` header of an `account.battle.net`
page. The user must also copy the header of a request to `eu.account.battle.net/login/...`.
With both, renewal works without a password, from another IP and with any User-Agent
**[tested]**. The sections below on cookies, renewal and a keep-alive job record what that
route would need; none of it is planned.

## Tests on a throwaway account (2026-12-15)

All tests ran on a new, free Battle.net account (EU region) with no games, signed in in a
private browser window. A small Go probe stood in for the server: it held a
cookie jar, called `GET account.battle.net/api/games-and-subs`, and on a 401 followed
`/oauth2/authorization/account-settings` the way game-vault does. It logged hosts, paths,
status codes, query parameter names and `Set-Cookie` names with their scope and expiry, never
values.

### The official API: `streaming.titles` is partner-only

- A developer client was registered at develop.battle.net (redirect URL `https://localhost`;
  the "no service URL" option needs an intended-use text instead). The portal answers a
  client name that is already taken with a bare `500 INTERNAL_SERVER_ERROR`.
- `oauth.battle.net/authorize` with `scope=openid%20streaming.titles` showed an account
  picker and a consent screen, then redirected with a `code`, not an error.
- Exchanging the code at `oauth.battle.net/token` returned `"scope": "openid"`,
  `"expires_in": 86399` and no `refresh_token`. Blizzard drops the scope it won't grant
  instead of failing, so the token response is the only place to see the refusal.

This confirms Q1's documented 24-hour tokens without a refresh token, and closes the official
route for an ownership list.

### What a sign-in sets

A HAR recording of a full sign-out and sign-in showed these cookies (all `Secure`; HttpOnly
unless noted):

| Cookie | Domain | Path | Lifetime | Set when |
|---|---|---|---|---|
| `SESSIONID` | account.battle.net (host-only) | `/` | 30 minutes, refreshed on each request | site session |
| `XSRF-TOKEN` | account.battle.net (host-only) | `/` | browser session, not HttpOnly | site session |
| `SESSIONID` | oauth.battle.net (host-only) | `/` | browser session | OAuth step |
| `JSESSIONID` | .battle.net | `/login` | 30 minutes | login pages |
| `loginChecked` | .battle.net | `/` | 30 minutes | OAuth step |
| `bnet.extra` | .battle.net | `/login` | `Max-Age=2147483647` (2095) | email accepted |
| `bnet.pam` | .battle.net | `/login` | 1 year | password page |
| **`BA-tassadar`** | .battle.net | **`/login`** | **1 year** | password accepted |
| `BA-tassadar-login.key`, `login.key`, `opt` | .battle.net | `/` | 1 year | password accepted |
| **`BA-tassadar-cl`, `cl`** | .battle.net | **`/login`** | **browser session (no expiry)** | password accepted |

- The web sign-in offers no "keep me logged in" option; the one-year cookies are set anyway.
- The sign-in itself is SRP (`POST eu.account.battle.net/login/srp`), so the password is never
  sent; a server could not easily sign in with a password even without the captcha.
- Signing out (`/login/logout`) deletes every one of these cookies.
- Two more cookies, `auth.permit.<hex>` and `remember.auth.permit.<hex>`, are sent to the
  login pages; they were set before the recording started, so their lifetime is unknown.

### Renewal works, and what it needs

With the site session cookies removed (every `SESSIONID`, `JSESSIONID` and `loginChecked`),
the probe got back in without a password, in one round of redirects:

1. `account.battle.net/oauth2/authorization/account-settings` → `oauth.battle.net/authorize`
2. → `eu.account.battle.net/login/en-us/`, which recognises the `/login` cookies and redirects
   back with an **`ST` ticket**
3. → `oauth.battle.net/authorize?ST=...` → a `code` →
   `account.battle.net/callback/oauth2/code/account-settings` → a fresh `SESSIONID`, and
   `games-and-subs` answers 200.

Removing cookies one group at a time showed what the renewal needs:

| Removed | Renewal |
|---|---|
| `auth.permit.*` and `remember.auth.permit.*` | works |
| `cl` alone, or `BA-tassadar-cl` alone | works |
| **both `cl` and `BA-tassadar-cl`** | **fails**: the login page asks for the password |
| everything without a one-year expiry except the tracking cookies | fails (same) |

So the renewal needs `BA-tassadar` plus at least one of `cl` / `BA-tassadar-cl`; the latter
two are browser-session cookies. Whether `bnet.pam`, `bnet.extra`, `login.key`,
`BA-tassadar-login.key` and `opt` are each needed was not tested; all of them last a year or
more. A renewal re-sets `opt` but never `BA-tassadar` or `cl`, so use does not extend the
cookies themselves. Whether Blizzard's server-side session behind them expires at a fixed age
or after a stretch without use is not known yet (see [Still open](#still-open)).

When renewal fails, it fails the same way every time: the login page deletes `opt`, bounces
once more through `oauth.battle.net/authorize`, and lands on `/login/en-us/` (unknown account)
or `/login/en-us/password` (known account, password needed).

### What doesn't matter

- **User-Agent**: the signing-in browser's exact UA, an older browser UA and Go's default
  `Go-http-client/1.1` all renewed. The server need not pose as a browser.
- **IP address**: a renewal from a mobile connection (a different public IP, same
  country) worked. A datacenter IP was not tried.
- **A copy of the cookie jar**: restoring an older saved jar kept working alongside the
  current one, so the cookies are not rotated on use.

### What a user would have to copy

The cookies the renewal needs have path `/login` and are HttpOnly, so the `Cookie` header of a
page like `account.battle.net/overview` does **not** contain them; copying that header (what
game-vault asks for) gives a session that works for up to 30 minutes and then cannot renew.
The user would have to copy the `Cookie` header of a request to
`eu.account.battle.net/login/...` as well. A browser that is already signed in redirects past
the login page quickly, so this is fiddly: DevTools' "Persist Logs"/"Preserve log" must be on.

### Still open

- **Lifetime** (no longer pursued: the chosen design stores no session, so the tests planned
  below were not run): how long Blizzard keeps honouring `BA-tassadar` + `cl` when a server keeps
  sending them after the browser has forgotten `cl`, and whether that limit is a fixed age or
  an idle timeout. Copies of one jar share the same server-side session, so the test uses two
  separate sign-ins: one renewed every 2 hours, one renewed once a day (each with ±30% jitter).
  How to read the results:
  - Both survive: the idle limit is at least a day; extend the test to weekly, then untouched.
  - The 2-hour one survives and the daily one dies: the session expires after hours without
    use, and a Connection needs a keep-alive job (see below).
  - Both die at about the same age: the limit is a fixed age that a keep-alive cannot extend,
    and its length decides whether the Connection is worth building.
  - The first dies right after the second sign-in: Blizzard allows one session per account.

  Results so far:
  - **First night (2026-12-15/16) [tested]**: the two sign-ins were made at 22:47 and 22:48
    CET, and both renewed at 22:49. At its next check, at 00:47 after 1h58m unused, the 2-hour
    session was refused: renewal ended at the `/login` password page. The daily one was
    stopped after 8 hours, before its first check, so it gave no result.
  - **What this settles**: a second sign-in does not end the first (the first renewed after
    the second sign-in), so Blizzard allows more than one session per account. A session left
    unused dies in under 2 hours, which fits game-vault's 15-minute keep-alive.
  - **Still unknown**: whether that limit is an idle timeout or a fixed age under 2 hours.
    Next: separate sign-ins renewed every 15, 30 and 60 minutes, run within a working day. If
    the 15-minute one lives past 2 hours, the limit is idle time and a keep-alive works; if
    all three die at the same age, a keep-alive cannot help.

  Milestones after that: a day, a week, a month (whether the one-year cookie expiry means
  anything).
- **Data quality**: how `games-and-subs` compares with what the desktop client shows for a
  library of more than one game. A bought, never-launched game does appear (question 2 in
  the summary), and the 5-of-22 report counts free-to-play titles as owned
  ([Q3](#account-website-api-what-everyone-uses)).
- **Game ticket → site session.** Settled from openbnet's code, without a test: the ticket
  becomes a site session only through Battle.net's login server
  ([Q3](#bgs-battlenets-protobuf-rpc-and-the-game-ticket-login)).
- **Datacenter IPs**, and regions other than EU.

## Tests in the Browser helper (2027-01-02)

A throwaway add-on with the Browser helper's own manifest permissions (branch
[`prototype/battle-net-helper-read`](https://github.com/drzero42/nexorious/tree/prototype/battle-net-helper-read/extension/prototype-battle-net-read))
asked for host permission for `https://account.battle.net/*` only, opened
`https://account.battle.net/overview` in a tab, and waited until the tab was on that host,
outside `/login`, and loaded. It then ran `fetch` inside the page for `/api/`,
`/api/games-and-subs` and `/api/classic-games`, in both the add-on's isolated world and the
page's own, and logged status, content type and the shape of the answers, never values. The
account was the same EU throwaway with no games, signed out at the start.

| Browser | Sign-in took | Result |
|---|---|---|
| Firefox 162 | 184.9 s | All three answered 200 with JSON and no redirect; identical in both worlds; both lists empty |
| Chrome 159 | 36.6 s | Same |

What this settles **[tested]**:

- A same-origin `fetch` from the page needs no cookie access and no token header: the
  browser sends the session itself.
- While the user signs in, the tab is on hosts the add-on has no permission for
  (`eu.account.battle.net` and others), so its URL cannot be read. The add-on treats that as
  "still signing in" and needs no wider permission.
- The isolated world is enough; nothing has to run in the page's own world.
- Free-to-play titles are not listed for an account that never touched them: both lists were
  empty.

Not tested: a start with the browser already signed in, and any account that has games.

## How Nexorious signs in today (for comparison)

- **Epic**: the user pastes an authorization code. Nexorious hands it to legendary
  (`Authenticate`) and stores legendary's `user.json` as the Connection. From then on,
  legendary refreshes the session.
  [code: internal/storefront/epic_games_store.go:41-65](../../internal/storefront/epic_games_store.go)
- **Amazon**: nile generates a login URL with a PKCE verifier and serial. Nexorious seals
  them into an encrypted attempt id that expires after 15 minutes. The user signs in and
  pastes the landing URL, and Nexorious extracts `openid.oa2.authorization_code` from it.
  [code: internal/storefront/amazon_games.go:66-120](../../internal/storefront/amazon_games.go),
  [internal/services/amazongames/auth.go:18-35](../../internal/services/amazongames/auth.go)
- Battle.net exists today only as a manual storefront with no Connection.
  [code: internal/db/migrations/20261210000001_add_battle_net_storefront.tx.up.sql](../../internal/db/migrations/20261210000001_add_battle_net_storefront.tx.up.sql)

This was written for the cookie-paste Connection, which was not chosen
([Summary](#summary-and-recommendation)). Such a Connection fits the same stored-credential
shape (`internal/storefront` stores an opaque sign-in blob), and the renewed cookies would be
written back after each sync **[inferred]**. What has no counterpart today is the keep-alive:
a periodic request between syncs. It would need a periodic job, like those in
`internal/scheduler`.

### Would a keep-alive job help other storefronts?

Today a stored sign-in is refreshed only as a side effect of a sync: a sync writes back GOG's
rotated refresh token, Epic's `user.json` and Amazon's user data
[code: internal/storefront/refresh.go](../../internal/storefront/refresh.go). A keep-alive
only adds something for a sign-in that expires when unused, and only when that idle limit is
shorter than the time a user may go between syncs.

| Storefront | How the sign-in expires | Keep-alive? |
|---|---|---|
| Steam | API key; does not expire | No |
| PSN | NPSSO, about 2 months after issue, whatever its use ([docs/sync.md](../sync.md#credential-errors)) | No: fixed age |
| Humble Bundle | Ory session, 90 days after sign-in ([docs/sync.md](../sync.md#credential-errors)); Ory extends a session only on a new sign-in or through the site's admin API ([Ory](https://www.ory.com/docs/kratos/session-management/refresh-extend-sessions)) | No: fixed age |
| Epic | legendary's refresh token expires about 23 days after it was issued and is replaced on every refresh, so its expiry moves with use ([Heroic support thread](https://www.answeroverflow.com/m/1079344811733159976)) **[unverified]** | No: any scheduled sync keeps it alive; a manual-only user who waits 23 days reconnects |
| GOG, Amazon | Refresh tokens with no published lifetime; long-lived in practice **[unverified]** | No evidence of a need |
| Battle.net | The server-side session behind `BA-tassadar` + `cl`; under 2 hours unused **[tested]**, idle limit or fixed age not known (see [Still open](#still-open)) | Not applicable: no Battle.net sign-in is stored |

The rule: an idle limit as long as Epic's is left to scheduled syncs. One of hours or a day
gets a keep-alive job that runs whatever the sync frequency, since asking a user to reconnect
daily is not acceptable. A Battle.net Connection would have been the only one to need such a
job: a sign-in-only touch (no library fetch), writing back through the same guard as a sync's
refresh and flagging a failure as a credentials error. No storefront needs one today.

## Q1. The official API (develop.battle.net)

**No endpoint for general game ownership is open to ordinary developers.**

- Blizzard lists four OAuth scopes **[doc]**
  ([Using OAuth](https://community.developer.battle.net/documentation/guides/using-oauth)):

  | Scope | Gives access to | Example endpoint |
  |---|---|---|
  | `wow.profile` | the user's WoW characters | `/profile/user/wow` |
  | `sc2.profile` | the user's StarCraft II profile | `/sc2/profile/user` |
  | `d3.profile` | the user's Diablo III profile | `/d3/profile/user` |
  | `openid` | OIDC user info | `https://oauth.battle.net/userinfo` |

  Without any scope, an app gets only the account ID and BattleTag **[doc]**.
- The authorization-code flow covers only `/userinfo` and the `/profile/user/wow*`
  endpoints **[doc]**
  ([Authorization Code Flow](https://community.developer.battle.net/documentation/guides/using-oauth/authorization-code-flow)).
- Inferring ownership from per-game profiles works for three games at most. A WoW account
  list implies WoW, and an SC2 or D3 profile implies those games. Nothing covers Overwatch,
  Hearthstone, Diablo IV, Call of Duty, the classic games or third-party titles **[inferred]**.
  A WoW account can also be a trial or lapsed.
- **Streaming Provider Service (SPS).** Blizzard documents an API that "enables Blizzard
  cloud gaming partners the ability to query the list of titles to which a player has
  access", using scopes `streaming.titles` and `openid` **[doc]**
  ([SPS summary](https://community.developer.battle.net/documentation/streaming-provider-service)).
  - The page also lists the title IDs it returns, 45 in total. These are the same numeric
    `titleId`s that `games-and-subs` uses: WoW `5730135`, Hearthstone `1465140039`,
    Overwatch 2 `5272175` **[doc]**.
  - The page is written for partners, and its API reference link returns 404.
  - A 2025 forum thread asking how to use SPS got only a community answer: endpoints other
    than the documented ones are "probably meant for Blizzard itself or their partners"
    ([forum](https://us.forums.blizzard.com/en/blizzard/t/fetching-a-users-owned-games/53759)).
  - Whether an ordinary client may request `streaming.titles` is **unknown**.
- **Tokens.** Access tokens "last for 24 hours". The documented token response has no
  `refresh_token` field **[doc]** ([Using OAuth](https://community.developer.battle.net/documentation/guides/using-oauth),
  [Authorization Code Flow](https://community.developer.battle.net/documentation/guides/using-oauth/authorization-code-flow)).
  So even an official SPS integration needs the user to authorize again every day. The only
  workaround is the silent re-authorization through browser cookies that the melcom Galaxy
  fork uses (Q4), which brings back the cookie problem **[inferred]**.
- **What the flow requires.**
  - A client ID and secret from the Developer Portal. Client names are globally unique.
  - An HTTPS redirect URI. The portal "does not validate redirect URIs", and `https://localhost`
    is accepted for testing **[doc]**.
  - Hosts: `oauth.battle.net` for US/EU/APAC, and `oauth.battlenet.com.cn` for CN **[doc]**.

  A self-hosted app would make each admin register their own client, as with the IGDB
  credentials, then have users paste the `https://localhost?code=...` landing URL, as with
  Amazon **[inferred]**.
- **Shared client IDs get revoked.** The original GOG Galaxy plugin shipped a shared client
  ID and secret
  ([consts.py:24-28](https://github.com/bartok765/galaxy_blizzard_plugin/blob/83cfb024ebc00cbc71702f101671bea596cfc96f/src/consts.py#L24-L28)).
  The maintained fork reports that "the original shared OAuth credentials were revoked by
  Blizzard, so every user needs a free personal API client" **[reported]**
  ([README:66](https://github.com/melcom-creations/galaxy-integration-battlenet/blob/7aa0b6fb8e9e8466ccc9b9287f156537be14dd27/README.md)).

## Q2. Go modules

| Module | Status | Ownership coverage |
|---|---|---|
| [FuzzyStatic/blizzard](https://github.com/FuzzyStatic/blizzard) v3 | Maintained: last push 2026-10-31, latest release v3.1.2 (2026-03-24) | Official API only. It has `UserInfoHeader`, the WoW, SC2 and D3 profile calls and an authorization-code helper. Since 2026-03 it also has `SPSPlayableTitles` (`GET <apiHost>/streaming/titles`, scopes `streaming.titles` + `openid`) **[code]** ([sps.go](https://github.com/FuzzyStatic/blizzard/blob/0de70e300685cd509d010432d960038cd27db6af/sps.go), [oauth/oauth.go](https://github.com/FuzzyStatic/blizzard/blob/0de70e300685cd509d010432d960038cd27db6af/oauth/oauth.go)). Its response struct (`titles[] {id,name}`) is written from the docs' prose and is not confirmed against a real response **[code comment]** ([sps/sps.go](https://github.com/FuzzyStatic/blizzard/blob/0de70e300685cd509d010432d960038cd27db6af/sps/sps.go)). |
| `golang.org/x/oauth2/endpoints.Battlenet` | Maintained | Endpoint constants only, and they point at the legacy `battle.net/oauth/*` URLs rather than `oauth.battle.net` **[code]** ([endpoints.go](https://github.com/golang/oauth2/blob/master/endpoints/endpoints.go)). |
| mitchellh/go-bnet, munsy/battlenet, jgrancell/go-battlenet, kjhickman/bnet-client | Stale (2017–2025) | Official API wrappers. No ownership. |
| [botchris/game-vault](https://github.com/botchris/game-vault) `internal/adapters/outbound/battlenet` | Active (2026-10) | An application, not a library: an internal package of a Go server. It is the only Go code found that lists owned games, using the cookie approach (Q4). |

| [mechie/butaca](https://github.com/mechie/butaca) `internal/provider/battlenet` | Active (2026-12), MIT | An application too. It makes no request to Battle.net: it parses `games-and-subs` and `classic-games` JSON that the user's browser fetched (Q4). |

No Go module talks to the account website or to BGS for ownership; a search on 2027-01-02
found none either.

## Q3. Reverse-engineered endpoints and protocols

### Account website API (what everyone uses)

- `GET https://account.battle.net/api/games-and-subs` returns `{"gameAccounts":[...]}`.
  Each entry has `titleId`, `localizedGameName`, `gameAccountName`,
  `gameAccountUniqueId{gameAccountId,gameServiceRegionId,programId}`, `gameAccountRegion`,
  `regionalGameFranchiseIconFilename`, `gameAccountStatus`, `titleHasSubscriptions` and
  `titleHasGameTime` **[code]**
  ([Playnite GamesAndSubs.cs](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/Models/GamesAndSubs.cs)).
  unifideck also observed `lastPlayedDateMillis`, `displayOrder`, `customDownloadLink`, and
  status values `Good` and `Trial` **[reported]**
  ([unifideck battlenet.md:274-285](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
- **`titleId` is the program code**, read as big-endian ASCII bytes: `5730135` is `WoW`,
  `17459` is `D3`, `1465140039` is `WTCG` (Hearthstone), `5272175` is `Pro` (Overwatch),
  `4613486` is `Fen` (Diablo IV), `1396920146` is `SCOR` and `4280907` is `ARK` (The Outer
  Worlds 2). All seven match the product codes in Playnite's catalog **[code]**
  ([BattleNetGames.cs](https://codeberg.org/CrowIsTaken/PlayniteExtensions/src/commit/97753251b9330a5192c6fc90b53b866ebebf00c3/source/Libraries/BattleNetLibrary/BattleNetGames.cs)).
  So a title no catalog knows still has a stable id and a name (`localizedGameName`).
- `GET https://account.battle.net/api/classic-games` returns `{"classicGames":[...]}`: the
  old CD-key titles (Diablo II, Warcraft III and so on), matched by name or icon filename
  **[code]**
  ([Playnite BattleNetAccountClient.cs:19,37-43](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/Services/BattleNetAccountClient.cs#L19-L43)).
- `GET https://account.battle.net/api/` reports `authenticated`, `loginUri` and `logoutUri`
  (it returns 401 when signed out) **[code]**; signed in, it also carries the user's IP
  address and account id **[tested]**, so a read that only wants games should leave it alone
  ([same file:73-121](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/Services/BattleNetAccountClient.cs#L73-L121)).
  Other endpoints unifideck found: `/api/overview` and `/api/details` (identity),
  `/api/transactions?regionId=N` (a purchase ledger, scoped to one region) and
  `/api/external-subs` (Game Pass link) **[reported]**
  ([battlenet.md:298-312](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
- **Renewal.** Visiting `https://account.battle.net/oauth2/authorization/account-settings`
  refreshes the site's session from the Battle.net login cookies. Playnite comments that
  "This refreshes authentication cookie" **[code]**
  ([BattleNetAccountClient.cs:109-111](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/Services/BattleNetAccountClient.cs#L107-L121)).
  The Galaxy plugin
  ([backend.py:89-120](https://github.com/bartok765/galaxy_blizzard_plugin/blob/83cfb024ebc00cbc71702f101671bea596cfc96f/src/backend.py#L89-L120)),
  game-vault
  ([provider.go:38-41,187-216](https://github.com/botchris/game-vault/blob/d90d75e2fcb0392dd88238606a9bf81495f1d278/internal/adapters/outbound/battlenet/provider.go#L187-L216))
  and DroidDeck
  ([BattleNetLibrary.kt:24](https://github.com/Droid-Deck/DroidDeck/blob/0745f2331e69f41aaa88b26ed3e77b02ac315e6b/app/src/main/java/com/droiddeck/launcher/stores/battlenet/BattleNetLibrary.kt#L18-L24))
  use the same URL.
- **Authentication: cookies only.**
  - The OAuth access token does not open these endpoints. The melcom fork says "Account
    website sessions are independent of the personal OAuth client" and sends
    `Authorization: None` **[code]**
    ([backend.py:112-119](https://github.com/melcom-creations/galaxy-integration-battlenet/blob/7aa0b6fb8e9e8466ccc9b9287f156537be14dd27/src/backend.py)).
  - unifideck captured 21 `.battle.net` cookies on a working session, including `bnet.pam`,
    `bnet.extra`, `web.id`, `SESSION`, `JSESSIONID`, `XSRF-TOKEN`, `BA-tassadar*` and
    `login.key` **[reported]**
    ([battlenet.md:267-272](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
  - Which cookie is the long-lived SSO one, and how long it lasts, is **unknown**.
  - DroidDeck sends `X-XSRF-TOKEN` from the `XSRF-TOKEN` cookie **[code]**
    ([BattleNetLibrary.kt:55-56](https://github.com/Droid-Deck/DroidDeck/blob/0745f2331e69f41aaa88b26ed3e77b02ac315e6b/app/src/main/java/com/droiddeck/launcher/stores/battlenet/BattleNetLibrary.kt)).
    Playnite and game-vault make plain GETs without it.
- **`games-and-subs` is not a purchase list.** unifideck measured 5 `gameAccounts` on an
  account whose client showed 22 playable titles, and an empty `classic-games`. The
  endpoint lists titles that have a *game account* (free-to-play titles the user has
  touched, subscriptions, Call of Duty), not everything bought **[reported]**
  ([battlenet.md:293-312, 463-515](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
  This looked like the biggest data-quality risk, but the 22 is not a count of bought games:
  unifideck treats every free-to-play title in the catalog as owned (Q4), and a free-to-play
  title the account never touched is not in `games-and-subs` **[tested]**. A bought,
  never-launched game is listed (summary, question 2). What remains open is a real library
  of several bought games.
- **Purchases.** openbnet reads `/api/transactions?regionId=1`, `2` and `3` as an extra
  source next to the two lists **[code]**
  ([site.rs](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/crates/openbnet-account/src/site.rs)).
  Its product titles include bundles and game time, so it is not a list of games.

### The client's own ownership data (desktop only)

- The desktop client keeps the account's license IDs in `AppData/Local/Battle.net/CachedData.db`
  (SQLite, key `features_cached_data_points`). It also caches Blizzard's "PUB" catalog as
  JSON fragments whose `program_configuration` rules turn licenses and game accounts into
  products. unifideck evaluated those rules and got all 22 titles **[reported]**
  ([battlenet.md:463-622](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
- This data exists only on a PC with the client installed and signed in, so a server cannot
  use it **[inferred]**.
- The same goes for the Agent's local HTTP API (random loopback port, requests are
  auth-gated), `product.db` (installed games only) and `aggregate.json` (installed games
  only) **[reported]** (same doc, sections 10-11;
  [Lutris battlenet.py:262-320](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/battlenet.py#L262-L320)).

### BGS (Battle.net's protobuf RPC) and the "game ticket" login

- **The ticket login.** Opening
  `https://<region>.battle.net/login/en/?externalChallenge=login&app=<program code>` and
  signing in ends on a redirect to `http://localhost:0/?ST=<REGION>-<32 hex>-<account id>`.
  That `ST` value is the ticket a game uses to sign in. It is bound to the program code
  **[code]**
  ([DroidDeck BattleNetAuth.kt:12-17,33-34,49-53](https://github.com/Droid-Deck/DroidDeck/blob/0745f2331e69f41aaa88b26ed3e77b02ac315e6b/app/src/main/java/com/droiddeck/launcher/stores/battlenet/BattleNetAuth.kt#L12-L53)).
  BnetTokenator tells users to copy it from the address bar and says "Tokens should last
  ~1 year" **[reported]**
  ([README](https://github.com/InvoxiPlayGames/BnetTokenator/blob/e1c98535c1d33a845f165738f60ec30e4fd2e7db/README.md)).
  This is exactly the Amazon-style paste-the-landing-URL shape, and needs no browser on the
  server.
- **What the ticket opens.** It is a BGS web credential.
  - `bgs.protocol.authentication.v1.LogonRequest` carries `cached_web_credentials`
    **[code]**
    ([authentication_service.proto:52-62](https://github.com/lohvht/azothacore-rs/blob/06993098acf9c5b2e19cf8670a348bbf4e90b818/crates/bnet-rpc/protos/current/bgs/low/pb/client/authentication_service.proto)).
  - `AccountService.GetLicenses` (method 32) takes `fetch_account_licenses`,
    `fetch_game_account_licenses` and `program`, and returns `AccountLicense{id, expires}`
    **[code]**
    ([account_service.proto:19,87-98](https://github.com/lohvht/azothacore-rs/blob/06993098acf9c5b2e19cf8670a348bbf4e90b818/crates/bnet-rpc/protos/current/bgs/low/pb/client/account_service.proto),
    [account_types.proto:14-17](https://github.com/lohvht/azothacore-rs/blob/06993098acf9c5b2e19cf8670a348bbf4e90b818/crates/bnet-rpc/protos/current/bgs/low/pb/client/account_types.proto)).
  - A real third-party BGS client exists: d2r-discord-bot logs in to Blizzard's live servers
    as program `OSI` (Diablo II: Resurrected) with web credentials. It opens with a "BAN
    WARNING" **[code]**
    ([BnetSession.cpp](https://github.com/ejt1/d2r-discord-bot/blob/033dbf34e3d14bb492a5bf4c859f3bd7cce99fd6/src/d2r-discord-bot/src/BnetSession.cpp),
    [README](https://github.com/ejt1/d2r-discord-bot/blob/033dbf34e3d14bb492a5bf4c859f3bd7cce99fd6/README.md)).
- **Nobody has used BGS to list a user's licenses.** No public project found does it. The
  other hits are all server emulators.
- **Unknowns.** Would a session signed in for one program return the whole account's
  licenses? Would the license IDs then need the PUB catalog rules to become games? How
  would a server fetch that catalog? None of this is checked.
- **The ticket and the account website [code].** The first round guessed that
  `oauth.battle.net/authorize?ST=...` might take a game ticket directly. openbnet shows the
  route that works, and it goes through the login server:
  1. The `externalChallenge` login (`app=app`) gives the `ST` ticket
     ([game_token.rs](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/crates/openbnet-account/src/game_token.rs)).
  2. A WebSocket to `<region>.actual.battle.net:1119` signs in with it as web credentials and
     asks for a one-time token
     ([bgs.rs](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/crates/openbnet-account/src/bgs.rs)).
  3. `https://us.account.battle.net/login/sso?token=...` turns that token into a site session
     ([client.rs](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/crates/openbnet-account/src/client.rs)).

  Three things rule it out for a server:
  - The login server can answer a sign-in with a checkpoint: a web page the user must
    complete before it goes on. openbnet shows that page in its own window; a headless
    server has nobody to show it to.
  - It is the connection EULA §1.C names. openbnet's README says so and keeps it switched
    off until the user turns it on
    ([README](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/README.md)).
  - Even when it works it fixes only the sign-in: the games still come from
    `games-and-subs`.

  openbnet is GPL-3.0, so this doc takes facts from it and no code.
- This route needs a BGS client in Go (TLS or WebSocket framing, protobuf, the
  service-hash dispatch) and sits squarely under the EULA's "unauthorized connection"
  clause (Q5) **[inferred]**.

## Q4. Independent clients and projects

### Embedded-browser clients (desktop or mobile)

- **Playnite BattleNetLibrary** (MIT, maintained). Its development moved to
  [Codeberg](https://codeberg.org/CrowIsTaken/PlayniteExtensions); the links below are to the
  older GitHub copy, and the Codeberg code reads the same endpoints the same way (checked at
  commit `97753251`, 2026-12-27). Its catalog now has 35 entries, partner titles included.
  - Sign-in: `Login()` opens a WebView at the logout URI and closes it once the user
    reaches `account.battle.net/overview`.
  - Each sync: an off-screen WebView visits the renewal URL, checks `/api/`, then reads
    `games-and-subs` and `classic-games`.
  - Mapping: entries are matched against a hard-coded catalog by `titleId` (`ApiId`).
    Unknown titles are skipped with a warning **[code]**
    ([BattleNetAccountClient.cs](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/Services/BattleNetAccountClient.cs),
    [BattleNetLibrary.cs:184-220](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/BattleNetLibrary.cs#L184-L220),
    [BattleNetGames.cs](https://github.com/JosefNemec/PlayniteExtensions/blob/886468f65724e6fd104f3a09847a17ba57cfb430/source/Libraries/BattleNetLibrary/BattleNetGames.cs)).
- **GOG Galaxy plugin, bartok765** (last push 2023-07, unmaintained).
  - Sign-in: Galaxy's `web_session` window runs OAuth `authorize` (scopes `wow.profile
    sc2.profile`) with a shared client and redirect `http://friendsofgalaxy.com`. The plugin
    keeps the window's cookies (it picks the region from the `JSESSIONID` domain) plus the
    access token.
  - Games: `games-and-subs` and `classic-games` on `{region}.account.blizzard.com`.
  - On a 401 it runs the renewal sequence **[code]**
    ([http_client.py:49-67,91-115,171-190](https://github.com/bartok765/galaxy_blizzard_plugin/blob/83cfb024ebc00cbc71702f101671bea596cfc96f/src/http_client.py),
    [backend.py:89-136](https://github.com/bartok765/galaxy_blizzard_plugin/blob/83cfb024ebc00cbc71702f101671bea596cfc96f/src/backend.py#L89-L136),
    [region_helper.py:7-20](https://github.com/bartok765/galaxy_blizzard_plugin/blob/83cfb024ebc00cbc71702f101671bea596cfc96f/src/region_helper.py#L7-L20)).
- **GOG Galaxy plugin, melcom-creations fork** (active, last push 2026-12-15).
  - Each user registers a personal client with redirect `http://127.0.0.1:43821/oauth/callback`
    **[code]**
    ([consts.py](https://github.com/melcom-creations/galaxy-integration-battlenet/blob/7aa0b6fb8e9e8466ccc9b9287f156537be14dd27/src/consts.py),
    [README:64-96](https://github.com/melcom-creations/galaxy-integration-battlenet/blob/7aa0b6fb8e9e8466ccc9b9287f156537be14dd27/README.md)).
  - It renews the 24-hour token silently by running `authorize` with the stored cookies and
    following only Blizzard redirects **[code]**
    ([http_client.py:156-190](https://github.com/melcom-creations/galaxy-integration-battlenet/blob/7aa0b6fb8e9e8466ccc9b9287f156537be14dd27/src/http_client.py)).
  - Games still come from the account website with cookies **[code]** (backend.py:112-125).
- **DroidDeck** (Android, very active).
  - Library: an off-screen WebView loads the renewal URL, then injected JavaScript fetches
    `/api/`, `/api/details`, `games-and-subs` and `classic-games` from inside the page
    **[code]**
    ([BattleNetLibrary.kt:18-70](https://github.com/Droid-Deck/DroidDeck/blob/0745f2331e69f41aaa88b26ed3e77b02ac315e6b/app/src/main/java/com/droiddeck/launcher/stores/battlenet/BattleNetLibrary.kt#L18-L70)).
  - Launching: it uses the separate `ST=` game-ticket login (Q3).
- **unifideck** (Steam Deck plugin, active).
  - Ownership: it reads the client's `CachedData.db` licenses and evaluates the PUB catalog
    rules locally.
  - It dropped `games-and-subs` as "not reachable from anything we can ship" without live
    browser cookies, and treats every free-to-play catalog title as owned **[reported]**
    ([battlenet.md:579-596](https://github.com/mubaraknumann/unifideck/blob/87e553cc0902cdb4ba08e4a21366a2927c3e2040/docs/feasibility/battlenet.md)).
- **openbnet** (Rust, GPL-3.0, active 2026-12): a Linux replacement for the desktop client.
  - Sign-in: a WebView on the account site; the login server only if the user switches it on
    (Q3).
  - Library: `games-and-subs`, `classic-games` and `/api/transactions` for three regions
    **[code]**
    ([site.rs](https://github.com/GloriousEggroll/openbnet/blob/e09ed493fea3773d614ff02b4de00b190424251e/crates/openbnet-account/src/site.rs)).
- **OpenPlay, Harbor and other launchers** inject JavaScript into a login window that
  fetches `games-and-subs`, `classic-games` and `overview` **[code]**
  ([OpenPlay electron/oauth.ts:313-362](https://github.com/Screamycat/OpenPlay/blob/a215b257caa8fe937279d827254701bfebda64c8/electron/oauth.ts)).

### Headless or self-hosted projects

- **game-vault** (Go, self-hosted, active).
  - Sign-in: the user pastes the `Cookie` header from `account.battle.net`.
  - On `ErrSignedOut` (401, 403, redirect to a login page, or HTML instead of JSON) it
    renews through the renewal URL.
  - It stores renewed cookies as an internal setting, and keeps the session alive with a
    `games-and-subs` request every 15 minutes, jittered ±30% **[code]**
    ([provider.go:1-8,38-41,114-216](https://github.com/botchris/game-vault/blob/d90d75e2fcb0392dd88238606a9bf81495f1d278/internal/adapters/outbound/battlenet/provider.go)).
  - Its docs say the Battle.net sign-in "has a captcha", which is why it reuses the browser
    session **[reported]**
    ([technical.md:342-343](https://github.com/botchris/game-vault/blob/d90d75e2fcb0392dd88238606a9bf81495f1d278/docs/technical.md)).
- **backlogia** (Python, self-hosted).
  - Sign-in: the user pastes the `Cookie` header from DevTools.
  - Games: plain `requests` calls to `games-and-subs` and `classic-games`.
  - **No renewal**: when the cookies expire the user pastes new ones **[code]**
    ([battlenet.py:12-49,171-187](https://github.com/sam1am/backlogia/blob/30c9e68f59e547549f78fd949279e4d2ca2f7279/web/sources/battlenet.py)).

- **butaca** (Go, self-hosted, MIT, active 2026-12).
  - No sign-in is stored and the server never calls Battle.net. A bookmarklet the user runs
    on the account site fetches the two lists and sends them to butaca; pasting the JSON is
    the other way in.
  - It leaves out entries whose status is `Trial` and names ending in beta, PTR, demo or
    test realm, and strips ®, ™, © and ℠ from names **[code]**
    ([battlenet.go](https://github.com/mechie/butaca/blob/24387d10c562c9016f55fca31ec8922a6327cc52/internal/provider/battlenet/battlenet.go)).
  - It is the closest project to the design Nexorious chose.

### Projects with no ownership sync

- **Lutris.** `load()` returns every game in a static `GAME_IDS` table. Installed games come
  from parsing a local `product.db`. There is no sign-in and no ownership check **[code]**
  ([battlenet.py:22,105-127,262-320](https://github.com/lutris/lutris/blob/6269f65b95f169d0ca6df1cbabca447267fcba7d/lutris/services/battlenet.py)).
- **Heroic.** Its store managers are gog, humble_bundle, itchio, legendary, nile, sideload,
  steam and zoom. Battle.net appears only as a sideload preset **[code]**
  ([storeManagers](https://github.com/Heroic-Games-Launcher/HeroicGamesLauncher/tree/main/src/backend/storeManagers)).
- **GameHub** (archived). Sources are gog, humble, itch and steam **[code]**
  ([sources](https://github.com/tkashkin/GameHub/tree/master/src/data/sources)).
- **Hydra.** No Battle.net integration found.

### Comparison table

| Project | Auth method | Endpoint for the game list | Needs browser or webview in-app | Refresh | Maintained |
|---|---|---|---|---|---|
| Playnite BattleNetLibrary | Web login in embedded WebView, cookies | `account.battle.net/api/games-and-subs`, `/classic-games` | Yes | Renewal URL on each sync | Yes (2026) |
| Galaxy plugin (bartok765) | OAuth authorize in Galaxy webview (shared client, since revoked), cookies + token | `{region}.account.blizzard.com/api/games-and-subs`, `/classic-games` | Yes | Renewal sequence on 401 | No (2023) |
| Galaxy plugin (melcom fork) | Personal OAuth client, loopback redirect, cookies + token | `account.battle.net/api/...` | Yes | Silent authorize with cookies | Yes (2026-12) |
| DroidDeck | WebView web login, plus `ST=` ticket login for launching | `account.battle.net/api/...` from inside the page | Yes | Reloads renewal URL | Yes (2026-12) |
| unifideck | Desktop client login under Proton | Local `CachedData.db` + PUB catalog | Yes (the whole client) | Client handles it | Yes (2026-12) |
| OpenPlay / Harbor / others | Login window + injected JS | `account.battle.net/api/...` | Yes | n/a | Varies |
| **game-vault** | **Pasted `Cookie` header** | `account.battle.net/api/...` | **No** | **Renewal URL + 15-minute keep-alive** | Yes (2026-10) |
| backlogia | Pasted `Cookie` header | `account.battle.net/api/...` | No | None | Yes (2026-06) |
| openbnet | WebView web login; login server only when switched on | `account.battle.net/api/...` + `/api/transactions` | Yes | Site cookie, or login server | Yes (2026-12) |
| **butaca** | **None stored: the user's browser hands over the JSON** | `account.battle.net/api/...`, fetched by the browser | **No** | **Not needed** | Yes (2026-12) |
| Lutris | None | None (static list); `product.db` for installed games | No | n/a | Yes |
| Heroic / GameHub / Hydra | n/a | No Battle.net library | n/a | n/a | n/a |
| FuzzyStatic/blizzard SPS | Official OAuth (`streaming.titles`) | `/streaming/titles` (official, likely partner-only) | No (paste landing URL possible) | None (24-hour token) | Yes |

## Q5. Risks

- **Terms of service.** Blizzard's EULA §1.C (License Limitations) forbids several relevant
  things **[doc]**
  ([EULA, revised 2024-03-21](https://www.blizzard.com/en-us/legal/fba4d00f-c7e4-4883-b8b9-1b4500a402ea/blizzard-end-user-license-agreement)):
  - "Data Mining": any "unauthorized process or software that intercepts, collects, reads, or
    'mines' information generated or stored by the Platform".
  - "Unauthorized Connections": "any connection using third-party programs or tools not
    expressly authorized by Blizzard".
  - Emulating or redirecting Blizzard's communication protocols (the "Matchmaking" item).

  A cookie-based read of the account website by a server arguably falls under the first
  two. A BGS client falls clearly under the second and third **[inferred]**. A read by the
  user's own browser, on pages the user can open by hand and only when the user asks, makes
  no connection of Nexorious's own; the EULA does not expressly allow it either
  **[inferred]**. This difference is why Nexorious stores no Battle.net sign-in
  ([Summary](#summary-and-recommendation)). Playnite and the Galaxy
  plugins have done the account-website reads for years. I found no report of a ban for
  them, but absence of reports is not evidence of safety.
- **Account-ban risk.** For the account-website approach, the risk is low but not zero: it
  issues read-only GETs at a browser's rate. The danger comes from frequent logins or
  request bursts, as the issue thread already warns **[inferred]**. For BGS, the risk is
  higher: d2r-discord-bot warns that such connections "may be subject for account suspension
  or closure" **[reported]**.
- **2FA and Authenticator.** Every viable approach leaves the login to the user's own
  browser, so 2FA and the Authenticator never reach the server **[inferred]**. A server
  logging in with a password itself would have to handle 2FA and captcha. That is not viable.
- **Captcha.** The Battle.net login shows an Arkose FunCaptcha to automated (Selenium)
  logins ([Stack Overflow, 2021](https://stackoverflow.com/questions/68272673/finding-arkose-fun-captcha-callback)),
  and game-vault cites the captcha as its reason for cookie reuse **[reported]**. This rules
  out a server-side username and password login.
- **Regions.**
  - OAuth uses `oauth.battle.net` for US/EU/APAC and `oauth.battlenet.com.cn` for CN
    **[doc]**.
  - The account website is the global `account.battle.net` in Playnite, game-vault and
    melcom. The older Galaxy plugin used `{eu,us,kr}.account.blizzard.com`, and
    `account.blizzardgames.cn` for China, which the melcom fork still uses **[code]**.
  - `gameAccountRegion` comes back as `US`/`KR`/`GLOBAL`, and `/api/transactions` is scoped
    per region **[reported]**.
  - China is a separate account system. Expect it not to work with the same code **[inferred]**.
  - `ST=` tickets carry a region prefix **[code]** (DroidDeck).
- **Stability of undocumented endpoints.** `games-and-subs` and `classic-games` have been
  stable from at least the Galaxy plugin's era (around 2019) until now: Playnite and DroidDeck
  read them in 2026. The `account.blizzard.com` hosts moved to `account.battle.net` along the
  way **[code]**. Blizzard can change them without notice. Playnite's need to keep extending
  its `titleId` catalog shows the mapping layer also needs upkeep (Blizzard's own SPS title
  table is a good seed).
- **Data completeness.** A bought game with no game account is listed (summary, question 2),
  and the one report of heavy under-reporting counts free-to-play titles as owned (Q3).
  Classic games come from a separate list matched by name or icon filename **[code]**.
  Whether a larger library is complete is not known.
- **Storing secrets.** Applies only to the route that was not chosen. The pasted cookies
  give full access to the account website, including the purchase history and personal
  details at `/api/overview`. They must be stored encrypted (as `internal/storefront`
  already does for other Connections) and never logged **[inferred]**.

## Q6. Can a game leave an account?

Yes, in several ways. None of this was checked on a real account; it comes from Blizzard's
and Microsoft's public pages and news reports as search results summarised them
**[reported]**, except where marked.

| Case | Leaves the account? |
|---|---|
| A game had through PC Game Pass with a linked Xbox account (for example Avowed, The Outer Worlds 2, Doom: The Dark Ages, Sea of Thieves, Call of Duty) | Yes, when the subscription ends or the game leaves Game Pass |
| A refunded or charged-back purchase | Yes |
| A game pulled from Battle.net (Destiny 2, 2019) | Yes **[from memory, not looked up]** |
| A trial or beta | Yes, it comes and goes |
| World of Warcraft without game time | No: the game account stays |
| A free-to-play title the account has touched | No |

What follows for Nexorious **[inferred]**:

- Battle.net is a Sync, not an Import: only a Sync notices a game that left, and only a
  Sync remembers a Match or Skip between runs.
- How a Game Pass title looks in `games-and-subs` is unknown, so nothing can yet tell it
  from a bought game. Until a real response shows a difference, it is listed as owned.
- Trials can be left out the way butaca does (Q4), as Nexorious already does for the
  Microsoft Store.
