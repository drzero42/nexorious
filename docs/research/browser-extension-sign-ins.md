# Browser extension for storefront sign-ins: research

Can a Firefox extension get a user's storefront sign-ins (cookies, tokens, sign-in codes) into
Nexorious, so the user stops copying them out of DevTools and address bars by hand? Gathered
2026-12-15 from MDN, Firefox's source, Mozilla's Extension Workshop and add-on policies, the
Chrome extension docs, the storefront-side projects named below and Nexorious's own code. The
same day a throwaway prototype was built and tried by hand in Firefox and Chrome; its results are
in [Prototype results](#prototype-results) and override the desk research where they differ.

Markers used below:

- **[doc]**: stated in official documentation (MDN, Extension Workshop, Chrome docs, a
  storefront's terms).
- **[code]**: verified by reading the source at the linked commit.
- **[reported]**: stated by another project's README, issue or write-up, not checked here.
- **[inferred]**: my conclusion, not stated in any source.
- **[unverified]**: a claim I could not confirm against a primary source.
- **[tested]**: seen working (or failing) in the prototype.

## Summary and recommendation

**Yes, for every storefront except Steam, in Firefox and in Chrome.** A prototype captured the
sign-in of all six (Battle.net, Humble, PSN, Epic, GOG, Amazon) and handed it to Nexorious, which
accepted it **[tested]**. A Battle.net cookie jar captured by the extension renewed itself
outside the browser, so the extension replaces the HAR recording **[tested]**.

The design that came out of the prototype:

- **Scope:** Battle.net, Humble, PSN, Epic, GOG and Amazon. Steam stays manual: its key would
  have to be scraped from Valve's page, and the key terms forbid sharing it (see
  [Q7](#q7-risks)).
- **On demand, repeatable.** The user runs a handoff when connecting a storefront, and again
  whenever its sign-in has expired. The extension does nothing in the background.
- **The handoff starts in Nexorious.** The storefront's Connection card shows "Get sign-in from
  this browser" when the extension is present. The extension:
  1. asks the user to approve it (the extension asks, not the page);
  2. opens the storefront in a new tab, in the same window and cookie store as the Nexorious tab;
  3. waits for the user to sign in, if they are not already;
  4. captures the value Nexorious needs;
  5. closes the tab and hands the value to the Nexorious page, which puts it in its own form.
- **Page and extension talk through a content script** on the Nexorious origin, with
  `window.postMessage`. The extension never holds a Nexorious credential and never calls the
  API: the SPA saves the sign-in with the user's own session. This removes the need for a write
  API key in the browser, or a new key scope, that the desk research below assumed (Q3, Q7).
- **Pairing:** the user clicks the extension's toolbar button on their Nexorious. The popup
  recognises the page by a `<meta name="application-name" content="Nexorious">` marker, asks
  the browser for permission on that origin, and registers the content script for exactly that
  origin. An options page lists paired instances and takes a typed URL as a fallback.
- **One codebase for Firefox and Chrome**, with a manifest per browser, in `extension/` in this
  repository.

What the extension buys is uneven:

| Gain | Storefronts | Why |
|---|---|---|
| Large | **Battle.net**, **Humble Bundle** | Today these mean DevTools: a cookie (Humble) or a HAR recording (Battle.net). The extension reads the cookie jar directly, including `/login`-path and session-only cookies a page header does not show. |
| Medium | **PSN** | Opening a JSON page and copying a 64-character value is easy, but it recurs about every 2 months. |
| Small | **Epic, GOG, Amazon** | The user copies one code or URL, once: these sign-ins then refresh server-side. The extension makes the step one click. |
| None | **Steam** | The API key never expires (see above). |

The cost is mostly around the code: a second shipped artifact with its own release pipeline and
store signing, the stores' data-consent rules for an add-on that hands authentication data to a
server, and an add-on shaped like an infostealer, so the trust it asks for is high (see
[Q4](#q4-distribution), [Q7](#q7-risks)).

The extension does **not** replace a server-side keep-alive for Battle.net. A browser is closed
most of the time, so it can re-seed a session, not keep one alive (see
[Q5](#q5-ongoing-refresh)).

## Prototype results

Built on 2026-12-15 as throwaway code: an MV3 extension in plain JavaScript and a stub in the SPA
(the "Get sign-in from this browser" button on the Connection cards, and a panel listing captured
Battle.net cookie names). It was tried by hand against a development instance on `localhost`, in
a Firefox private window and a Chrome incognito window. A private window kept the test accounts
away from everyday sessions; see [Still open](#still-open) for what that means for a real
extension.

| Storefront | Firefox | Chrome | How the value is captured |
|---|---|---|---|
| Humble Bundle | ✅ connected | ✅ captured | `cookies.getAll({domain: "humblebundle.com"})`, the `ory_session_…` cookie (HttpOnly), once the tab is on a non-login page. |
| PSN | ✅ connected | not tried | The `npsso` cookie on `ca.account.sony.com`. It is **not** HttpOnly, and its value equalled the `npsso` in the `ssocookie` JSON, so the JSON page is not needed. |
| Epic Games Store | ✅ connected | ✅ connected | The `authorizationCode` in the body of legendary's `id/api/redirect` page; it is not in any cookie or URL. |
| GOG | ✅ connected | not tried | The `embed.gog.com/on_login_success?…code=…` URL, seen in `tabs.onUpdated`; the whole URL is handed over, the server already parses it. |
| Amazon Games | ✅ connected | not tried | The SPA hands the extension the sign-in URL from `POST …/amazon-games/connection/login`; the extension opens only `https://` amazon.com URLs and watches for `www.amazon.com` with `openid.oa2.authorization_code`. |
| Battle.net | ✅ captured, renewal verified | ✅ captured | `cookies.getAll({domain: "battle.net"})`: 17 cookies, including `BA-tassadar`, `cl` and `BA-tassadar-cl` (path `/login`, the last two session-only, all HttpOnly). |

"Connected" means Nexorious's `PUT …/connection` accepted the value, which verifies it against the
storefront. The Battle.net jar was converted for the probe in
[battle-net-library-sync.md](battle-net-library-sync.md#renewal-works-and-what-it-needs). With
every `SESSIONID`, `JSESSIONID` and `loginChecked` cookie dropped, the probe got a 401, ran the
OAuth renewal and then read the library with a 200 **[tested]**.

What the prototype taught, per area **[tested]**:

- **Cookie store.** Capture from the store of the tab that asked:
  - Firefox tabs carry `cookieStoreId` (`firefox-private` in a private window).
  - Chrome tabs do not; `cookies.getAllCookieStores()` lists each store's `tabIds` (incognito is
    store `"1"`).
  - A tab created with the Nexorious tab's `windowId` lands in the same store. Firefox containers
    also need `cookieStoreId` on `tabs.create`; containers were not tried.
- **Partitioned cookies.** `getAll` with `partitionKey: {}` also returns partitioned cookies
  (Firefox; Chrome accepted it too). Humble's `__cf_bm` showed up partitioned under
  `https://humblebundle.com` in both browsers. None of the cookies Nexorious needs is partitioned.
- **Firefox's JSON viewer blocks scripting.** On a JSON page, `scripting.executeScript` fails with
  "Missing host permission for the tab", host permission or not. Firefox therefore reads Epic's
  page from the response with `webRequest.filterResponseData` (permissions `webRequest`,
  `webRequestBlocking`, `webRequestFilterResponse`), limited to tabs a handoff opened. Chrome has
  no `filterResponseData`, but it shows JSON as text in a `<pre>`, which `executeScript` reads.
- **Signing in first.** When the user is not signed in:
  - Epic's redirect page answers with `authorizationCode: null`; opening
    `www.epicgames.com/id/login?redirectUrl=<the redirect page>` brings the tab back to it after
    sign-in.
  - Sony's `ssocookie` page answers `invalid_grant`; sending the tab to `www.playstation.com`,
    where the user clicks Sign In, works. Guessing a sign-in URL (`my.account.sony.com`) did not:
    it showed no sign-in form.
- **Sony quirks.** Sony sets an **empty** `npsso` cookie when a sign-in does not complete, so only
  a non-empty one counts. One sign-in in the extension's tab ended without a session; the next
  one worked. The cause is not known.
- **Waiting for the sign-in.** The extension re-checks on `tabs.onUpdated`, on
  `cookies.onChanged` for that store, and on a 3-second timer. An "I have signed in" button on
  the page forces a re-check. Closing the storefront tab cancels the handoff.
- **Background lifetime.** Firefox's event page stays alive while a `runtime.connect` port to
  the content script is open. Chrome stops an idle service worker after about 30 seconds, so the
  content script sends a message on the port every 20 seconds while the user signs in.
- **Pairing.**
  - `permissions.request` from the popup worked in both browsers. The popup stayed open and got
    the answer.
  - Chrome fired `permissions.onAdded`, Firefox did not, so pairing must finish in the code that
    asked.
  - Match patterns carry no port, so the content script is registered for `http://host/*`. The
    exact origins, port included, are stored, and both the content script and the background
    check them.
  - After `scripting.registerContentScripts`, injecting the script into the instance's open tabs
    makes the button appear without a reload.
- **Consent.** `window.confirm` called from the content script works as the per-handoff prompt.
  A real extension wants its own, styled prompt.
- **Copy flow.** A popup click on a storefront page copied the captured value to the clipboard.
  It works, but leaves a secret in the clipboard.
- **One codebase.** `globalThis.browser || globalThis.chrome` with promises works in both MV3s.
  Firefox's manifest uses `background.scripts`; Chrome's uses a `service_worker` that loads the
  same files with `importScripts`, and drops the Firefox-only `webRequest` permissions. Message
  listeners use `sendResponse` and `return true`: in Firefox an `async` listener answers every
  message, with `undefined`, and so swallows messages meant for another listener.

Not tried: Firefox containers, a Nexorious on another host over HTTPS, the typed-URL pairing,
Chrome for PSN, GOG and Amazon, Firefox for Android, and any store review.

## What Nexorious needs today, per storefront

From the stored shapes in
[`internal/storefront/credentials.go`](../../internal/storefront/credentials.go), the request
bodies nexctl sends ([`cmd/nexctl/sync.go:27-50`](../../cmd/nexctl/sync.go)) and the user-facing
steps in [docs/sync.md](../sync.md#storefront-adapters) and the connection cards **[code]**:

| Storefront | PUT body | How the user gets it today |
|---|---|---|
| Steam | `steam_id`, `web_api_key` | Registers a key at `steamcommunity.com/dev/apikey` and looks up their SteamID64. |
| PSN | `npsso_token` | Signs in on playstation.com, opens `ca.account.sony.com/api/v1/ssocookie`, copies the `npsso` value from the JSON. |
| Epic | `auth_code` | Opens `www.epicgames.com/id/api/redirect?clientId=…&responseType=code` (legendary's client) and copies `authorizationCode` from the JSON ([`ui/frontend/src/types/sync.ts`](../../ui/frontend/src/types/sync.ts)). |
| GOG | `auth_code` (code or full URL) | Opens GOG's login with redirect `embed.gog.com/on_login_success?origin=client` and pastes the landing URL or its `code` ([`internal/services/gog/auth.go`](../../internal/services/gog/auth.go)). |
| Humble Bundle | `session_cookie` | Copies the `ory_session_…` cookie from DevTools as `name=value`. |
| Amazon | `attempt_id`, `redirect_url` | `POST …/amazon-games/connection/login` returns an Amazon sign-in URL and an encrypted attempt id. The user signs in and pastes the `www.amazon.com` URL carrying `openid.oa2.authorization_code` within 15 minutes. |
| Battle.net | (no Connection: the helper hands over the games, not a sign-in, [#1920](https://github.com/drzero42/nexorious/issues/1920)) | A stored sign-in would need `BA-tassadar` plus `cl` or `BA-tassadar-cl` (path `/login` on `.battle.net`), and probably `opt` and the other one-year cookies ([battle-net-library-sync.md](battle-net-library-sync.md#renewal-works-and-what-it-needs)). |

### Can an extension call these endpoints?

- `/api/sync` is mounted behind `auth.AuthMiddleware`, which accepts a Bearer API key as well as
  the session cookie ([`internal/api/router.go`](../../internal/api/router.go), the `syncGroup`)
  **[code]**.
- A **read** key may only use non-mutating methods, so it cannot `PUT` a connection. A **write**
  key has full access ([`internal/auth/scope.go`](../../internal/auth/scope.go)) **[code]**. No
  narrower scope exists, so today the extension would have to hold a full-access key.
- The MCP tools have `sync_disconnect` but no connect tool
  ([`internal/mcptools/sync.go`](../../internal/mcptools/sync.go)). nexctl has
  `nexctl sync connect <storefront>` with one flag per field **[code]**. The extension would call
  REST directly, like nexctl.
- Each `PUT` verifies the sign-in before storing it (Humble calls `sessions/whoami`, GOG and Epic
  redeem the code, PSN exchanges the NPSSO), so a stale capture fails loudly at capture time
  **[code]** ([docs/sync.md](../sync.md#storefront-adapters)).
- CORS: `CORS_ORIGINS` is optional. Only `/api/mcp` checks the `Origin` header
  (`go doc ./internal/api`) **[code]**. As long as the requests come from the extension's
  background script (see [Q3](#q3-talking-to-a-self-hosted-server)), no server CORS change is
  needed.

## Per-storefront feasibility

| Storefront | What Nexorious needs | How the extension would capture it | Confidence |
|---|---|---|---|
| **Battle.net** | `BA-tassadar` + `cl`/`BA-tassadar-cl` (+ `opt` and the other one-year `.battle.net` cookies) | `cookies.getAll({domain: "battle.net", storeId})` after the user signs in on `account.battle.net`. The cookies API ignores path and HttpOnly, so the `/login` cookies a page's `Cookie` header lacks are included. Session-only `cl` is there only while the browser session that set it is alive. | **High** for capture [doc][code]; whether the captured jar lasts is the open question in the Battle.net research |
| **Humble Bundle** | `ory_session_<id>=<value>` | `cookies.getAll({domain: "humblebundle.com"})`, keep the one whose name starts with `ory_session_`. | **High** [doc][inferred] |
| **PSN** | 64-char NPSSO | Open `ca.account.sony.com/api/v1/ssocookie` in a tab and read the JSON body with a content script (or `scripting.executeScript`). Or read the `npsso` cookie on `ca.account.sony.com` directly, if that is where it lives [unverified]. | **High** for the JSON page [reported]; cookie variant [unverified] |
| **Epic** | `authorizationCode` | Open legendary's `id/api/redirect` URL in a tab once the user is signed in and read `authorizationCode` from the JSON body. Post it at once: it is one-time and short-lived [unverified]. | **High** [reported] |
| **GOG** | `code` from `embed.gog.com/on_login_success?origin=client&code=…` | Open the login URL in a tab and watch `tabs.onUpdated` for the landing URL (host permission on `embed.gog.com` is enough to see the tab's URL). Send the URL as is: the server already parses it. | **High** [doc][code] |
| **Amazon** | landing URL with `openid.oa2.authorization_code` + `attempt_id` | Call `POST …/amazon-games/connection/login` with the API key, open the returned URL, watch for `www.amazon.com/?…openid.oa2.authorization_code=…` (nile's `openid.return_to` is fixed to `https://www.amazon.com` [code]), then `PUT` URL + attempt id. | **High** [code] |
| **Steam** | SteamID64 + Web API key | Scrape the key from `steamcommunity.com/dev/apikey` with a content script. The user must already have registered one: the form asks for a domain and acceptance of Valve's terms. The SteamID could come from the `steamLoginSecure` cookie, reported to start with it [unverified]. | **Low value, fragile** (page scraping); ToS concern (see [Q7](#q7-risks)) |

Sources for the table:

- Cookie behaviour: [Q1](#q1-cookie-access).
- PSN: psn-api's README: "visit https://ca.account.sony.com/api/v1/ssocookie. You will see a
  JSON response … `{ "npsso": "<64 character token>" }`" **[reported]**
  ([psn-api README:51-57](https://github.com/achievements-app/psn-api/blob/1e9d9a806fcd884a4ddee8086bfe92594611da9f/README.md)).
- Epic: legendary's README: after logging in "you should be presented with a JSON response that
  contains a code ("authorizationCode")" **[reported]**
  ([legendary README:145](https://github.com/derrod/legendary/blob/1abf1ed70d294dd4044d8582c1c8c385e1b97f7f/README.md)).
- Amazon: [nile authorization.py:53-71](https://github.com/imLinguin/nile/blob/5647d1532551895afc3c1ed85892e80d97abac70/nile/api/authorization.py#L53-L71)
  **[code]**.
- Tab URLs and script injection with host permissions:
  [MDN host_permissions](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/host_permissions)
  **[doc]**.

A **bookmarklet** cannot do the cookie storefronts: HttpOnly means "inaccessible to client-side
scripts" ([MDN cookies.Cookie](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/cookies/Cookie))
**[doc]**. For the JSON-page storefronts (PSN, Epic) a bookmarklet could read the page. It would
then have to POST cross-origin to Nexorious from Sony's or Epic's page, which needs the
Nexorious origin in CORS and depends on the page's CSP allowing it [unverified]. It is not a
general substitute.

## Q1. Cookie access

- **Permissions.** The `cookies` API permission plus host permissions: "The extension can get,
  set, or remove any cookies that can be read, written, or deleted by a URL matching the host
  permissions". A `*://*.example.com/*` pattern can read secure and non-secure cookies at any
  path **[doc]** ([MDN cookies](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/cookies)).
  The `cookies` permission itself is granted silently in Firefox
  ([MDN optional_permissions](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/optional_permissions))
  **[doc]**.
- **HttpOnly cookies are readable.** MDN documents a `cookie.httpOnly` flag on returned cookies
  but no filter that hides them. In Firefox's implementation, the only access check on a cookie
  is `extension.allowedOrigins.matchesCookie(cookie)`, and `httpOnly: cookie.isHttpOnly` is just
  copied into the result **[code]**
  ([ext-cookies.js:135, 497](https://github.com/mozilla-firefox/firefox/blob/2f8f6d6d07a34d913219438a0411ca78af626d6a/toolkit/components/extensions/parent/ext-cookies.js#L135)).
  The same holds in Chrome, whose docs describe `httpOnly` as a field of the returned cookie
  ([Chrome cookies](https://developer.chrome.com/docs/extensions/reference/api/cookies)) **[doc]**.
  A Firefox-listed extension already does this for a storefront: CSFloat Market Checker
  ([AMO](https://addons.mozilla.org/en-CA/firefox/addon/csgofloat/)) reads Steam's
  `steamLoginSecure` cookie through the cookies API (merged 2026-11-29)
  ([csfloat/extension#425](https://github.com/csfloat/extension/pull/425)) **[reported]**.
- **MV2 vs MV3.** The cookies API is the same in both. What differs is how host permissions are
  granted (Q3) **[doc]**.
- **Total Cookie Protection (dynamic partitioning).** It is the default from Firefox 103.
  `get`/`getAll` "work with cookies in unpartitioned storage" by default. Partitioned cookies
  need `partitionKey.topLevelSite`, and `partitionKey: {}` returns both **[doc]**
  ([MDN cookies](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/cookies),
  [getAll](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/cookies/getAll)).
  Partitioning applies to *embedded* (third-party) contexts
  ([MDN State Partitioning](https://developer.mozilla.org/en-US/docs/Web/Privacy/Guides/State_Partitioning))
  **[doc]**. All the sign-ins above are set during top-level navigation on the storefront's own
  site, so they should be unpartitioned and visible to a plain `getAll` **[inferred]**. Passing
  `partitionKey: {}` costs nothing and covers the exceptions.
- **First-party isolation** (`privacy.firstparty.isolate`, on in Tor Browser) takes precedence
  over dynamic partitioning. When it is on, every call must pass `firstPartyDomain` or it
  fails. `firstPartyDomain: null` matches any **[doc]**.
- **Private browsing.** Extensions do not run in private windows unless the user allows it per
  extension ([MDN incognito](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/incognito))
  **[doc]**. Without that, asking for the private store throws "Extension disallowed access to
  the private cookies storeId." **[code]**
  ([ext-cookies.js:311-318](https://github.com/mozilla-firefox/firefox/blob/2f8f6d6d07a34d913219438a0411ca78af626d6a/toolkit/components/extensions/parent/ext-cookies.js#L311-L318)).
  AMO policy also says "Data from private browsing sessions must not be stored"
  ([Add-on Policies](https://extensionworkshop.com/documentation/publish/add-on-policies/))
  **[doc]**. Sending a private-window cookie to Nexorious, which stores it, would be on the
  wrong side of that. The extension should refuse private stores **[inferred]**. (The Battle.net
  tests used a private window; a real user signs in in a normal one.)
- **Multi-Account Containers.** A cookie in a container carries `storeId:
  "firefox-container-<n>"`. Without a `storeId`, calls use the caller's own store, which is the
  default store for a background script **[code]**
  ([ext-cookies.js:146-154, 293-310](https://github.com/mozilla-firefox/firefox/blob/2f8f6d6d07a34d913219438a0411ca78af626d6a/toolkit/components/extensions/parent/ext-cookies.js#L146-L154)).
  `getAllCookieStores()` lists only stores that have an open tab
  ([ext-cookies.js:780-798](https://github.com/mozilla-firefox/firefox/blob/2f8f6d6d07a34d913219438a0411ca78af626d6a/toolkit/components/extensions/parent/ext-cookies.js#L780-L798))
  **[code]**. The robust choice is to capture from the active tab: use the storefront tab's
  `cookieStoreId` as `storeId`, so a user signed in only in a "Gaming" container still works
  **[inferred]**.
- **Firefox for Android.** The cookies API (since 48), `storage.local`, `alarms` and
  `permissions.request` (since 120) are supported. Containers are not
  ([MDN browser-compat-data](https://github.com/mdn/browser-compat-data/tree/main/webextensions/api))
  **[doc]**.

## Q2. Non-cookie sign-ins

Covered in the [per-storefront table](#per-storefront-feasibility). The patterns, from cleanest to
most fragile:

1. **Cookie read** (Battle.net, Humble): one API call. It breaks only if the storefront renames
   the cookie.
2. **Landing-URL watch** (GOG, Amazon): `tabs.onUpdated` with host permission on the landing
   host. These flows exist precisely to hand a code to a desktop app, so they are stable. Heroic
   and legendary-style tools have used them for years **[inferred]**. `webRequest` is not needed;
   the tab URL is enough.
3. **JSON page read** (Epic; PSN turned out to be a cookie): open a tab and read the JSON.
   Stable as long as the endpoint returns JSON. Firefox's JSON viewer refuses scripts, so Firefox
   reads the response body instead; Chrome reads the page's `<pre>`
   ([Prototype results](#prototype-results)) **[tested]**.
4. **DOM scraping** (Steam API key): breaks whenever Valve changes the page. Not worth it for a
   value pasted once.

Whether a background-script `fetch` of the PSN or Epic JSON URL would carry the site's cookies is
**[unverified]**: it depends on how Firefox treats requests from `moz-extension://` under Total
Cookie Protection. Opening a real tab avoids the question. It also shows the user what is
happening, and if they are signed out they land on the storefront's own login page.

## Q3. Talking to a self-hosted server

The design chosen after the prototype has the extension talk only to the Nexorious *page*,
through a content script, and never to the API (see the [summary](#summary-and-recommendation)).
The points on runtime host permission and plain HTTP below still apply; those on CORS and storing
an API key apply only to the API-client design that was not chosen.

- **Runtime host permission for a user-entered origin.** In MV3 the manifest declares
  `"optional_host_permissions": ["*://*/*"]` (Firefox 128+; earlier Firefox accepted hosts in
  `optional_permissions`). The options page calls
  `browser.permissions.request({origins: ["https://nexorious.example/*"]})`, which may only run
  "inside the handler for a user action" **[doc]**
  ([optional_permissions](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/optional_permissions),
  [permissions.request](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/permissions/request)).
  Karakeep's extension does this, with `"optional_host_permissions": ["<all_urls>"]` **[code]**
  ([manifest.json](https://github.com/karakeep-app/karakeep/blob/27bf814dad41e572550b4d0deb9aaaab37f6d0d6/apps/browser-extension/manifest.json)).
- **Fixed storefront permissions.** From Firefox 127, MV3 `host_permissions` are shown in the
  install prompt. Earlier MV3 versions neither showed nor granted them. "If an extension update
  requests new host permissions, these are not shown to the user", and users can revoke any
  host permission at any time **[doc]**
  ([MDN host_permissions](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/host_permissions),
  [MV3 migration guide](https://extensionworkshop.com/documentation/develop/manifest-v3-migration-guide/)).
  So the extension must check `permissions.contains` before each capture, and adding a
  storefront later means a runtime request, not a manifest edit. One small project reports that
  hosts added by an update stay ungranted and simply look like being signed out, and that
  Firefox on Windows can open a popup's permission prompt behind the popup, so it asks from a
  tab instead **[reported]**
  ([universal-claimer-extension README](https://github.com/Mouchoir/universal-claimer-extension/blob/16906ea3759cacbbcbdd6e067ec98f2e882ca8e5/README.md)).
- **CORS.** Host permissions grant "XMLHttpRequest and fetch access to those origins without
  cross-origin restrictions, but not for requests from content scripts". Since Firefox 101 in
  MV3, "content scripts are subject to the same CORS policy as the page" and "only backend
  scripts have elevated cross-domain privileges" **[doc]**
  ([host_permissions](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/host_permissions),
  [Content scripts](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/Content_scripts)).
  So every call to Nexorious goes from the background (event page) script. Content scripts only
  pass captured values to it with `runtime.sendMessage`, and never hold the API key.
- **Plain HTTP.** AMO policy: "Add-ons must use encryption when transporting data remotely"
  **[doc]** ([Add-on Policies](https://extensionworkshop.com/documentation/publish/add-on-policies/)).
  Many self-hosted instances are reached over plain HTTP on a LAN. The extension should require
  `https://`, with exceptions only for loopback, and make the user explicitly accept a LAN
  `http://` address, if at all [inferred]. Cookie Broker refuses plain HTTP except to loopback,
  RFC 1918 and tailnet ranges **[reported]**
  ([README](https://github.com/312-dev/cookie-broker/blob/7d81a65a41d5b71907d1c610c396735fbff7763a/README.md)).
  Whether that exception passes AMO review is **[unverified]**.
- **Storing the API key.**
  - `storage.local` persists on the machine. MDN says nothing about encryption, so assume
    plaintext in the profile **[doc]**
    ([storage.local](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/local)).
  - `storage.session` (Firefox 115+) is "stored in memory … and not persisted to disk", cleared
    when the browser stops, and not exposed to content scripts by default **[doc]**
    ([storage.session](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/storage/session)).
  - Trade-off: a key in `storage.session` means re-entering it after every browser restart,
    which defeats the point for a once-every-few-weeks capture. A key in `storage.local` is
    exposed to anything that reads the Firefox profile (malware, backups). That is the same
    exposure as the storefront cookies already sitting in the profile's cookie database, plus
    the key itself **[inferred]**. The real mitigation is on the server: a key that can only set
    Connections, has an expiry, and is revocable from the Profile page.
- **Pairing instead of typing a key.** Universal Claimer pairs from its own web page with a
  one-time code **[reported]**. Nexorious could do the same: the SPA mints a scoped key for the
  extension after a click, the way `nexctl account login` mints one **[inferred]**. Cookie
  Broker has the server publish a "profile" that lists the sites it needs, and asks for each
  host by name **[reported]**.

## Q4. Distribution

- **Signing.** Release and Beta Firefox install only signed add-ons. ESR, Developer Edition and
  Nightly can turn off `xpinstall.signatures.required`. "Regardless of distribution method, all
  add-ons undergo automated validation before they are signed", and all add-ons "are subject to
  be manually reviewed at any time after submission" **[doc]**
  ([Signing and distribution](https://extensionworkshop.com/documentation/publish/signing-and-distribution-overview/)).
- **Listed vs unlisted.** Both are signed by AMO. Unlisted ("self-distributed") add-ons are not
  shown on AMO and are hosted and updated by the developer (an `update_url` in the manifest).
  The policies apply to "Listed and Self-distributed Add-ons" alike **[doc]**
  ([Add-on Policies](https://extensionworkshop.com/documentation/publish/add-on-policies/)).
  Unlisted mostly saves the listing work and pre-publication human review; it does not exempt
  the add-on from policy. That listed submissions of an add-on with `cookies` permission and
  authentication data go to manual review before publication is likely but **[unverified]**.
- **Data consent.** Since 2025-11-03 every *new* add-on must declare
  `browser_specific_settings.gecko.data_collection_permissions` and use Firefox's built-in
  consent prompt (Firefox 140+, Android 142+). The category `authenticationInfo` ("passwords,
  usernames, … registration info for account-based services") is "not eligible for implicit
  consent" **[doc]**
  ([Firefox built-in data consent](https://extensionworkshop.com/documentation/develop/firefox-builtin-data-consent/)).
  Data counts as transmitted when it is "handled outside the add-on or the local browser"
  **[doc]**. A server the user runs is outside the browser, so the extension would declare
  `authenticationInfo` as required and the user would accept it at install **[inferred]**. The
  policy's other rules also bite: "limit data transmission to what is necessary", give the user
  "a clear way to control the add-on's data transmission", and cookies are named in the
  personal-data definition **[doc]**.
- **Source code.** Minified or bundled code is allowed, but the source must be uploaded with
  build instructions that reproduce the package exactly, using open-source tools that run
  locally **[doc]**
  ([Source code submission](https://extensionworkshop.com/documentation/publish/source-code-submission/)).
  Shipping plain, unbundled JavaScript avoids this entirely. That is realistic for an add-on
  this small, and it makes the code easier for users to read before trusting it [inferred].
  Remote code is forbidden: "Add-ons must be self-contained and not load remote code" **[doc]**.
  Per-storefront capture logic therefore ships in the add-on and changes only with a new signed
  version.
- **Firefox for Android.** The needed APIs exist on Android (Q1). Whether a self-distributed
  (unlisted) XPI installs on release Firefox for Android is **[unverified]**: in practice
  Android users install from AMO, which argues for a listing if Android matters.
- **Chrome port.** The extra work is moderate:
  - Chrome MV3 uses a service worker, while Firefox MV3 uses event pages and has no
    `background.service_worker` **[doc]**
    ([MDN browser-compat-data: background](https://github.com/mdn/browser-compat-data/blob/main/webextensions/manifest/background.json)).
    One manifest can list both, as Karakeep does **[code]**.
  - The `browser.*` namespace becomes `chrome.*` (or a polyfill).
  - Store ids differ: Firefox uses `firefox-default` and `firefox-container-<n>`, Chrome its own
    ids, and Chrome has no containers.
  - Chrome supports `partitionKey` from Chrome 119 **[doc]**
    ([Chrome cookies](https://developer.chrome.com/docs/extensions/reference/api/cookies)).
  - Chrome grants manifest host permissions at install.
  - The Chrome Web Store's Limited Use policy requires a published statement of compliance
    **[doc]** ([Limited Use](https://developer.chrome.com/docs/webstore/program-policies/limited-use)).
    A cookie exporter with this shape was famously removed from it as malware (below).

## Q5. Ongoing refresh

- **Mechanics.** `cookies.onChanged` fires on every change to a cookie the extension may see (and
  to private ones only if private access was granted) **[code]**
  ([ext-cookies.js:603-606](https://github.com/mozilla-firefox/firefox/blob/2f8f6d6d07a34d913219438a0411ca78af626d6a/toolkit/components/extensions/parent/ext-cookies.js#L603-L606)).
  `alarms` can add a heartbeat. Alarms do not survive a browser restart unless
  `persistAcrossSessions` is set, and Chrome fires them at most every 30 seconds. MDN gives no
  Firefox minimum **[doc]**
  ([alarms.create](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/alarms/create)).
  An MV3 event page is woken by both events, so no persistent background is needed **[doc]**.
- **What it solves.** Reconnecting becomes "sign in on the storefront in Firefox". When a Humble
  or PSN session reaches its fixed age (90 days, about 2 months), or a Battle.net session dies,
  the next sign-in in the browser changes the cookie, and the extension pushes it to Nexorious
  without the user touching DevTools. With a credentials-error notice already in Nexorious, that
  is most of the pain of the cookie storefronts **[inferred]**. Cookie Broker is built on exactly
  this split: "The extension seeds. The receiver keeps." **[reported]**
  ([README](https://github.com/312-dev/cookie-broker/blob/7d81a65a41d5b71907d1c610c396735fbff7763a/README.md)).
- **What it does not solve.**
  - The browser is closed, asleep or on another machine most of the time. An idle-timeout
    session (Battle.net's dies in under 2 hours unused) still needs the server-side keep-alive
    described in
    [battle-net-library-sync.md](battle-net-library-sync.md#would-a-keep-alive-job-help-other-storefronts).
  - Battle.net's renewal never re-sets `BA-tassadar` or `cl`, so `onChanged` would not even fire
    on a renewal; the extension sees a change only on a new sign-in. That the server keeps
    renewing from a copied jar after the browser has dropped `cl` is shown
    ([tests](battle-net-library-sync.md#renewal-works-and-what-it-needs)); how long it lasts is
    not.
  - A fixed-age session (PSN, Humble) cannot be extended by anyone. The extension only makes
    the re-paste automatic.
  - Pushing on every change would hit the `PUT` endpoints often. Each one verifies against the
    storefront, and a re-connect may reset Connection state. The extension should push only when
    the value of a cookie Nexorious needs actually changed, or the server should offer an
    endpoint that only replaces the stored sign-in **[inferred]**.
  - Auto-push means the user's browser sends cookies without a click. That is a stronger consent
    question under AMO's "clear way to control" rule than a button press **[inferred]**.

## Q6. Prior art

| Project | What it sends, where | Server URL / auth | Permissions pattern | Notes |
|---|---|---|---|---|
| [Cookie Broker](https://github.com/312-dev/cookie-broker) | Site cookie jars to a self-hosted receiver, on change + 15-minute heartbeat | App address typed in; a token per app in `storage.local` | Chrome MV3; hosts requested at runtime from a server-published profile; refuses plain HTTP off-LAN | Small project (2026). Calls itself "structurally, an infostealer" and refuses to be listed in a store: "load unpacked, always" **[reported]** |
| [Universal Claimer exporter](https://github.com/Mouchoir/universal-claimer-extension) | Session cookies (Epic, Amazon, Twitch, Microsoft) to a self-hosted instance, or clipboard | Pairing from the instance's page with a one-time code | Firefox + Chrome MV3; fixed storefront hosts + runtime permission for the instance; plain unbundled source; CI-only releases | Small project (2026); store listings pending at the commit read **[reported]** |
| [CSFloat Market Checker](https://addons.mozilla.org/en-CA/firefox/addon/csgofloat/) | Reads Steam's HttpOnly `steamLoginSecure` cookie for its own Steam calls | n/a | `cookies` permission added in an update; the PR notes no warning on update | Listed on AMO and Chrome Web Store **[reported]** ([#425](https://github.com/csfloat/extension/pull/425)) |
| [Karakeep](https://github.com/karakeep-app/karakeep/tree/27bf814dad41e572550b4d0deb9aaaab37f6d0d6/apps/browser-extension) | Bookmarks to a self-hosted server | Server URL + API key in options | MV3, `optional_host_permissions: ["<all_urls>"]`, both `service_worker` and `scripts` backgrounds | Large, listed project; no cookies **[code]** |
| [linkding extension](https://github.com/sissbruecker/linkding-extension/blob/d0221d9c5271245217d06e76c49b86a70b0fedb9/manifest.json) | Bookmarks to a self-hosted server | Server URL + API token | MV2 with blanket `http://*/*`, `https://*/*` | Shows the older, broad-permission pattern **[code]** |
| "Get cookies.txt" (Chrome) | Exported cookies; later versions also sent them to a third party | n/a | broad | Removed from the Chrome Web Store as malware in March 2023. youtube-dl and Home Assistant removed their links to it ([youtube-dl#31465](https://github.com/ytdl-org/youtube-dl/issues/31465), [home-assistant/core#89499](https://github.com/home-assistant/core/issues/89499)) **[reported]** |

- **Game storefronts specifically.** Several small 2026 projects read libraries from the user's
  logged-in storefront tabs inside the extension itself, rather than exporting the session
  (search results include
  [gaming-library-helper-extension](https://github.com/NikosHope/gaming-library-helper-extension)
  and [game-list-browser-extension](https://github.com/SojusanApps/game-list-browser-extension))
  **[reported]**. They are the other design: the extension does the sync, so no credential
  leaves the browser, but a sync runs only while the browser is open. I found no extension that
  exports storefront sessions to a library tracker and has been listed on AMO for long, and no
  public record of one being rejected or pulled from AMO **[unverified]**. Absence of a record is
  not evidence that one would pass.
- Playnite, GOG Galaxy plugins and Heroic avoid the question by embedding a browser in a
  desktop app ([battle-net-library-sync.md](battle-net-library-sync.md#embedded-browser-clients-desktop-or-mobile)).
  A server cannot do that; the extension is the server-shaped equivalent.

Common patterns worth copying:

- the server URL entered once, with host permission requested for exactly that origin;
- a credential minted by and revocable on the server;
- storefront hosts declared in the manifest;
- captures triggered by the user;
- plain, unbundled source, released from CI from a tagged commit.

## Q7. Risks

- **Storefront terms.**
  - Steam: "You agree to keep your Steam Web API key confidential, and not to share it with any
    third party … This license is personal to you" **[doc]**
    ([Steam Web API Terms](https://steamcommunity.com/dev/apiterms)). A self-hosted Nexorious run
    by the key's owner is arguably not a third party. A Nexorious instance run by someone else
    for the user is **[inferred]**. The extension changes nothing here: the key goes to the same
    server it goes to today.
  - Blizzard: the EULA forbids unauthorized "data mining" software and "unauthorized
    connections" ([battle-net-library-sync.md, Q5](battle-net-library-sync.md#q5-risks))
    **[doc]**. The extension only moves a cookie the user already has; what the server does with
    it is the risk.
  - PSN, Epic, GOG, Humble, Amazon: their terms were not read for this note **[unverified]**. The
    extension does not add automated access beyond what Nexorious already does with pasted
    values. It removes a manual copy, it does not add a new kind of request.
- **One add-on holding many sessions.**
  - The extension holds host permissions for every storefront plus a key to the user's
    Nexorious, which in turn stores every sign-in. A malicious update, through a compromised
    publisher account, would be an ideal infostealer. This has happened: in December 2024 a
    phished Chrome Web Store account pushed a data-stealing update of the Cyberhaven extension
    **[reported]**
    ([RH-ISAC](https://rhisac.org/threat-intelligence/cyberhaven-extension-compromise-part-of-broader-campaign-affecting-multiple-chrome-extensions/)).
  - Mitigations:
    - publish from CI only, with AMO API credentials kept as CI secrets and 2FA on the AMO
      account;
    - no bundling, so reviewers and users can read what runs;
    - the minimum host list;
    - capture on click rather than background push;
    - never keep captured cookies in extension storage: read, send, forget **[inferred]**.
- **The API key.** Today it would have to be a **write** key, which can change and delete
  everything in the user's account (`internal/auth/scope.go`). A scope that may only `PUT`
  Connections limits a stolen key to what the stolen cookies already give **[inferred]**.
- **Nexorious becomes a bigger target.** Nothing new: Connections are already stored encrypted
  with `DB_ENCRYPTION_KEY`. But a smoother path means more users connect more storefronts, so
  more sessions sit in one database **[inferred]**.
- **Container and profile mix-ups.** Capturing from the default store when the user is signed in
  only in a container sends a stale or wrong account's cookies. Capturing from the active
  storefront tab's store avoids it **[inferred]**.

## What it would cost

Rough sizes, from the components alone, written before the prototype for the API-client design.
With the page bridge, the API-key scope and the pairing-by-key rows fall away; the SPA side is a
small message protocol and a button per Connection card instead **[inferred]**:

| Piece | Size | Notes |
|---|---|---|
| Extension core: options page (server URL, pairing/key, permission request), popup with per-storefront "Send sign-in", background script calling REST | small | Plain JS, no bundler (avoids source submission) |
| Capture modules: cookie read (Battle.net, Humble), JSON page (PSN, Epic), URL watch (GOG, Amazon) | small each | Three code paths cover six storefronts; skip Steam |
| Server: a Connection-only API-key scope, and a pairing flow in the SPA to mint it | small–medium | Touches `internal/auth/scope.go`, the key-creation handler and the Profile page |
| Server: a Battle.net Connection that accepts a cookie jar | part of the Battle.net work | Needed whether or not the extension exists |
| Release: AMO API credentials, `web-ext lint`/`sign` in CI, version tagging, self-hosted `update_url` (unlisted) or listing page and privacy text (listed) | medium, once | Plus `data_collection_permissions` with `authenticationInfo` |
| Upkeep | ongoing | Storefront flow changes need a new signed version (no remote code); AMO policy changes; a Chrome port roughly doubles the release work |

## Still open

- **Private windows.** AMO's policy says "Data from private browsing sessions must not be stored"
  ([Q1](#q1-cookie-access)). The plan is to allow Handoffs from private windows anyway, gated by
  the browser's own per-add-on opt-in: the helper stores no sign-in, and a Pairing made in a
  private window is kept in memory only. Whether AMO's review reads the rule the same way is
  open; the fallback is to refuse private windows on Firefox.
- **Store review in practice**: does a listed add-on that hands `authenticationInfo` to a page of
  a user-configured server pass AMO and the Chrome Web Store? Does an `http://` instance on a LAN
  survive review against AMO's "must use encryption" rule, when the extension itself sends
  nothing over the network? Only a real submission answers this.
- **Sony's sign-in**: why the first sign-in in the extension's tab ended without a session, and
  whether that recurs.
- **Battle.net lifetime**, from the Battle.net research: if the copied jar dies within hours
  without a keep-alive, the extension only helps if the server keep-alive exists too.
- **Firefox containers** and **Firefox for Android** were not tried.
- **Does Sony issue a new NPSSO** when the browser session refreshes? If so, a later handoff
  would get a fresh 2-month window without a new sign-in.
