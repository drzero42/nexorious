# Nexorious Browser helper

The Nexorious add-on for Firefox and Chrome that hands a storefront sign-in from the browser to
Nexorious. The terms **Browser helper**, **Handoff** and **Pairing** are in
[`GLOSSARY.md`](../GLOSSARY.md); why the helper talks only to the page is in
[ADR 0015](../docs/adr/0015-the-browser-helper-talks-only-to-the-page.md).

The sources are plain JavaScript with JSDoc types, and there is no bundler: the files the browser
runs are the files in `src/`.

| Path | What it holds |
|---|---|
| `src/` | The sources, shared by both browsers. They are classic scripts that share one global scope, as the browser loads them. |
| `src/browser-api.js` | `api`, the browser's extension API (`browser` in Firefox, `chrome` in Chrome). Every other source uses it. |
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

After a rebuild, reload the add-on from the same page.

## Pair a Nexorious

Open your Nexorious, click the helper's toolbar button and choose **Use this Nexorious**, then
allow the browser's permission prompt. The helper recognises Nexorious by
`<meta name="application-name" content="Nexorious">` in the page. The options page lists the
Pairings, removes them, and pairs a typed `http://` or `https://` address.

A Pairing is an exact origin (scheme, host and port). One made in a private window is kept in
memory only, works only in private windows, and is forgotten when the last private window closes.

## Private windows

Neither browser runs an add-on in private windows until you allow it:

- **Firefox:** open `about:addons`, click the helper, and set **Run in Private Windows** to
  **Allow**.
- **Chrome:** open `chrome://extensions`, click **Details** on the helper, and turn on
  **Allow in Incognito**.

## Checks

```bash
npm run check   # tsc --checkJs over the sources, tests and build script
npm test        # unit tests
npm run lint    # builds, then runs web-ext lint on the Firefox build; any error, warning or notice fails
```

CI runs all three when a pull request changes `extension/`. `web-ext lint` is Firefox's linter and
rejects a Chrome manifest by design, so `test/manifests.test.mjs` checks the Chrome manifest
instead.
