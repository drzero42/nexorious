import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser, removeAllListeners, settle } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";
import { grantAndPair, storedPairings } from "./pairings.mjs";

/**
 * A fake clock for the background's timers and `Date.now`: `tick` moves the
 * time on and runs every interval once.
 */
function createClock() {
  /** @type {Map<number, () => void>} */
  const intervals = new Map();
  let nextId = 1;
  let now = Date.UTC(2026, 11, 16);
  return {
    /** @param {() => void} callback */
    setInterval(callback) {
      intervals.set(nextId, callback);
      return nextId++;
    },
    /** @param {number} id */
    clearInterval(id) {
      intervals.delete(id);
    },
    Date: { now: () => now },
    /** @param {number} [ms] */
    tick(ms = 1000) {
      now += ms;
      for (const callback of [...intervals.values()]) callback();
    },
  };
}

/**
 * @param {ReturnType<typeof createFakeBrowser>} [browser]
 * @param {ReturnType<typeof createClock>} [clock]
 */
function loadBackground(browser = createFakeBrowser(), clock = createClock()) {
  return loadScripts(["browser-api.js", "protocol.js", "pairing.js", "storefronts.js", "handoff.js", "background.js"], {
    browser,
    URL,
    setInterval: clock.setInterval,
    clearInterval: clock.clearInterval,
    Date: clock.Date,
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
  /** @param {string} url */
  const tab = (url) => ({ url, tab: /** @type {chrome.tabs.Tab} */ ({ id: 1 }) });

  assert.deepEqual(await askPairingStatus(browser, tab("http://nas.home.arpa:8000/games")), {
    storefronts: ["humble-bundle", "playstation-store", "epic-games-store", "gog", "amazon-games", "nintendo-eshop", "steam", "battle-net"],
  });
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

const NEXORIOUS = "http://nas.home.arpa:8000";

/**
 * Loads the popup's pairing code and routes its messages to the background,
 * from the popup page, as the browser does. Firefox for Android opens the
 * popup as a tab, and its messages then name that tab (`asTab`).
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {{ asTab?: boolean }} [options]
 */
function loadPopup(browser, { asTab = false } = {}) {
  browser.runtime.answerMessage = (message) =>
    new Promise((resolve) => {
      const sender = {
        id: browser.runtime.id,
        url: browser.runtime.getURL("popup.html"),
        ...(asTab ? { tab: /** @type {chrome.tabs.Tab} */ ({ id: 2 }) } : {}),
      };
      const handled = browser.runtime.onMessage.dispatch(message, sender, resolve);
      if (!handled.includes(true)) resolve(undefined);
    });
  return loadScripts(["browser-api.js", "pairing.js"], { browser, URL });
}

/**
 * A browser whose user has not answered the permission prompt yet, and which,
 * like Firefox, may not fire `permissions.onAdded`.
 */
function browserAskingLater() {
  const browser = createFakeBrowser();
  browser.permissions.answer = "later";
  browser.permissions.firesOnAdded = false;
  browser.tabs.list = [{ id: 1, url: `${NEXORIOUS}/games` }];
  return browser;
}

/**
 * Whether the origin is paired with its content script running: stored,
 * registered for its host, and injected into its open tab.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {(expression: string) => unknown} evaluate
 */
async function assertPaired(browser, evaluate) {
  assert.deepEqual(await storedPairings(evaluate), [NEXORIOUS]);
  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:http://nas.home.arpa/*"]);
  assert.deepEqual(
    browser.scripting.injected.map((injection) => injection.tabId),
    [1],
  );
}

/**
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {(expression: string) => unknown} evaluate
 */
async function assertNotPaired(browser, evaluate) {
  assert.deepEqual(await storedPairings(evaluate), []);
  assert.equal(browser.scripting.registered.size, 0);
}

test("the background pairs the origin the popup asked for once the user grants it, though the popup closed first", async () => {
  const browser = browserAskingLater();
  const clock = createClock();
  const background = loadBackground(browser, clock);
  loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  browser.permissions.answerWaiting(true, { askerGone: true });
  await settle();
  clock.tick();
  await settle();

  await assertPaired(browser, background);
});

test("the background pairs the origin after the browser stopped and restarted it while the user was being asked", async () => {
  const browser = browserAskingLater();
  loadBackground(browser);
  loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  // The browser stops the background: its listeners, timers and memory go,
  // and only what it stored stays.
  removeAllListeners(browser);
  browser.permissions.answerWaiting(true, { askerGone: true });
  await settle();
  const clock = createClock();
  const background = loadBackground(browser, clock);
  await settle();

  await assertPaired(browser, background);
});

test("a grant after the request expired pairs nothing", async () => {
  const browser = browserAskingLater();
  const clock = createClock();
  const background = loadBackground(browser, clock);
  loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  clock.tick(5 * 60 * 1000);
  await settle();
  browser.permissions.answerWaiting(true, { askerGone: true });
  clock.tick();
  await settle();

  await assertNotPaired(browser, background);
});

test("with the popup still open, a grant resolves its request once the origin is paired", async () => {
  const browser = browserAskingLater();
  const background = loadBackground(browser);
  const paired = loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  browser.permissions.answerWaiting(true);

  assert.equal(await paired, true);
  await assertPaired(browser, background);
});

test("denying the prompt pairs nothing, holds no host permission, and a later grant of the host pairs nothing", async () => {
  const browser = browserAskingLater();
  const clock = createClock();
  const background = loadBackground(browser, clock);
  const paired = loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  browser.permissions.answerWaiting(false);
  assert.equal(await paired, false);
  assert.deepEqual([...browser.permissions.granted], []);

  browser.permissions.granted.add("http://nas.home.arpa/*");
  clock.tick();
  await settle();
  await assertNotPaired(browser, background);
});

test("the popup pairs at once when the host permission is already held", async () => {
  const browser = createFakeBrowser();
  browser.permissions.granted.add("http://nas.home.arpa/*");
  browser.tabs.list = [{ id: 1, url: `${NEXORIOUS}/games` }];
  const background = loadBackground(browser);

  assert.equal(await loadPopup(browser)(`requestPairing(${JSON.stringify(NEXORIOUS)})`), true);
  await assertPaired(browser, background);
});

test("the popup opened as a tab (Firefox for Android) pairs like the toolbar's popup", async () => {
  const browser = createFakeBrowser();
  browser.permissions.granted.add("http://nas.home.arpa/*");
  browser.tabs.list = [{ id: 1, url: `${NEXORIOUS}/games` }];
  const background = loadBackground(browser);

  assert.equal(await loadPopup(browser, { asTab: true })(`requestPairing(${JSON.stringify(NEXORIOUS)})`), true);
  await assertPaired(browser, background);
});

test("only the popup may ask the background to pair an origin", async () => {
  const browser = createFakeBrowser();
  browser.permissions.granted.add("https://store.example/*");
  const background = loadBackground(browser);

  const handled = browser.runtime.onMessage.dispatch(
    { type: "pairing-requested", origin: "https://store.example" },
    { id: browser.runtime.id, url: "http://nas.home.arpa:8000/", frameId: 0, tab: /** @type {chrome.tabs.Tab} */ ({ id: 1 }) },
    () => {},
  );
  await settle();

  assert.deepEqual(handled, [false]);
  await assertNotPaired(browser, background);
});

test("the background refuses the popup's request for an http origin on a public address, though the host permission is held", async () => {
  const browser = createFakeBrowser();
  browser.permissions.granted.add("http://games.example.com/*");
  const background = loadBackground(browser);

  for (const type of ["pairing-requested", "pairing-check"]) {
    const handled = browser.runtime.onMessage.dispatch(
      { type, origin: "http://games.example.com:8000" },
      { id: browser.runtime.id, url: browser.runtime.getURL("popup.html") },
      () => {},
    );
    assert.deepEqual(handled, [false], type);
  }
  await settle();

  assert.deepEqual(await browser.storage.session.get("pendingPairing"), {});
  await assertNotPaired(browser, background);
});

test("the popup may close once the background holds its request, and the origin is still paired after the grant", async () => {
  const browser = browserAskingLater();
  const clock = createClock();
  const background = loadBackground(browser, clock);
  const requestPairing = /** @type {(origin: string, whenAsked?: () => unknown) => Promise<boolean>} */ (
    loadPopup(browser)("requestPairing")
  );
  /** @type {Record<string, unknown>[]} */
  const heldWhenClosed = [];
  requestPairing(NEXORIOUS, async () => heldWhenClosed.push(await browser.storage.session.get("pendingPairing")));
  await settle();

  assert.equal(heldWhenClosed.length, 1, "the popup is told it may close while the user is still asked");
  assert.equal(/** @type {{ origin?: string }} */ (heldWhenClosed[0].pendingPairing)?.origin, NEXORIOUS);

  browser.permissions.answerWaiting(true, { askerGone: true });
  clock.tick();
  await settle();
  await assertPaired(browser, background);
});

test("after an update clears the content script registrations, each Pairing's host is registered and its open tabs run the script again", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list = [
    { id: 1, url: "http://nas.home.arpa:8000/games" },
    { id: 2, url: "https://games.example.com/" },
  ];
  const evaluate = loadBackground(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000");
  browser.scripting.registered.clear();
  browser.scripting.injected.length = 0;

  browser.runtime.onInstalled.dispatch({ reason: "update" });
  await settle();

  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:http://nas.home.arpa/*"]);
  assert.deepEqual(browser.scripting.injected, [{ tabId: 1, files: ["browser-api.js", "protocol.js", "content.js"] }]);
});

test("after an update, a stored Pairing that the rules now refuse is not registered again", async () => {
  const browser = createFakeBrowser();
  await browser.storage.local.set({ pairings: ["http://games.example.com"] });
  loadBackground(browser);

  browser.runtime.onInstalled.dispatch({ reason: "update" });
  await settle();

  assert.equal(browser.scripting.registered.size, 0);
});

test("after an update, a Pairing whose host refuses the registration does not stop another Pairing's", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadBackground(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000");
  await grantAndPair(evaluate, "https://games.example.com");
  browser.scripting.registered.clear();
  const register = browser.scripting.registerContentScripts.bind(browser.scripting);
  browser.scripting.registerContentScripts = async (scripts) => {
    if (scripts.some(({ id }) => id === "pairing:http://nas.home.arpa/*")) throw new Error("Missing host permission");
    return register(scripts);
  };

  browser.runtime.onInstalled.dispatch({ reason: "update" });
  await settle();

  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:https://games.example.com/*"]);
});

test("after an update, two Pairings on one host share one registration, and the open tabs of both run the script again", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list = [
    { id: 1, url: "http://nas.home.arpa:8000/games" },
    { id: 2, url: "http://nas.home.arpa:9000/" },
  ];
  const evaluate = loadBackground(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000");
  await grantAndPair(evaluate, "http://nas.home.arpa:9000");
  browser.scripting.registered.clear();
  browser.scripting.injected.length = 0;

  browser.runtime.onInstalled.dispatch({ reason: "update" });
  await settle();

  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:http://nas.home.arpa/*"]);
  assert.deepEqual(browser.scripting.injected.map(({ tabId }) => tabId).sort(), [1, 2]);
});
