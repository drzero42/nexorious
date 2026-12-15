import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";
import { grantAndPair, storedPairings } from "./pairings.mjs";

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
 */
function isPaired(evaluate, origin) {
  return evaluate(`isPaired(${JSON.stringify(origin)})`);
}

test("a Pairing is the exact origin: another port or scheme on the same host is not paired", async () => {
  const evaluate = loadPairing();
  await evaluate('pairOrigin("http://nas.home.arpa:8000")');

  assert.equal(await isPaired(evaluate, "http://nas.home.arpa:8000"), true);
  assert.equal(await isPaired(evaluate, "http://nas.home.arpa:9000"), false);
  assert.equal(await isPaired(evaluate, "https://nas.home.arpa:8000"), false);
  assert.equal(await isPaired(evaluate, "http://other.home.arpa:8000"), false);
});

test("pairing an origin twice keeps one Pairing", async () => {
  const evaluate = loadPairing();
  await evaluate('pairOrigin("https://games.example.com")');
  await evaluate('pairOrigin("https://games.example.com")');

  assert.deepEqual(await storedPairings(evaluate), ["https://games.example.com"]);
});

test("pairing starts the content script on the host and in the origin's open tabs, so no reload is needed", async () => {
  const browser = createFakeBrowser();
  browser.tabs.list = [
    { id: 1, url: "http://nas.home.arpa:8000/games" },
    { id: 2, url: "http://nas.home.arpa:9000/" },
    { id: 3, url: "https://example.com/" },
    { id: 4, url: "http://nas.home.arpa:8000/" },
  ];
  const evaluate = loadPairing(browser);
  await evaluate('pairOrigin("http://nas.home.arpa:8000")');

  const [script] = await browser.scripting.getRegisteredContentScripts();
  assert.deepEqual(script.matches, ["http://nas.home.arpa/*"]);
  assert.deepEqual(script.js, ["browser-api.js", "protocol.js", "content.js"]);
  assert.deepEqual(
    browser.scripting.injected,
    [1, 4].map((tabId) => ({ tabId, files: ["browser-api.js", "protocol.js", "content.js"] })),
  );

  // Pairing another port on the host reuses the registration.
  await evaluate('pairOrigin("http://nas.home.arpa:9000")');
  assert.equal(browser.scripting.registered.size, 1);
});

test("unpairing keeps the host permission while another Pairing uses the host, and gives it back once none does", async () => {
  const browser = createFakeBrowser();
  const evaluate = loadPairing(browser);
  await grantAndPair(evaluate, "http://nas.home.arpa:8000");
  await grantAndPair(evaluate, "http://nas.home.arpa:9000");
  await grantAndPair(evaluate, "https://nas.home.arpa");

  await evaluate('unpairOrigin("http://nas.home.arpa:8000")');
  assert.deepEqual(await storedPairings(evaluate), ["http://nas.home.arpa:9000", "https://nas.home.arpa"]);
  assert.deepEqual([...browser.permissions.granted].sort(), ["http://nas.home.arpa/*", "https://nas.home.arpa/*"]);
  assert.equal(browser.scripting.registered.size, 2);

  await evaluate('unpairOrigin("http://nas.home.arpa:9000")');
  assert.deepEqual(await storedPairings(evaluate), ["https://nas.home.arpa"]);
  assert.deepEqual([...browser.permissions.granted], ["https://nas.home.arpa/*"]);
  assert.deepEqual([...browser.scripting.registered.keys()], ["pairing:https://nas.home.arpa/*"]);
});

test("when the user declines the permission prompt, nothing is paired or registered", async () => {
  const browser = createFakeBrowser();
  browser.permissions.answer = false;
  const evaluate = loadPairing(browser);

  assert.equal(await evaluate('requestAndPair("https://games.example.com")'), false);
  assert.deepEqual(await storedPairings(evaluate), []);
  assert.equal(browser.scripting.registered.size, 0);
});
