// The Handoff, driven through the background's public seams: the content
// script's port, the approval window's messages and the browser's events.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser, settle } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";
import { grantAndPair, storedPairings } from "./pairings.mjs";

const NEXORIOUS = "http://nas.home.arpa:8000";
const STORE_HOSTS = ["https://store.example/*"];

/**
 * A fake clock for the background's timers: `tick` runs every interval once.
 */
function createClock() {
  /** @type {Map<number, () => void>} */
  const intervals = new Map();
  let nextId = 1;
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
    tick() {
      for (const callback of [...intervals.values()]) callback();
    },
    get running() {
      return intervals.size;
    },
  };
}

/**
 * A Storefront rule for tests: it opens store.example and answers what
 * `answer` holds when checked.
 */
function createTestRule() {
  const rule = {
    storefront: "test-store",
    name: "Test Store",
    hosts: STORE_HOSTS,
    /** @type {{ value: string } | { navigate: string } | { failed: true } | null} */
    answer: null,
    /** @type {string[] | undefined} the JSON pages whose bodies the rule needs */
    jsonPages: undefined,
    /** @type {{ tabId: number | undefined, url: string | undefined, cookieStoreId: string | undefined, body?: string }[]} */
    checks: [],
    /**
     * @param {{ signInUrl?: string }} request
     * @returns {string | null}
     */
    startUrl: (request) => request.signInUrl ?? "https://store.example/library",
    /** @param {{ tab: chrome.tabs.Tab, cookieStoreId: string | undefined, body?: string }} context */
    async check({ tab, cookieStoreId, body }) {
      rule.checks.push({ tabId: tab.id, url: tab.url, cookieStoreId, ...(body !== undefined ? { body } : {}) });
      return rule.answer;
    },
  };
  return rule;
}

/**
 * The background with the test rule registered, a requesting tab open on a
 * paired Nexorious, and the store's host permission already granted unless
 * `granted` is false.
 */
async function setUp({ granted = true, cookieStoreId = /** @type {string | undefined} */ (undefined), windows = true, webRequest = false } = {}) {
  const browser = createFakeBrowser({ webRequest });
  // Firefox for Android has no windows API.
  if (!windows) delete (/** @type {Partial<typeof browser>} */ (browser)).windows;
  const clock = createClock();
  /** @type {unknown[][]} */
  const logged = [];
  const record = (/** @type {unknown[]} */ ...args) => logged.push(args);
  const console = { log: record, info: record, warn: record, error: record, debug: record };
  const evaluate = loadScripts(["browser-api.js", "protocol.js", "pairing.js", "storefronts.js", "handoff.js", "background.js"], {
    browser,
    URL,
    URLSearchParams,
    TextDecoder,
    console,
    setInterval: clock.setInterval,
    clearInterval: clock.clearInterval,
  });
  const rule = createTestRule();
  /** @type {unknown[]} */ (evaluate("storefrontRules")).push(rule);
  await grantAndPair(evaluate, NEXORIOUS);
  if (granted) for (const host of STORE_HOSTS) browser.permissions.granted.add(host);
  browser.tabs.list.push({ id: 1, url: `${NEXORIOUS}/sync`, windowId: 7, cookieStoreId });
  await settle();
  return { browser, clock, rule, logged, evaluate };
}

/**
 * Opens the content script's port from a tab and asks for a Handoff. The
 * returned `received` collects what the background answers on the port.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {{ tabId?: number, url?: string, frameId?: number, storefront?: string, signInUrl?: string }} [options]
 */
async function requestHandoff(browser, { tabId = 1, url = `${NEXORIOUS}/sync`, frameId = 0, storefront = "test-store", signInUrl } = {}) {
  const tab = browser.tabs.list.find((open) => open.id === tabId);
  const port = browser.runtime.connectFrom("handoff", { tab: /** @type {chrome.tabs.Tab} */ (tab ?? { id: tabId }), url, frameId });
  /** @type {Record<string, unknown>[]} */
  const received = [];
  port.onMessage.addListener((message) => received.push(/** @type {Record<string, unknown>} */ (message)));
  // The background drops a port it does not answer at once.
  if (port.connected) port.postMessage({ type: "handoff", storefront, ...(signInUrl ? { signInUrl } : {}) });
  await settle();
  return { port, received };
}

/** The results among the messages a port got. */
function results(/** @type {Record<string, unknown>[]} */ received) {
  return received.filter((message) => message.type === "result");
}

/**
 * Sends a message to the background as the approval window does.
 *
 * @param {ReturnType<typeof createFakeBrowser>} browser
 * @param {Record<string, unknown>} message
 * @param {string} [url] the sender's URL, the approval window's by default
 */
