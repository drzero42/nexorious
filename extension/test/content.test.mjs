// The content script, driven from both sides: the page's window.postMessage
// and the background's port and messages.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createFakeBrowser, settle } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

const NEXORIOUS = "http://nas.home.arpa:8000";
const CONTENT_SCRIPT = ["browser-api.js", "protocol.js", "content.js"];

/**
 * A page for the content script to run in: `posted` collects what the script
 * posts to it, `listeners` holds its message listeners, and `fromPage` posts
 * a message as the page (or, with other `origin` or `source`, as something
 * else) would.
 */
function createPage() {
  /** @type {((event: { data: unknown, origin: string, source: unknown }) => void)[]} */
  const listeners = [];
  /** @type {{ data: Record<string, unknown>, targetOrigin: string }[]} */
  const posted = [];
  const window = {
    /**
     * @param {string} type
     * @param {(event: { data: unknown, origin: string, source: unknown }) => void} listener
     */
    addEventListener(type, listener) {
      if (type === "message") listeners.push(listener);
    },
    /**
     * @param {string} type
     * @param {(event: { data: unknown, origin: string, source: unknown }) => void} listener
     */
    removeEventListener(type, listener) {
      const at = listeners.indexOf(listener);
      if (type === "message" && at !== -1) listeners.splice(at, 1);
    },
    /**
     * @param {Record<string, unknown>} data
     * @param {string} targetOrigin
     */
    postMessage(data, targetOrigin) {
      posted.push({ data: structuredClone(data), targetOrigin });
    },
  };
  return {
    window,
    posted,
    listeners,
    /**
     * @param {Record<string, unknown>} data
     * @param {{ origin?: string, source?: unknown }} [from]
     */
    fromPage(data, { origin = NEXORIOUS, source = window } = {}) {
      for (const listener of listeners) listener({ data: structuredClone(data), origin, source });
    },
  };
}

function createClock() {
  /** @type {Map<number, () => void>} */
  const intervals = new Map();
  let nextId = 1;
  return {
    /** @param {() => void} callback */
    setInterval: (callback) => (intervals.set(nextId, callback), nextId++),
    /** @param {number} id */
    clearInterval: (id) => void intervals.delete(id),
    tick: () => [...intervals.values()].forEach((callback) => callback()),
  };
}

/** A page message in protocol version 1. */
function pageMessage(/** @type {Record<string, unknown>} */ body) {
  return { source: "nexorious", version: 1, ...body };
}

/** A helper message in protocol version 1. */
function helperMessage(/** @type {Record<string, unknown>} */ body) {
  return { source: "nexorious-browser-helper", version: 1, ...body };
}

/** Runs the content script in a page on a paired origin, or on one that is not. */
async function setUp({ paired = true } = {}) {
  const browser = createFakeBrowser();
  browser.runtime.answerMessage = (message) =>
    /** @type {{ type?: string }} */ (message).type === "pairing-status" && paired ? { storefronts: ["test-store"] } : null;
  const page = createPage();
  const clock = createClock();
  const globals = {
    browser,
    window: page.window,
    location: { origin: NEXORIOUS },
    setInterval: clock.setInterval,
    clearInterval: clock.clearInterval,
  };
  loadScripts(CONTENT_SCRIPT, globals);
  await settle();
  return { browser, page, clock };
}

/** The messages the page got. */
function pageGot(/** @type {ReturnType<typeof createPage>} */ page) {
  return page.posted.map(({ data }) => data);
}

test("on a paired page the helper announces itself as a message, in the page's own origin", async () => {
  const { page } = await setUp();

  assert.deepEqual(page.posted, [{ data: helperMessage({ type: "announce", storefronts: ["test-store"] }), targetOrigin: NEXORIOUS }]);

  page.fromPage(pageMessage({ type: "hello" }));
  await settle();
  assert.equal(page.posted.length, 2, "and again when the page asks");
});

test("on a page whose origin is not paired the helper stays silent", async () => {
  const { page } = await setUp({ paired: false });
  page.fromPage(pageMessage({ type: "hello" }));
  await settle();

  assert.deepEqual(page.posted, []);
});

test("a message from another origin or another window, or not in the protocol, is ignored", async () => {
  const { page, browser } = await setUp();
  page.posted.length = 0;

  page.fromPage(pageMessage({ type: "hello" }), { origin: "https://evil.example" });
  page.fromPage(pageMessage({ type: "handoff", id: "1", storefront: "test-store" }), { source: {} });
  page.fromPage({ ...pageMessage({ type: "hello" }), version: 99 });
  page.fromPage({ type: "hello" });
  page.fromPage(pageMessage({ type: "handoff", id: 1, storefront: "test-store" }));
  await settle();

  assert.deepEqual(page.posted, []);
  assert.deepEqual(browser.runtime.connections, []);
});

