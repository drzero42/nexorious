# Nexorious Browser helper

The Nexorious add-on for Firefox (desktop and Android) and Chrome that hands a storefront sign-in,
or for Battle.net the list of the account's games, from the browser to Nexorious. The terms **Browser helper**, **Handoff** and **Pairing** are in
[`GLOSSARY.md`](../GLOSSARY.md); why the helper talks only to the page is in
[ADR 0015](../docs/adr/0015-the-browser-helper-talks-only-to-the-page.md).

The sources are plain JavaScript with JSDoc types, and there is no bundler: the files the browser
runs are the files in `src/`.

| Path | What it holds |
|---|---|
| `src/` | The sources, shared by both browsers. They are classic scripts that share one global scope, as the browser loads them. |
| `src/browser-api.js` | `api`, the browser's extension API (`browser` in Firefox, `chrome` in Chrome). Every other source uses it. |
| `src/protocol.js` | The Handoff protocol between the Nexorious page and the helper, defined once; the content script and the background both load it. |
| `src/storefronts.js` | The Storefront rules: what a Handoff opens for each Storefront and how it finds the sign-in, or reads Battle.net's lists of games. The helper announces the Storefronts that have one. |
| `src/handoff.js` | The Handoff: the approval window, the Storefront tab and the waiting, one Handoff at a time. |
| `src/approval.html` | The approval window, where the user allows or cancels one Handoff. Firefox for Android has no windows, so there it opens as a tab. |
| `src/tokens.css` | The SPA's theme tokens the pages use, light and dark, copied from `ui/frontend/src/styles/globals.css`; `test/tokens.test.mjs` fails when a value differs. |
| `src/page.css` | The look the popup, the options page and the approval window share, on those tokens. |
| `src/icons/` | The Nexorious icon: the SVG Firefox uses and the PNGs Chrome uses. |
| `src/_locales/` | The `en` and `es` message catalogs; both must have the same keys. |
| `manifests/` | One manifest per browser. Firefox runs the background as an event page, Chrome as a service worker (`src/service-worker.js`) that loads the same scripts. |
| `test/` | Unit tests (`node:test`), with a fake browser API (`fake-browser.mjs`) and a loader that runs sources against it (`load-scripts.mjs`). |

## Build

From `extension/`:

```bash
npm ci
npm run build
```

This writes `dist/firefox/` and `dist/chrome/`: the files from `src/` plus that browser's manifest,
with the version from `package.json`. `dist/` is not committed.

## Load a build

- **Firefox:** open `about:debugging#/runtime/this-firefox`, click **Load Temporary Add-on…** and
  pick `dist/firefox/manifest.json`. A temporary add-on is removed when Firefox closes. Firefox
  140 or later is required.
- **Chrome:** open `chrome://extensions`, turn on **Developer mode**, click **Load unpacked** and
  pick the `dist/chrome/` directory. Chrome 120 or later is required.
- **Firefox for Android:** turn on USB debugging on the phone and **Remote debugging via USB** in
  Firefox's settings, connect it, find its id with `adb devices`, then from `extension/` run
  `npx web-ext run --target=firefox-android --android-device=<id> --firefox-apk=org.mozilla.firefox --source-dir=dist/firefox`.
  Firefox for Android 142 or later is required.

After a rebuild, reload the add-on from the same page.

## Pair a Nexorious

Open your Nexorious, click the helper's toolbar button and choose **Use this Nexorious**, then
allow the browser's permission prompt. Firefox for Android opens the popup as a tab of its own, so
the popup reads the tab it was opened from (its opener, or else the tab used last before it); when
it finds no Nexorious there, pair by address on the options page. The helper recognises Nexorious by
`<meta name="application-name" content="Nexorious">` in the page. The options page lists the
Pairings, removes them, and pairs a typed `http://` or `https://` address.

A Pairing is an exact origin (scheme, host and port). An `https://` origin may be paired on any
host; an `http://` origin only when its host, as typed and never resolved, is local or private:

- `localhost`, or a name ending in `.localhost`;
- an IPv4 address in 127.0.0.0/8, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 or 169.254.0.0/16;
- the IPv6 address `::1`, or one in fc00::/7 or fe80::/10;
- a name ending in `.local`, `.home.arpa` or `.internal`.

The popup and the options page refuse any other `http://` origin before the browser asks for
permission, and the background refuses it too: a stored Pairing that fails the rule (one from an
earlier version) answers no Handoff, but the options page still lists it so it can be removed.

## Run a Handoff