function fromApprovalWindow(browser, message, url) {
  const surface = browser.windows?.list.at(-1) ?? approvalTab(browser);
  const senderUrl = url ?? surface?.url ?? "";
  const handoff = Number(new URL(senderUrl).searchParams.get("handoff"));
  return new Promise((resolve) => {
    // The answer is copied out of the scripts' realm, so it compares with plain objects.
    const answer = (/** @type {unknown} */ response) => resolve(response === undefined ? undefined : JSON.parse(JSON.stringify(response)));
    const answered = browser.runtime.onMessage.dispatch({ handoff, ...message }, { id: browser.runtime.id, url: senderUrl }, answer);
    if (!answered.includes(true)) resolve(undefined);
  });
}

/** @param {ReturnType<typeof createFakeBrowser>} browser */
async function approve(browser) {
  await fromApprovalWindow(browser, { type: "approval-answer", allowed: true });
  await settle();
}

/** The Storefront tab the Handoff opened. */
function storefrontTab(/** @type {ReturnType<typeof createFakeBrowser>} */ browser) {
  return browser.tabs.list.find((tab) => tab.id >= 100 && !tab.url.startsWith("moz-extension:"));
}

test("a full Handoff: approval, the Storefront tab, a value after a cookie change, the tab closed and the value handed back", async () => {
  const { browser, rule } = await setUp();
  const { received } = await requestHandoff(browser);

  const [approval] = browser.windows.list;
  assert.match(approval.url ?? "", /^moz-extension:\/\/helper\/approval\.html\?handoff=\d+$/);
  assert.deepEqual(
    await fromApprovalWindow(browser, { type: "approval-details" }),
    { storefront: "Test Store", handsOver: "sign-in", origin: NEXORIOUS, hosts: STORE_HOSTS, needsPermission: false },
  );
  assert.deepEqual(received, [], "nothing is answered while the user decides");

  await approve(browser);
  assert.deepEqual(browser.windows.list, [], "the approval window closes");
  assert.deepEqual(browser.tabs.created, [{ url: "about:blank", windowId: 7, active: true }]);
  const tabId = /** @type {number} */ (storefrontTab(browser)?.id);
  assert.deepEqual(browser.tabs.updated, [{ tabId, properties: { url: "https://store.example/library" } }]);
  assert.deepEqual(received, [{ type: "progress", state: "waiting" }]);

  rule.answer = { value: "session=s3cret" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "session", domain: "store.example", storeId: "0" }, removed: false });
  await settle();

  assert.equal(storefrontTab(browser), undefined, "the Storefront tab is closed");
  assert.deepEqual(browser.tabs.updated.at(-1), { tabId: 1, properties: { active: true } });
  assert.deepEqual(browser.windows.focused, [7]);
  assert.deepEqual(results(received), [{ type: "result", value: "session=s3cret" }]);
});

test("while waiting, the rule is checked again on a Storefront tab update, a cookie change in its store, the timer and the page's check", async () => {
  const { browser, clock, rule } = await setUp();
  const { port } = await requestHandoff(browser);
  await approve(browser);
  const tabId = storefrontTab(browser)?.id;
  assert.equal(rule.checks.length, 1, "checked once as the tab opens");

  browser.tabs.onUpdated.dispatch(/** @type {number} */ (tabId), { status: "complete" }, { id: /** @type {number} */ (tabId), url: "" });
  await settle();
  assert.equal(rule.checks.length, 2, "a Storefront tab update");

  browser.tabs.onUpdated.dispatch(1, { status: "complete" }, { id: 1, url: "" });
  await settle();
  assert.equal(rule.checks.length, 2, "another tab's update is not a reason to check");

  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "0" }, removed: false });
  await settle();
  assert.equal(rule.checks.length, 3, "a cookie change");

  clock.tick();
  await settle();
  assert.equal(rule.checks.length, 4, "the timer");

  port.postMessage({ type: "check" });
  await settle();
  assert.equal(rule.checks.length, 5, "the page's check");
  assert.deepEqual(rule.checks.at(-1), { tabId, url: "https://store.example/library", cookieStoreId: undefined });
});

test("the rule can send the Storefront tab to a URL, once, so the user is not pulled back while signing in", async () => {
  const { browser, rule } = await setUp();
  rule.answer = { navigate: "https://store.example/login" };
  await requestHandoff(browser);
  await approve(browser);
  const tabId = /** @type {number} */ (storefrontTab(browser)?.id);

  assert.deepEqual(browser.tabs.updated, [
    { tabId, properties: { url: "https://store.example/library" } },
    { tabId, properties: { url: "https://store.example/login" } },
  ]);
  assert.equal(storefrontTab(browser)?.url, "https://store.example/login");

  browser.tabs.onUpdated.dispatch(tabId, { url: "https://store.example/login/step-2" }, { id: tabId, url: "" });
  await settle();
  assert.equal(browser.tabs.updated.length, 2, "the same URL is not opened again");
});

