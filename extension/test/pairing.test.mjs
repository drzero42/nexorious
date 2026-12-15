import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

function loadPairing(browser = createFakeBrowser()) {
  return loadScripts(["browser-api.js", "pairing.js"], { browser, URL });
}

test("a typed URL pairs its origin, and only an http or https URL is accepted", () => {
  const evaluate = loadPairing();
  /** @param {string} text */
  const origin = (text) => evaluate(`pairingOrigin(${JSON.stringify(text)})`);

  assert.equal(origin("https://games.example.com:8443/library?x=1"), "https://games.example.com:8443");
  assert.equal(origin("  http://192.168.1.10:8000  "), "http://192.168.1.10:8000");
  assert.equal(origin("ftp://games.example.com/"), null);
  assert.equal(origin("file:///home/me/index.html"), null);
  assert.equal(origin("javascript:alert(1)"), null);
  assert.equal(origin("games.example.com"), null);
  assert.equal(origin(""), null);
});

/**
 * @param {(expression: string) => unknown} evaluate
 * @param {string} origin
 * @param {boolean} incognito
 */
function isPaired(evaluate, origin, incognito) {
  return evaluate(`isPaired(${JSON.stringify(origin)}, ${incognito})`);
}

/**
 * The stored Pairings, copied out of the scripts' realm so they compare
 * with plain objects.
 *
 * @param {(expression: string) => unknown} evaluate
 */
async function pairings(evaluate) {
  return JSON.parse(/** @type {string} */ (await evaluate("loadPairings().then(JSON.stringify)")));
}

test("a Pairing is the exact origin: another port or scheme on the same host is not paired", async () => {
  const evaluate = loadPairing();
  await evaluate('pairOrigin("http://nas.home.arpa:8000", false)');

  assert.equal(await isPaired(evaluate, "http://nas.home.arpa:8000", false), true);
  assert.equal(await isPaired(evaluate, "http://nas.home.arpa:8000", true), true);
  assert.equal(await isPaired(evaluate, "http://nas.home.arpa:9000", false), false);
  assert.equal(await isPaired(evaluate, "https://nas.home.arpa:8000", false), false);
  assert.equal(await isPaired(evaluate, "http://other.home.arpa:8000", false), false);
});

test("a Pairing made in a private window applies only in private tabs", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadPairing(browser);
  await evaluate('pairOrigin("https://games.example.com", true)');

  assert.equal(await isPaired(evaluate, "https://games.example.com", true), true);
  assert.equal(await isPaired(evaluate, "https://games.example.com", false), false);
  const { pairings: onDisk = [] } = await browser.storage.local.get("pairings");
  assert.deepEqual(onDisk, [], "a private Pairing is never stored on disk");
});

test("pairing an origin from a normal window turns its private Pairing into a normal one", async () => {
  const evaluate = loadPairing();
  await evaluate('pairOrigin("https://games.example.com", true)');
  await evaluate('pairOrigin("https://games.example.com", false)');

  assert.equal(await isPaired(evaluate, "https://games.example.com", false), true);
  assert.deepEqual(await pairings(evaluate), { normal: ["https://games.example.com"], private: [] });
});

test("pairing starts the content script on the host and in the origin's open tabs, so no reload is needed", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list = [
    { id: 1, url: "http://nas.home.arpa:8000/games", incognito: false },
    { id: 2, url: "http://nas.home.arpa:9000/", incognito: false },
    { id: 3, url: "https://example.com/", incognito: false },
    { id: 4, url: "http://nas.home.arpa:8000/", incognito: true },
  ];
  const evaluate = loadPairing(browser);
  await evaluate('pairOrigin("http://nas.home.arpa:8000", false)');

  const [script] = await browser.scripting.getRegisteredContentScripts();
  assert.deepEqual(script.matches, ["http://nas.home.arpa/*"]);
  assert.deepEqual(script.js, ["browser-api.js", "content.js"]);
  assert.deepEqual(
    browser.scripting.injected,
    [1, 4].map((tabId) => ({ tabId, files: ["browser-api.js", "content.js"] })),
  );

  // Pairing another port on the host reuses the registration.
  await evaluate('pairOrigin("http://nas.home.arpa:9000", false)');
  assert.equal(browser.scripting.registered.size, 1);
});

/**
 * Pairs an origin the way the popup does: ask for the host permission, then pair.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {(expression: string) => unknown} evaluate
 * @param {string} origin
 * @param {boolean} incognito
 */
async function grantAndPair(browser, evaluate, origin, incognito) {
  assert.ok(await browser.permissions.request({ origins: [/** @type {string} */ (evaluate(`hostPattern(${JSON.stringify(origin)})`))] }));
  await evaluate(`pairOrigin(${JSON.stringify(origin)}, ${incognito})`);
}

test("unpairing keeps the host permission while another Pairing uses the host, and gives it back once none does", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadPairing(browser);
  await grantAndPair(browser, evaluate, "http://nas.home.arpa:8000", false);
  await grantAndPair(browser, evaluate, "http://nas.home.arpa:9000", true);
  await grantAndPair(browser, evaluate, "https://nas.home.arpa", false);

  await evaluate('unpairOrigin("http://nas.home.arpa:8000", false)');
  assert.deepEqual([...browser.permissions.granted].sort(), ["http://nas.home.arpa/*", "https://nas.home.arpa/*"]);
  assert.equal(browser.scripting.registered.size, 2);

  await evaluate('unpairOrigin("http://nas.home.arpa:9000", true)');
  assert.deepEqual([...browser.permissions.granted], ["https://nas.home.arpa/*"]);
  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:https://nas.home.arpa/*"]);
});

test("Unpair in a normal tab removes the normal Pairing and leaves private ones alone; in a private tab it removes both", async () => {
  const evaluate = loadPairing();
  await evaluate('pairOrigin("https://a.example.com", false)');
  await evaluate('pairOrigin("https://b.example.com", true)');

  await evaluate('unpairOrigin("https://b.example.com", false)');
  assert.deepEqual(await pairings(evaluate), { normal: ["https://a.example.com"], private: ["https://b.example.com"] });

  await evaluate('unpairOrigin("https://a.example.com", true)');
  await evaluate('unpairOrigin("https://b.example.com", true)');
  assert.deepEqual(await pairings(evaluate), { normal: [], private: [] });
});

test("the options page removes a normal or a private Pairing", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadPairing(browser);
  await grantAndPair(browser, evaluate, "https://a.example.com", false);
  await grantAndPair(browser, evaluate, "https://b.example.com", true);

  await evaluate('removePairing("https://b.example.com", true)');
  await evaluate('removePairing("https://a.example.com", false)');
  assert.deepEqual(await pairings(evaluate), { normal: [], private: [] });
  assert.equal(browser.permissions.granted.size, 0);
  assert.equal(browser.scripting.registered.size, 0);
});