test("a Handoff request goes to the background on a port, and its progress and result come back with the page's id", async () => {
  const { page, browser } = await setUp();
  page.posted.length = 0;

  page.fromPage(pageMessage({ type: "handoff", id: "h1", storefront: "test-store", signInUrl: "https://store.example/s" }));
  const [background] = browser.runtime.connections;
  /** @type {unknown[]} */
  const toBackground = [];
  background.onMessage.addListener((message) => toBackground.push(message));
  await settle();
  assert.equal(background.name, "handoff");
  assert.deepEqual(toBackground, [{ type: "handoff", storefront: "test-store", signInUrl: "https://store.example/s" }]);

  page.fromPage(pageMessage({ type: "check", id: "h1" }));
  page.fromPage(pageMessage({ type: "cancel", id: "h1" }));
  page.fromPage(pageMessage({ type: "cancel", id: "another" }));
  await settle();
  assert.deepEqual(toBackground.slice(1), [{ type: "check" }, { type: "cancel" }]);

  background.postMessage({ type: "progress", state: "waiting" });
  background.postMessage({ type: "result", value: "the-value" });
  await settle();
  assert.deepEqual(pageGot(page), [
    helperMessage({ type: "progress", id: "h1", state: "waiting" }),
    helperMessage({ type: "result", id: "h1", value: "the-value" }),
  ]);
  assert.equal(background.connected, false, "the port closes after the result");
});

test("the port is kept alive every 20 seconds while the Handoff runs, and no longer", async () => {
  const { page, browser, clock } = await setUp();
  page.fromPage(pageMessage({ type: "handoff", id: "h1", storefront: "test-store" }));
  const [background] = browser.runtime.connections;
  /** @type {unknown[]} */
  const toBackground = [];
  background.onMessage.addListener((message) => toBackground.push(message));

  clock.tick();
  await settle();
  assert.deepEqual(toBackground.slice(1), [{ type: "keepalive" }]);

  background.postMessage({ type: "result", error: "declined" });
  await settle();
  clock.tick();
  await settle();
  assert.deepEqual(toBackground.slice(1), [{ type: "keepalive" }]);
});

test("a port the background drops before answering ends the Handoff as failed", async () => {
  const { page, browser } = await setUp();
  page.posted.length = 0;
  page.fromPage(pageMessage({ type: "handoff", id: "h1", storefront: "test-store" }));

  browser.runtime.connections[0].disconnect();
  await settle();

  assert.deepEqual(pageGot(page), [helperMessage({ type: "result", id: "h1", error: "failed" })]);
});

test("the background's Unpair notice for the page's origin reaches the page, another origin's does not", async () => {
  const { page, browser } = await setUp();
  page.posted.length = 0;

  browser.runtime.onMessage.dispatch({ type: "unpaired", origin: "http://nas.home.arpa:9000" }, {}, () => {});
  browser.runtime.onMessage.dispatch({ type: "unpaired", origin: NEXORIOUS }, {}, () => {});

  assert.deepEqual(pageGot(page), [helperMessage({ type: "unpaired" })]);
});

test("running the content script again in a page announces again but listens once", async () => {
  const browser = createFakeBrowser();
  browser.runtime.answerMessage = () => ({ storefronts: [] });
  const page = createPage();
  const clock = createClock();
  const globals = { browser, window: page.window, location: { origin: NEXORIOUS }, ...clock };
  const evaluate = loadScripts(CONTENT_SCRIPT, globals);
  for (const file of CONTENT_SCRIPT) {
    evaluate(readFileSync(new URL(`../src/${file}`, import.meta.url), "utf8"));
  }
  await settle();
  assert.equal(page.posted.length, 2, "each run announces");

  page.fromPage(pageMessage({ type: "hello" }));
  await settle();
  assert.equal(page.posted.length, 3, "one listener answers the page once");
});

test("once an update has taken the helper's context away, the old content script stops listening to the page instead of throwing", async () => {
  const { page, browser } = await setUp();
  page.posted.length = 0;
  // Chrome leaves the old script running in the tab, with its runtime gone.
  delete (/** @type {Partial<typeof browser>} */ (browser)).runtime;

  page.fromPage(pageMessage({ type: "hello" }));
  page.fromPage(pageMessage({ type: "handoff", id: "h1", storefront: "test-store" }));
  await settle();

  assert.deepEqual(page.posted, []);
  assert.deepEqual(page.listeners, [], "it leaves the page to the script the update runs");
});