test("the timer stops when the Handoff ends", async () => {
  const { browser, clock, rule } = await setUp();
  await requestHandoff(browser);
  await approve(browser);
  assert.equal(clock.running, 1);

  rule.answer = { value: "v" };
  clock.tick();
  await settle();
  assert.equal(clock.running, 0);
});

test("the user declines with the button or by closing the approval window, and nothing opens", async () => {
  for (const decline of ["button", "close"]) {
    const { browser } = await setUp();
    const { received } = await requestHandoff(browser);

    if (decline === "button") await fromApprovalWindow(browser, { type: "approval-answer", allowed: false });
    else await browser.windows.remove(browser.windows.list[0].id);
    await settle();

    assert.deepEqual(results(received), [{ type: "result", error: "declined" }], decline);
    assert.deepEqual(browser.windows.list, [], decline);
    assert.deepEqual(browser.tabs.created, [], decline);
  }
});

test("the page cancels while the user decides, and the approval window closes", async () => {
  const { browser } = await setUp();
  const { port, received } = await requestHandoff(browser);

  port.postMessage({ type: "cancel" });
  await settle();

  assert.deepEqual(results(received), [{ type: "result", error: "cancelled" }]);
  assert.deepEqual(browser.windows.list, []);
  assert.deepEqual(browser.tabs.created, []);
});

test("the page cancels while the helper waits, and the Storefront tab closes", async () => {
  const { browser, rule } = await setUp();
  const { port, received } = await requestHandoff(browser);
  await approve(browser);

  port.postMessage({ type: "cancel" });
  await settle();
  rule.answer = { value: "too-late" };
  port.postMessage({ type: "check" });
  await settle();

  assert.deepEqual(results(received), [{ type: "result", error: "cancelled" }]);
  assert.equal(storefrontTab(browser), undefined);
});

test("closing the Storefront tab cancels", async () => {
  const { browser } = await setUp();
  const { received } = await requestHandoff(browser);
  await approve(browser);

  await browser.tabs.remove(/** @type {number} */ (storefrontTab(browser)?.id));
  await settle();

  assert.deepEqual(results(received), [{ type: "result", error: "cancelled" }]);
  assert.deepEqual(browser.tabs.updated.filter(({ tabId }) => tabId === 1), [], "focus is not moved");
});

test("when the page goes away during approval, the approval window closes", async () => {
  const { browser } = await setUp();
  const { port } = await requestHandoff(browser);

  port.disconnect();
  await settle();

  assert.deepEqual(browser.windows.list, []);
  assert.deepEqual(
    await fromApprovalWindow(browser, { type: "approval-details" }, "moz-extension://helper/approval.html?handoff=1"),
    undefined,
    "the window has nothing left to show",
  );
});

test("when the page goes away while the helper waits, the Storefront tab closes and a later value is dropped", async () => {
  const { browser, rule, logged } = await setUp();
  const { port, received } = await requestHandoff(browser);
  await approve(browser);

  port.disconnect();
  await settle();
  rule.answer = { value: "dropped-value" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "0" }, removed: false });
  await settle();

  assert.equal(storefrontTab(browser), undefined);
  assert.deepEqual(results(received), []);
  assert.ok(!JSON.stringify(logged).includes("dropped-value"));

  // The helper is free for the next Handoff.
  const next = await requestHandoff(browser);
  assert.deepEqual(results(next.received), []);
  assert.equal(browser.windows.list.length, 1);
});

test("a second request while a Handoff runs is answered busy, from the same tab or another, and nothing opens", async () => {
  const { browser } = await setUp();
  browser.tabs.list.push({ id: 2, url: `${NEXORIOUS}/settings`, windowId: 8 });
  const first = await requestHandoff(browser);

  const sameTab = await requestHandoff(browser);
  const otherTab = await requestHandoff(browser, { tabId: 2, url: `${NEXORIOUS}/settings` });

  assert.deepEqual(results(sameTab.received), [{ type: "result", error: "busy" }]);
  assert.deepEqual(results(otherTab.received), [{ type: "result", error: "busy" }]);
  assert.deepEqual(results(first.received), [], "the first Handoff runs on");
  assert.equal(browser.windows.list.length, 1);

  await approve(browser);
  const whileWaiting = await requestHandoff(browser, { tabId: 2, url: `${NEXORIOUS}/settings` });
  assert.deepEqual(results(whileWaiting.received), [{ type: "result", error: "busy" }]);
  assert.equal(browser.tabs.created.length, 1);
});

