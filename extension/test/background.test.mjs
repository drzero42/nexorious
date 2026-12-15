import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";
import { grantAndPair, storedPairings } from "./pairings.mjs";

function loadBackground(browser = createFakeBrowser()) {
  return loadScripts(["browser-api.js", "pairing.js", "background.js"], { browser, URL });
}

/** @param {(expression: string) => unknown} evaluate */
async function privatePairings(evaluate) {
  return (await storedPairings(evaluate)).private;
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
  });
}

test("the private Pairings are forgotten when the last private window closes", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  browser.windows.list = [
    { id: 1, incognito: false },
    { id: 2, incognito: true },
    { id: 3, incognito: true },
  ];
  await grantAndPair(evaluate, "https://games.example.com", true);
  await grantAndPair(evaluate, "https://nas.home.arpa", false);

  browser.windows.list = browser.windows.list.filter(({ id }) => id !== 2);
  await Promise.all(browser.windows.onRemoved.dispatch(2));
  assert.deepEqual(await privatePairings(evaluate), ["https://games.example.com"], "a private window is still open");

  browser.windows.list = browser.windows.list.filter(({ id }) => id !== 3);
  await Promise.all(browser.windows.onRemoved.dispatch(3));
  assert.deepEqual(await privatePairings(evaluate), []);
  assert.deepEqual([...browser.permissions.granted], ["https://nas.home.arpa/*"]);
  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:https://nas.home.arpa/*"]);
});

test("on startup with no private window open, private Pairings and their hosts are forgotten", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  browser.windows.list = [{ id: 1, incognito: true }];
  await grantAndPair(evaluate, "https://games.example.com", true);

  // The browser restarted: Chrome has emptied storage.session, but the
  // registration and the host permission survived.
  browser.storage.session.clear();
  browser.windows.list = [{ id: 7, incognito: false }];
  await Promise.all(browser.runtime.onStartup.dispatch());

  assert.deepEqual(await privatePairings(evaluate), []);
  assert.equal(browser.permissions.granted.size, 0);
  assert.equal(browser.scripting.registered.size, 0);
});

test("on startup with a private window open, private Pairings are kept", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  browser.windows.list = [{ id: 1, incognito: true }];
  await grantAndPair(evaluate, "https://games.example.com", true);

  await Promise.all(browser.runtime.onStartup.dispatch());
  assert.deepEqual(await privatePairings(evaluate), ["https://games.example.com"]);
});

test("the background tells the content script whether its exact origin is paired for its tab", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000", false);
  await grantAndPair(evaluate, "https://games.example.com", true);
  /** @param {string} url @param {boolean} incognito */
  const tab = (url, incognito) => ({ url, tab: /** @type {chrome.tabs.Tab} */ ({ id: 1, incognito }) });

  assert.equal(await askPairingStatus(browser, tab("http://nas.home.arpa:8000/games", false)), true);
  assert.equal(await askPairingStatus(browser, tab("http://nas.home.arpa:9000/games", false)), false);
  assert.equal(await askPairingStatus(browser, tab("https://games.example.com/", true)), true);
  assert.equal(
    await askPairingStatus(browser, tab("https://games.example.com/", false)),
    false,
    "a private Pairing is refused in a normal tab",
  );
  assert.equal(
    await askPairingStatus(browser, { ...tab("http://nas.home.arpa:8000/", false), frameId: 3 }),
    false,
    "only the top frame speaks for the page",
  );
  assert.equal(
    await askPairingStatus(browser, { ...tab("http://nas.home.arpa:8000/", false), id: "another-extension" }),
    false,
  );
});

test("after an update emptied storage.session, the hosts only private Pairings used are given back", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  browser.windows.list = [{ id: 1, incognito: true }];
  await grantAndPair(evaluate, "https://games.example.com", true);
  await grantAndPair(evaluate, "https://nas.home.arpa", false);

  browser.storage.session.clear();
  await Promise.all(browser.runtime.onInstalled.dispatch({ reason: "update" }));

  assert.deepEqual([...browser.permissions.granted], ["https://nas.home.arpa/*"]);
  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:https://nas.home.arpa/*"]);
});
