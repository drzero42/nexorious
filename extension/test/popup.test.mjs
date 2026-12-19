// The toolbar popup, loaded against the fake browser: which page it offers to
// pair. On desktop it reads the active tab; Firefox for Android opens it as a
// tab of its own, so it reads the tab it was opened from.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser, settle } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

const NEXORIOUS = "https://nexorious.example";
const POPUP_URL = "moz-extension://helper/popup.html";

/** An element of the popup's page, with the few properties the script uses. */
class FakeElement {
  textContent = "";
  hidden = true;
  addEventListener() {}
}

/**
 * Opens the popup against a browser whose tabs the test has set up, and
 * returns which of its sections shows.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 */
async function openPopup(browser) {
  const i18n = { getMessage: (/** @type {string} */ key) => key, getUILanguage: () => "en" };
  /** @type {Map<string, FakeElement>} */
  const elements = new Map();
  const document = {
    documentElement: { lang: "" },
    querySelectorAll: () => [],
    /** @param {string} id */
    getElementById: (id) => elements.get(id) ?? elements.set(id, new FakeElement()).get(id),
  };
  loadScripts(["browser-api.js", "page.js", "pairing.js", "popup.js"], {
    browser: { ...browser, i18n },
    document,
    window: { close() {} },
    URL,
  });
  await settle();
  const shown = ["pair", "paired", "other"].filter((id) => elements.get(id)?.hidden === false);
  assert.equal(shown.length, 1, `one section shows, not ${shown.join(", ")}`);
  return shown[0];
}

/** A tab on a Nexorious page, which carries the marker. */
function nexoriousTab(/** @type {ReturnType<typeof createFakeBrowser>} */ browser, /** @type {import("./fake-browser.mjs").FakeTab} */ tab) {
  browser.tabs.list.push(tab);
  browser.scripting.pages.set(tab.id, { applicationName: "Nexorious" });
}

test("on desktop, the popup offers to pair the active tab's Nexorious", async () => {
  const browser = createFakeBrowser();
  nexoriousTab(browser, { id: 1, url: `${NEXORIOUS}/games`, active: true });

  assert.equal(await openPopup(browser), "pair");
});

test("opened as its own tab (Firefox for Android), the popup offers to pair the Nexorious tab it was opened from", async () => {
  const browser = createFakeBrowser();
  nexoriousTab(browser, { id: 1, url: `${NEXORIOUS}/games`, lastAccessed: 100 });
  browser.tabs.list.push({ id: 2, url: POPUP_URL, active: true, openerTabId: 1, lastAccessed: 200 });

  assert.equal(await openPopup(browser), "pair");
});

test("opened as its own tab with no opener, the popup reads the tab used last before it", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list.push({ id: 3, url: "https://elsewhere.example/", lastAccessed: 50 });
  nexoriousTab(browser, { id: 1, url: `${NEXORIOUS}/games`, lastAccessed: 100 });
  browser.tabs.list.push({ id: 2, url: POPUP_URL, active: true, lastAccessed: 200 });

  assert.equal(await openPopup(browser), "pair");
});

test("opened as its own tab with no other page to read, the popup says how to pair", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list.push({ id: 2, url: POPUP_URL, active: true });

  assert.equal(await openPopup(browser), "other");
});