test("a request from a tab whose origin is no longer paired is answered not-paired", async () => {
  const { browser, evaluate } = await setUp();
  await evaluate(`unpairOrigin(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  const { received } = await requestHandoff(browser);

  assert.deepEqual(results(received), [{ type: "result", error: "not-paired" }]);
  assert.deepEqual(browser.windows.list, []);
});

test("a request from an http Pairing on a public address, stored before the rule, is answered not-paired", async () => {
  const { browser, evaluate } = await setUp();
  const publicOrigin = "http://games.example.com:8000";
  // A Pairing the helper stored before it refused http on a public address.
  await browser.storage.local.set({ pairings: [NEXORIOUS, publicOrigin] });
  browser.tabs.list.push({ id: 2, url: `${publicOrigin}/sync`, windowId: 7 });

  const { received } = await requestHandoff(browser, { tabId: 2, url: `${publicOrigin}/sync` });

  assert.deepEqual(results(received), [{ type: "result", error: "not-paired" }]);
  assert.deepEqual(browser.windows.list, []);
  assert.equal(await evaluate(`isPaired(${JSON.stringify(publicOrigin)})`), false);
  assert.deepEqual(await storedPairings(evaluate), [NEXORIOUS, publicOrigin], "the options page still lists it");
  await evaluate(`unpairOrigin(${JSON.stringify(publicOrigin)})`);
  assert.deepEqual(await storedPairings(evaluate), [NEXORIOUS], "and can remove it");
});

test("a request from a frame, another extension or another port on the host is not run", async () => {
  const { browser } = await setUp();

  const frame = await requestHandoff(browser, { frameId: 2 });
  assert.equal(frame.port.connected, false, "a frame's port is dropped");
  const otherPort = await requestHandoff(browser, { url: "http://nas.home.arpa:9000/sync" });
  assert.deepEqual(results(otherPort.received), [{ type: "result", error: "not-paired" }]);

  const port = browser.runtime.connectFrom("handoff", { id: "another-extension", tab: /** @type {chrome.tabs.Tab} */ ({ id: 1 }), url: `${NEXORIOUS}/`, frameId: 0 });
  await settle();
  assert.equal(port.connected, false, "another extension's port is dropped");
  assert.deepEqual(browser.windows.list, []);
});

test("on Unpair the background tells the origin's open tabs, and ends a Handoff it asked for", async () => {
  const { browser, evaluate } = await setUp();
  browser.tabs.list.push(
    { id: 2, url: "http://nas.home.arpa:9000/", windowId: 7 },
    { id: 3, url: "https://example.com/", windowId: 7 },
  );
  const { received } = await requestHandoff(browser);

  await evaluate(`unpairOrigin(${JSON.stringify(NEXORIOUS)})`);
  await settle();

  assert.deepEqual(browser.tabs.sent, [{ tabId: 1, message: { type: "unpaired", origin: NEXORIOUS }, options: { frameId: 0 } }]);
  assert.deepEqual(results(received), [{ type: "result", error: "not-paired" }]);
  assert.deepEqual(browser.windows.list, []);
});

test("the approval window says when Allow will ask for the Storefront's host permission", async () => {
  const { browser } = await setUp({ granted: false });
  await requestHandoff(browser);

  const details = /** @type {{ needsPermission: boolean }} */ (await fromApprovalWindow(browser, { type: "approval-details" }));
  assert.equal(details.needsPermission, true);
});

test("only the approval window can answer it, not a page", async () => {
  const { browser } = await setUp();
  const { received } = await requestHandoff(browser);

  await fromApprovalWindow(browser, { type: "approval-answer", allowed: true }, `${NEXORIOUS}/approval.html?handoff=1`);
  await settle();

  assert.deepEqual(browser.tabs.created, []);
  assert.deepEqual(received, []);
});

test("a Handoff from a Firefox container tab opens the Storefront tab in that container and watches its cookie store", async () => {
  const { browser, rule } = await setUp({ cookieStoreId: "firefox-container-2" });
  const { received } = await requestHandoff(browser);
  await approve(browser);

  assert.deepEqual(browser.tabs.created, [{ url: "about:blank", windowId: 7, active: true, cookieStoreId: "firefox-container-2" }]);
  assert.equal(rule.checks.at(-1)?.cookieStoreId, "firefox-container-2");

  rule.answer = { value: "v" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "firefox-default" }, removed: false });
  await settle();
  assert.deepEqual(results(received), [], "a change in another store is no reason to check");

  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "firefox-container-2" }, removed: false });
  await settle();
  assert.deepEqual(results(received), [{ type: "result", value: "v" }]);
});

test("a Storefront without a rule, or a request the rule refuses, fails without opening anything", async () => {
  const { browser, rule } = await setUp();
  const unknown = await requestHandoff(browser, { storefront: "no-such-store" });
  assert.deepEqual(results(unknown.received), [{ type: "result", error: "failed" }]);

  rule.startUrl = () => null;
  const refused = await requestHandoff(browser, { signInUrl: "https://evil.example/" });
  assert.deepEqual(results(refused.received), [{ type: "result", error: "failed" }]);
  assert.deepEqual(browser.windows.list, []);
});

test("an Amazon Games request whose sign-in URL is not on amazon.com fails without opening anything", async () => {
  const { browser } = await setUp();
  const refused = await requestHandoff(browser, { storefront: "amazon-games", signInUrl: "https://evilamazon.com/ap/signin" });
  assert.deepEqual(results(refused.received), [{ type: "result", error: "failed" }]);
  assert.deepEqual(browser.windows.list, []);
  assert.deepEqual(browser.tabs.created, []);
  assert.deepEqual(browser.tabs.updated, []);
});

test("the Storefront tab opens the URL the rule takes from the request", async () => {
  const { browser } = await setUp();
  await requestHandoff(browser, { signInUrl: "https://store.example/signin?attempt=4" });
  await approve(browser);

  assert.deepEqual(browser.tabs.updated[0].properties, { url: "https://store.example/signin?attempt=4" });
});

test("no sign-in value reaches a log call", async () => {
  const { browser, rule, logged } = await setUp();
  await requestHandoff(browser);
  await approve(browser);
  rule.answer = { value: "ory_session=VERY-SECRET-VALUE" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "0" }, removed: false });
  await settle();

  assert.ok(logged.length > 0, "the Handoff logs what happens");
  assert.ok(!JSON.stringify(logged).includes("VERY-SECRET-VALUE"), JSON.stringify(logged));
  assert.ok(JSON.stringify(logged).includes("29 characters"));
});

/** The approval tab a Handoff opened in a browser without windows. */
function approvalTab(/** @type {ReturnType<typeof createFakeBrowser>} */ browser) {
  return browser.tabs.list.find((tab) => tab.url.startsWith("moz-extension://helper/approval.html"));
}

test("in a browser without windows (Firefox for Android) the approval page opens as a tab, and Allow completes the Handoff", async () => {
  const { browser, rule } = await setUp({ windows: false });
  const { received } = await requestHandoff(browser);

  assert.deepEqual(browser.tabs.created, [{ url: "moz-extension://helper/approval.html?handoff=1", active: true }]);
  assert.deepEqual(
    await fromApprovalWindow(browser, { type: "approval-details" }),
    { storefront: "Test Store", handsOver: "sign-in", origin: NEXORIOUS, hosts: STORE_HOSTS, needsPermission: false },
  );

  await approve(browser);
  assert.equal(approvalTab(browser), undefined, "the approval tab closes");
  assert.deepEqual(browser.tabs.created.at(-1), { url: "about:blank", active: true }, "no window to open the Storefront tab in");
  assert.deepEqual(received, [{ type: "progress", state: "waiting" }], "closing the approval tab does not decline");

  rule.answer = { value: "session=s3cret" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "session", domain: "store.example", storeId: "0" }, removed: false });
  await settle();

  assert.equal(storefrontTab(browser), undefined, "the Storefront tab is closed");
  assert.deepEqual(browser.tabs.updated.at(-1), { tabId: 1, properties: { active: true } });
  assert.deepEqual(results(received), [{ type: "result", value: "session=s3cret" }]);
});

test("without windows, the user declines with Deny or by closing the approval tab, and nothing else opens", async () => {
  for (const decline of ["button", "close"]) {
    const { browser } = await setUp({ windows: false });
    const { received } = await requestHandoff(browser);

    if (decline === "button") await fromApprovalWindow(browser, { type: "approval-answer", allowed: false });
    else await browser.tabs.remove(/** @type {number} */ (approvalTab(browser)?.id));
    await settle();

    assert.deepEqual(results(received), [{ type: "result", error: "declined" }], decline);
    assert.equal(approvalTab(browser), undefined, decline);
    assert.equal(browser.tabs.created.length, 1, `${decline}: only the approval tab opened`);
    const next = await requestHandoff(browser);
    assert.equal(results(next.received).length, 0, `${decline}: the helper is not left busy`);
  }
});

test("without windows, the page cancelling while the user decides closes the approval tab and answers cancelled once", async () => {
  const { browser } = await setUp({ windows: false });
  const { port, received } = await requestHandoff(browser);

  port.postMessage({ type: "cancel" });
  await settle();

  assert.deepEqual(results(received), [{ type: "result", error: "cancelled" }]);
  assert.equal(approvalTab(browser), undefined);
});

test("a requesting tab moved to another window during approval gets the Storefront tab and the focus there", async () => {
  const { browser, rule } = await setUp();
  const { received } = await requestHandoff(browser);
  /** @type {{ windowId?: number }} */ (browser.tabs.list[0]).windowId = 9;

  await approve(browser);
  assert.equal(browser.tabs.created[0].windowId, 9);

  rule.answer = { value: "v" };
  browser.cookies.onChanged.dispatch({ cookie: { name: "a", domain: "store.example", storeId: "0" }, removed: false });
  await settle();
  assert.deepEqual(browser.windows.focused, [9]);
  assert.deepEqual(results(received), [{ type: "result", value: "v" }]);
});

test("a rule's error is logged by name only, so a sign-in in its message is not", async () => {
  const { browser, rule, logged } = await setUp();
  const { received } = await requestHandoff(browser);
  rule.check = async () => {
    throw new TypeError("could not parse session=VERY-SECRET-VALUE");
  };
  await approve(browser);

  assert.deepEqual(results(received), [{ type: "result", error: "failed" }]);
  assert.ok(JSON.stringify(logged).includes("TypeError"));
  assert.ok(!JSON.stringify(logged).includes("VERY-SECRET-VALUE"));
});

const TOKEN_PAGE = "https://store.example/api/token";
const TOKEN_BODY = JSON.stringify({ code: "VERY-SECRET-CODE", note: "ünïcödé spans chunks" });

/**
 * A Handoff in Firefox for a rule that names the store's token page as a
 * JSON page and opens it, approved and waiting.
 */
async function setUpJsonPageHandoff({ webRequest = true } = {}) {
  const fixture = await setUp({ webRequest });
  fixture.rule.jsonPages = ["https://store.example/api/*"];
  fixture.rule.startUrl = () => TOKEN_PAGE;
  const { received } = await requestHandoff(fixture.browser);
  await approve(fixture.browser);
  const tabId = /** @type {number} */ (storefrontTab(fixture.browser)?.id);
  return { ...fixture, received, tabId };
}

test("the Storefront tab is the Handoff's before the start URL loads, so Firefox reads the first response", async () => {
  const { browser, rule } = await setUp({ webRequest: true });
  rule.jsonPages = ["https://store.example/api/*"];
  rule.startUrl = () => TOKEN_PAGE;
  // The browser sends the request as the tab is told to load the URL, before
  // the call returns.
  const update = browser.tabs.update.bind(browser.tabs);
  /** @type {Promise<Uint8Array> | undefined} */
  let firstLoad;
  browser.tabs.update = async (tabId, properties) => {
    const tab = await update(tabId, properties);
    if (properties.url === TOKEN_PAGE) firstLoad = browser.webRequest?.load({ tabId, url: TOKEN_PAGE, body: TOKEN_BODY });
    return tab;
  };
  await requestHandoff(browser);
  await approve(browser);
  await firstLoad;
  await settle();

  assert.deepEqual(browser.tabs.created.map(({ url }) => url), ["about:blank"]);
  assert.deepEqual(browser.webRequest?.filtered.length, 1, "the first response is read");
  assert.equal(rule.checks.find((check) => check.body !== undefined)?.body, TOKEN_BODY);
});

test("in Firefox, the Handoff reads its rule's JSON pages in its own tab only, passing the bytes through unchanged", async () => {
  const { browser, rule, tabId } = await setUpJsonPageHandoff();
  const webRequest = /** @type {NonNullable<typeof browser.webRequest>} */ (browser.webRequest);
  assert.deepEqual(
    webRequest.listeners.map(({ filter, extraInfoSpec }) => ({ filter, extraInfoSpec })),
    [{ filter: { urls: ["https://store.example/api/*"], types: ["main_frame"], tabId }, extraInfoSpec: ["blocking"] }],
  );

  const otherTab = await webRequest.load({ tabId: 1, url: TOKEN_PAGE, body: TOKEN_BODY });
  assert.equal(new TextDecoder().decode(otherTab), TOKEN_BODY);
  assert.deepEqual(webRequest.filtered, [], "another tab's page is not read");

  const passedThrough = await webRequest.load({ tabId, url: TOKEN_PAGE, body: TOKEN_BODY });
  await settle();
  assert.equal(webRequest.filtered.length, 1);
  assert.equal(new TextDecoder().decode(passedThrough), TOKEN_BODY, "the page gets the bytes unchanged");
  assert.deepEqual(rule.checks.at(-1), { tabId, url: TOKEN_PAGE, cookieStoreId: undefined, body: TOKEN_BODY });
});

test("a held body is handed to the rule once, only on the page it came from, and dropped when the Handoff ends", async () => {
  const { browser, clock, rule, tabId, evaluate } = await setUpJsonPageHandoff();
  const webRequest = /** @type {NonNullable<typeof browser.webRequest>} */ (browser.webRequest);

  // The tab has moved on by the time the body is read: not this page's body.
  await browser.tabs.update(tabId, { url: "https://store.example/login" });
  await webRequest.load({ tabId, url: TOKEN_PAGE, body: TOKEN_BODY });
  await settle();
  assert.ok(rule.checks.every((check) => check.body === undefined), "not handed over on another page");

  await browser.tabs.update(tabId, { url: TOKEN_PAGE });
  clock.tick();
  await settle();
  clock.tick();
  await settle();
  assert.deepEqual(rule.checks.filter((check) => check.body !== undefined).length, 1, "handed over once");

  // A body still held when the Handoff ends.
  await browser.tabs.update(tabId, { url: "https://store.example/elsewhere" });
  await webRequest.load({ tabId, url: TOKEN_PAGE, body: TOKEN_BODY });
  await settle();
  const handoff = /** @type {{ heldBody?: unknown }} */ (evaluate("runningHandoff"));
  assert.notEqual(handoff.heldBody, undefined, "held while the tab is elsewhere");
  rule.answer = { value: "v" };
  clock.tick();
  await settle();
  assert.equal(handoff.heldBody, undefined, "the body is dropped at the end");
  assert.deepEqual(webRequest.listeners, [], "no more pages are read");
});

test("in Chrome, which has no response filters, the Handoff reads no bodies and the rule's check gets none", async () => {
  const { browser, rule } = await setUpJsonPageHandoff({ webRequest: false });
  assert.equal(browser.webRequest, undefined);
  assert.ok(rule.checks.length > 0);
  assert.ok(rule.checks.every((check) => !("body" in check)));
});

test("no response body reaches a log call, only its length", async () => {
  const { browser, logged, tabId } = await setUpJsonPageHandoff();
  await browser.webRequest?.load({ tabId, url: TOKEN_PAGE, body: TOKEN_BODY });
  await settle();

  assert.ok(!JSON.stringify(logged).includes("VERY-SECRET-CODE"), JSON.stringify(logged));
  assert.ok(JSON.stringify(logged).includes(`${TOKEN_BODY.length} characters`), JSON.stringify(logged));
});

test("Epic in Firefox, starting signed out: the tab is sent to sign in once, and the code arrives back on the redirect page", async () => {
  const redirect = "https://www.epicgames.com/id/api/redirect?clientId=34a02cf8f4414e29b15921876da36f9a&responseType=code";
  const login = `https://www.epicgames.com/id/login?redirectUrl=${encodeURIComponent(redirect)}`;
  const page = (/** @type {string | null} */ authorizationCode) => JSON.stringify({ redirectUrl: "https://localhost/launcher/authorized", authorizationCode, sid: null });
  const { browser, logged } = await setUp({ webRequest: true });
  const webRequest = /** @type {NonNullable<typeof browser.webRequest>} */ (browser.webRequest);
  const { received } = await requestHandoff(browser, { storefront: "epic-games-store" });
  await approve(browser);
  const tabId = /** @type {number} */ (storefrontTab(browser)?.id);

  await webRequest.load({ tabId, url: redirect, body: page(null) });
  await settle();
  assert.deepEqual(browser.tabs.updated.map(({ properties }) => properties.url), [redirect, login]);

  // Epic brings the tab back to the redirect page after the sign-in.
  await browser.tabs.update(tabId, { url: redirect });
  await webRequest.load({ tabId, url: redirect, body: page("EPIC-SECRET-CODE") });
  await settle();

  assert.deepEqual(results(received), [{ type: "result", value: "EPIC-SECRET-CODE" }]);
  assert.equal(browser.tabs.updated.filter(({ properties }) => properties.url === login).length, 1, "sent to sign in once");
  assert.ok(!JSON.stringify(logged).includes("EPIC-SECRET-CODE"));
});

/**
 * A Steam Handoff whose tab has arrived on the rule's start page, with a
 * refresh cookie in the browser.
 */
async function setUpSteamHandoff() {
  const context = await setUp();
  const { browser } = context;
  browser.permissions.granted.add("https://login.steampowered.com/*");
  const cookie = { name: "steamRefresh_steam", value: "old-t0ken", domain: "login.steampowered.com" };
  browser.cookies.jar.push(cookie);
  const { received } = await requestHandoff(browser, { storefront: "steam" });
  await approve(browser);
  const tab = /** @type {NonNullable<ReturnType<typeof storefrontTab>>} */ (storefrontTab(browser));
  /** The tab arrives on a page; undefined is one the helper may not read. */
  const arrive = async (/** @type {string | undefined} */ url) => {
    /** @type {{ url?: string }} */ (tab).url = url;
    browser.tabs.onUpdated.dispatch(tab.id, { status: "complete" }, tab);
    await settle();
  };
  await arrive("https://login.steampowered.com/favicon.ico");
  assert.match(String(browser.tabs.updated.at(-1)?.properties.url), /^https:\/\/login\.steampowered\.com\/jwt\/refresh\?/);
  assert.deepEqual(results(received), [], "nothing before Steam has checked the cookie");
  return { ...context, received, cookie, arrive };
}

test("a Steam Handoff hands over the cookie of a user who is signed in, once Steam has kept it", async () => {
  const { received, arrive, logged } = await setUpSteamHandoff();
  await arrive(undefined);
  assert.deepEqual(results(received), [{ type: "result", value: "old-t0ken" }]);
  assert.ok(!JSON.stringify(logged).includes("old-t0ken"), "the value is never logged");
});

test("a Steam Handoff never hands over a cookie Steam has ended, and waits for the one a new sign-in sets", async () => {
  const { browser, clock, received, cookie, arrive } = await setUpSteamHandoff();
  // Steam deletes the ended cookie as it answers, before the tab leaves.
  browser.cookies.jar.length = 0;
  browser.cookies.onChanged.dispatch({ cookie: { ...cookie, storeId: "0" }, removed: true });
  await settle();
  await arrive(undefined);
  clock.tick();
  await settle();
  assert.deepEqual(results(received), []);

  browser.cookies.jar.push({ ...cookie, value: "new-t0ken" });
  browser.cookies.onChanged.dispatch({ cookie: { ...cookie, storeId: "0" }, removed: false });
  await settle();
  assert.deepEqual(results(received), [{ type: "result", value: "new-t0ken" }]);
});

test("a rule that answers failed ends the Handoff as failed: the Storefront tab closes and nothing is handed over", async () => {
  const { browser, rule, clock } = await setUp();
  const { received } = await requestHandoff(browser);
  await approve(browser);

  rule.answer = { failed: true };
  clock.tick();
  await settle();

  assert.equal(storefrontTab(browser), undefined, "the Storefront tab is closed");
  assert.deepEqual(results(received), [{ type: "result", error: "failed" }]);
  assert.equal(clock.running, 0);
});

/** A Battle.net Handoff, approved, whose tab is on Blizzard's sign-in, which the helper may not read. */
async function setUpBattleNetHandoff() {
  const context = await setUp();
  const { browser } = context;
  browser.permissions.granted.add("https://account.battle.net/*");
  const { received } = await requestHandoff(browser, { storefront: "battle-net" });
  const details = await fromApprovalWindow(browser, { type: "approval-details" });
  await approve(browser);
  const tab = /** @type {NonNullable<ReturnType<typeof storefrontTab>>} */ (storefrontTab(browser));
  /** @type {{ url?: string }} */ (tab).url = undefined;
  /** The page the account site answers the tab's requests from, once the user is signed in. */
  const page = {
    responses: {
      "/api/games-and-subs": { status: 200, body: '{"gameAccounts":[{"localizedGameName":"Overwatch"}]}' },
      "/api/classic-games": { status: 200, body: '{"classicGames":[{"localizedGameName":"Diablo II","cdKeys":["s3cret"]}]}' },
    },
    /** @type {string[] | undefined} */
    fetched: undefined,
  };
  browser.scripting.pages.set(tab.id, page);
  return { ...context, received, details, tab, page };
}

test("the approval window is told that a Battle.net Handoff hands over games, not a sign-in", async () => {
  const { details } = await setUpBattleNetHandoff();
  assert.deepEqual(details, {
    storefront: "Battle.net",
    handsOver: "games",
    origin: NEXORIOUS,
    hosts: ["https://account.battle.net/*"],
    needsPermission: false,
  });
});

test("a Battle.net Handoff waits through the sign-in, then reads each list once however often it is checked, and hands both over", async () => {
  const { browser, clock, received, tab, page, logged } = await setUpBattleNetHandoff();
  clock.tick();
  await settle();
  assert.deepEqual(results(received), [], "nothing while the user signs in");
  assert.equal(page.fetched, undefined);

  Object.assign(tab, { url: "https://account.battle.net/overview", status: "complete" });
  browser.tabs.onUpdated.dispatch(tab.id, { status: "complete" }, tab);
  browser.tabs.onUpdated.dispatch(tab.id, { title: "Account" }, tab);
  clock.tick();
  await settle();

  assert.deepEqual(page.fetched, ["/api/games-and-subs", "/api/classic-games"]);
  assert.equal(storefrontTab(browser), undefined, "the tab is closed");
  const [result] = results(received);
  assert.deepEqual(JSON.parse(String(result.value)), {
    games_and_subs: '{"gameAccounts":[{"localizedGameName":"Overwatch"}]}',
    classic_games: '{"classicGames":[{"localizedGameName":"Diablo II"}]}',
  });
  assert.ok(!JSON.stringify(logged).includes("Overwatch") && !JSON.stringify(logged).includes("sign-in"), "no game is logged, and no sign-in spoken of");
});

test("a Battle.net Handoff fails when the account page answers a list with something else, and no list is handed over", async () => {
  const { browser, received, tab, page } = await setUpBattleNetHandoff();
  page.responses["/api/classic-games"] = { status: 403, body: "Forbidden" };

  Object.assign(tab, { url: "https://account.battle.net/overview", status: "complete" });
  browser.tabs.onUpdated.dispatch(tab.id, { status: "complete" }, tab);
  await settle();

  assert.deepEqual(results(received), [{ type: "result", error: "failed" }]);
});