A paired Nexorious page asks for a Handoff over `window.postMessage` (`src/protocol.js`). The
helper asks the user in its approval window, and the first Handoff for a Storefront also asks the
browser for that Storefront's host permission. It then opens the Storefront in a new tab (in
Firefox, in the requesting tab's container), waits until the Storefront's rule finds what it hands over,
closes the tab and hands the value to the page. A rule can also answer that the Storefront gave it
nothing it can hand over, which ends the Handoff as failed. Closing the approval window declines, and closing
the Storefront tab cancels. Firefox for Android has no windows: the approval opens as a tab,
closing that tab declines, and tabs there have no container.

Some sign-ins are only in the body of a JSON page (Epic Games Store's `authorizationCode`). Chrome
shows the page as text, which the rule reads with `scripting.executeScript`. Firefox's JSON viewer
refuses scripts, so the Firefox build asks for `webRequest`, `webRequestBlocking` and
`webRequestFilterResponse` and reads the body as it loads, only in the Handoff's own tab, passing
the bytes through unchanged.

A Battle.net Handoff hands over no sign-in, since Nexorious may not connect to Battle.net
([ADR 0027](../docs/adr/0027-a-battle-net-sync-has-no-connection.md)). Once the tab is on
`account.battle.net`, past `/login` and loaded, the rule asks for `/api/games-and-subs` and
`/api/classic-games` from inside the page, removes every `cdKeys` there, and hands both bodies over
as one JSON object with the names the hand-over route takes (`games_and_subs`, `classic_games`). A
list that does not answer 200 with JSON fails the Handoff. It never asks for `/api/`, which names
the user's IP address. The approval window words such a Handoff as a list of games, never as a
sign-in (`handsOver` on the rule).

## Theme and icon

The pages follow the browser's light or dark setting with the SPA's token values. When a token
changes in `ui/frontend/src/styles/globals.css`, copy the new value into `src/tokens.css`;
`npm test` fails until they match.

The icon is `ui/frontend/public/logo.svg`. After the logo changes, remake the icon files from
`extension/` (`rsvg-convert` is in librsvg) and commit them:

```bash
cp ../ui/frontend/public/logo.svg src/icons/nexorious.svg
for size in 16 32 48 128; do
  rsvg-convert -w "$size" -h "$size" ../ui/frontend/public/logo.svg -o "src/icons/nexorious-$size.png"
done
```

## Checks

```bash
npm run check   # tsc --checkJs over the sources, tests and build script
npm test        # unit tests
npm run lint    # builds, then runs web-ext lint on the Firefox build; any error, warning or notice fails
```

CI runs all three when a pull request changes `extension/`. `web-ext lint` is Firefox's linter and
rejects a Chrome manifest by design, so `test/manifests.test.mjs` checks the Chrome manifest
instead.

## Release

The helper is its own release-please package (`.github/release-please-config.json`): its commits
go to a `chore(main): release browser-helper X.Y.Z` pull request, separate from Nexorious's, and
never into Nexorious's release notes. Merging that pull request bumps `package.json`, writes
`CHANGELOG.md` here and tags `browser-helper-vX.Y.Z`. The tag runs
`.github/workflows/publish-browser-helper.yaml`, which submits the version to addons.mozilla.org
and the Chrome Web Store; each store reviews it before users get it. The workflow's header lists
the credentials it needs. To retry a failed submission, run the workflow by hand on the tag.

### Before merging the release pull request

Build the release pull request's branch (`npm run build`) and load it in Firefox, in Chrome and in
Firefox for Android on a phone ([Load a build](#load-a-build)). In each browser, pair a Nexorious
and run one Handoff per Storefront, each with a real account, and check that the Storefront
connects in Nexorious (for Battle.net, that its Sync starts):

| Storefront | Firefox | Chrome | Firefox for Android |
|---|---|---|---|
| Humble Bundle | [ ] | [ ] | [ ] |
| PlayStation | [ ] | [ ] | [ ] |
| Epic Games Store | [ ] | [ ] | [ ] |
| GOG | [ ] | [ ] | [ ] |
| Amazon Games | [ ] | [ ] | [ ] |
| Nintendo eShop | [ ] | [ ] | [ ] |
| Steam (the store sign-in, on a connected Steam) | [ ] | [ ] | [ ] |
| Battle.net (signed in, and starting signed out) | [ ] | [ ] | [ ] |

Each release starts with a hand-written summary, drafted, approved and added the way Nexorious's
is ([Cutting a release](../docs/agents/releasing.md#cutting-a-release), steps 4 to 7 and 9). It
is written for someone who uses the helper: which browsers and Storefronts gain or change, and
anything they must do after the update; the PostgreSQL paragraph does not apply. It goes directly
under the version heading in `extension/CHANGELOG.md` on the release pull request's branch, and
in the pull request's description, which has no `<details>` section.
