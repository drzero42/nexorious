import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";
import { grantAndPair } from "./pairings.mjs";

function loadBackground(browser = createFakeBrowser()) {
  return loadScripts(["browser-api.js", "protocol.js", "pairing.js", "storefronts.js", "handoff.js", "background.js"], {
    browser,
    URL,
  });
}

/**
 * What the background answers the content script's status request from a tab.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {Partial<chrome.runtime.MessageSender>} sender
 */
function askPairingStatus(browser, sender) {
  return new Promise((resolve) => {
    const handled = browser.runtime.onMessage.dispatch(
      { type: "pairing-status" },
      { id: browser.runtime.id, frameId: 0, ...sender },
      resolve,
    );
    assert.deepEqual(handled, [true], "the listener answers asynchronously");
  }).then((status) => JSON.parse(JSON.stringify(status)));
}

test("the background tells the content script whether its exact origin is paired, and the Storefronts to announce", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000");
  /** @type {unknown[]} */ (evaluate("storefrontRules")).push({ storefront: "test-store" });
  /** @param {string} url */
  const tab = (url) => ({ url, tab: /** @type {chrome.tabs.Tab} */ ({ id: 1 }) });

  assert.deepEqual(await askPairingStatus(browser, tab("http://nas.home.arpa:8000/games")), { storefronts: ["test-store"] });
  assert.equal(await askPairingStatus(browser, tab("http://nas.home.arpa:9000/games")), null);
  assert.equal(await askPairingStatus(browser, tab("https://games.example.com/")), null);
  assert.equal(
    await askPairingStatus(browser, { ...tab("http://nas.home.arpa:8000/"), frameId: 3 }),
    null,
    "only the top frame speaks for the page",
  );
  assert.equal(
    await askPairingStatus(browser, { ...tab("http://nas.home.arpa:8000/"), id: "another-extension" }),
    null,
  );
  assert.equal(await askPairingStatus(browser, { url: "http://nas.home.arpa:8000/" }), null, "a message not from a tab");
});
