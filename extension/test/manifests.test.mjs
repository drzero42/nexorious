import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { loadScripts } from "./load-scripts.mjs";

/** @param {string} browser */
function readManifest(browser) {
  return JSON.parse(
    readFileSync(new URL(`../manifests/${browser}.json`, import.meta.url), "utf8"),
  );
}

// web-ext lint checks the Firefox build, but rejects a Chrome manifest by
// design, so the Chrome manifest's rules are checked here.
test("the Chrome manifest sets a minimum version and a service worker, and no Firefox-only key", () => {
  const manifest = readManifest("chrome");

  assert.equal(manifest.manifest_version, 3);
  assert.equal(manifest.minimum_chrome_version, "120");
  assert.equal(typeof manifest.background?.service_worker, "string");
  assert.ok(
    existsSync(new URL(`../src/${manifest.background.service_worker}`, import.meta.url)),
    `src/${manifest.background.service_worker} is missing`,
  );
  assert.ok(!("browser_specific_settings" in manifest), "browser_specific_settings is Firefox-only");
  assert.ok(!("scripts" in manifest.background), "background.scripts is Firefox-only");
});

test("Chrome's service worker loads the scripts Firefox's background page runs", () => {
  /** @type {string[]} */
  const imported = [];
  loadScripts([readManifest("chrome").background.service_worker], {
    /** @param {string[]} urls */
    importScripts: (...urls) => imported.push(...urls),
  });

  assert.deepEqual(imported, readManifest("firefox").background.scripts);
});

test("neither browser offers to run the helper in a private window", () => {
  for (const browser of ["firefox", "chrome"]) {
    assert.equal(readManifest(browser).incognito, "not_allowed", browser);
  }
});

test("only Firefox asks for webRequest, to read a JSON page its viewer will not let a script read", () => {
  const responseFilters = ["webRequest", "webRequestBlocking", "webRequestFilterResponse"];
  for (const permission of responseFilters) {
    assert.ok(readManifest("firefox").permissions.includes(permission), `Firefox: ${permission}`);
  }
  assert.deepEqual(
    readManifest("chrome").permissions.filter((/** @type {string} */ permission) => permission.startsWith("webRequest")),
    [],
  );
});

/**
 * The icon files a manifest names, in `icons` and `action.default_icon`.
 *
 * @param {string} browser
 * @returns {string[]}
 */
function iconFiles(browser) {
  const manifest = readManifest(browser);
  return [...Object.values(manifest.icons ?? {}), ...Object.values(manifest.action?.default_icon ?? {})];
}

test("both manifests set the Nexorious icon for the add-on and its toolbar button, and every icon file exists", () => {
  for (const browser of ["firefox", "chrome"]) {
    const manifest = readManifest(browser);
    assert.ok(Object.keys(manifest.icons ?? {}).length > 0, `${browser}: icons`);
    assert.deepEqual(manifest.action?.default_icon, manifest.icons, `${browser}: action.default_icon`);
    for (const file of iconFiles(browser)) {
      assert.ok(existsSync(new URL(`../src/${file}`, import.meta.url)), `${browser}: src/${file} is missing`);
    }
  }
});

test("Chrome gets PNG icons at 16, 32, 48 and 128, Firefox the SVG", () => {
  const chrome = readManifest("chrome").icons;
  assert.deepEqual(Object.keys(chrome), ["16", "32", "48", "128"]);
  for (const file of Object.values(chrome)) assert.match(file, /\.png$/);
  for (const file of iconFiles("firefox")) assert.match(file, /\.svg$/);
});
