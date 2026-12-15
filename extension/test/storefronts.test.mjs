// The Storefront rules, each checked against a Storefront tab and a fake
// cookie store, as a Handoff checks them.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createFakeBrowser } from "./fake-browser.mjs";
import { loadScripts } from "./load-scripts.mjs";

/**
 * The rules loaded against a fresh fake browser, and a way to check one.
 *
 * @param {string} storefront
 */
function setUp(storefront) {
  const browser = createFakeBrowser();
  /** @type {unknown[][]} */
  const logged = [];
  const record = (/** @type {unknown[]} */ ...args) => logged.push(args);
  const console = { log: record, info: record, warn: record, error: record, debug: record };
  const evaluate = loadScripts(["browser-api.js", "storefronts.js"], { browser, URL, console });
  const rule = /** @type {StorefrontRule} */ (evaluate(`storefrontRule(${JSON.stringify(storefront)})`));
  assert.ok(rule, `a rule for ${storefront}`);
  /**
   * Checks the rule with the Storefront tab on a URL; the answer is copied
   * out of the scripts' realm, so it compares with plain objects.
   *
   * @param {string} url
   * @param {{ status?: string, cookieStoreId?: string }} [options]
   */
  const check = async (url, { status = "complete", cookieStoreId } = {}) => {
    const tab = /** @type {chrome.tabs.Tab} */ (/** @type {unknown} */ ({ id: 100, url, status }));
    const answer = await rule.check({ tab, cookieStoreId });
    return answer === null ? null : JSON.parse(JSON.stringify(answer));
  };
  return { browser, rule, check, logged };
}

const HUMBLE_LIBRARY = "https://www.humblebundle.com/home/library";

test("Humble Bundle opens the library and hands over the ory_session cookie once the user is signed in", async () => {
  const { browser, rule, check } = setUp("humble-bundle");
  assert.equal(rule.startUrl({}), HUMBLE_LIBRARY);
  browser.cookies.jar.push(
    { name: "ory_session_abc", value: "s3cret", domain: ".humblebundle.com", expirationDate: 2000000000 },
    { name: "csrf_cookie", value: "other", domain: ".humblebundle.com" },
  );

  assert.deepEqual(await check(HUMBLE_LIBRARY), { value: "ory_session_abc=s3cret" });
});

test("Humble Bundle waits while the tab is on the sign-in page, still loading, or has no ory_session cookie", async () => {
  const { browser, check } = setUp("humble-bundle");
  assert.equal(await check(HUMBLE_LIBRARY), null, "no ory_session cookie yet");

  browser.cookies.jar.push({ name: "ory_session_abc", value: "s3cret", domain: ".humblebundle.com" });
  assert.equal(await check("https://www.humblebundle.com/login?goto=%2Fhome%2Flibrary"), null, "on /login");
  assert.equal(await check(HUMBLE_LIBRARY, { status: "loading" }), null, "still loading");
  assert.equal(await check("https://accounts.example/humblebundle.com"), null, "not on a Humble page");
});

test("Humble Bundle takes the ory_session cookie that expires last, and a session cookie counts as the newest", async () => {
  const { browser, check } = setUp("humble-bundle");
  browser.cookies.jar.push(
    { name: "ory_session_old", value: "a", domain: ".humblebundle.com", expirationDate: 1900000000 },
    { name: "ory_session_new", value: "b", domain: ".humblebundle.com", expirationDate: 2000000000 },
    { name: "ory_session_mid", value: "c", domain: ".humblebundle.com", expirationDate: 1950000000 },
  );
  assert.deepEqual(await check(HUMBLE_LIBRARY), { value: "ory_session_new=b" });

  browser.cookies.jar.push({ name: "ory_session_live", value: "d", domain: "www.humblebundle.com" });
  assert.deepEqual(await check(HUMBLE_LIBRARY), { value: "ory_session_live=d" });
});

test("Humble Bundle reads the Handoff's cookie store, partitioned cookies included", async () => {
  const { browser, check } = setUp("humble-bundle");
  browser.cookies.jar.push(
    { name: "ory_session_default", value: "x", domain: ".humblebundle.com", storeId: "firefox-default" },
    {
      name: "ory_session_container",
      value: "y",
      domain: ".humblebundle.com",
      storeId: "firefox-container-2",
      partitionKey: { topLevelSite: "https://humblebundle.com" },
    },
  );
  assert.deepEqual(await check(HUMBLE_LIBRARY, { cookieStoreId: "firefox-container-2" }), { value: "ory_session_container=y" });
  assert.deepEqual(browser.cookies.queried.at(-1), { domain: "humblebundle.com", storeId: "firefox-container-2", partitionKey: {} });
});

const SSOCOOKIE = "https://ca.account.sony.com/api/v1/ssocookie";
const PLAYSTATION_HOME = "https://www.playstation.com/";

test("PlayStation opens the ssocookie page and hands over a non-empty npsso at once, on whatever page the tab is", async () => {
  const { browser, rule, check } = setUp("playstation-store");
  assert.equal(rule.startUrl({}), SSOCOOKIE);
  browser.cookies.jar.push({ name: "npsso", value: "n9ss0", domain: "ca.account.sony.com" });

  assert.deepEqual(await check(SSOCOOKIE, { status: "loading" }), { value: "n9ss0" });
  assert.deepEqual(await check("https://my.account.sony.com/central/signin/"), { value: "n9ss0" });
});

test("PlayStation, signed out, sends the tab from the loaded ssocookie page to www.playstation.com", async () => {
  const { check } = setUp("playstation-store");
  assert.equal(await check(SSOCOOKIE, { status: "loading" }), null, "the page is still loading");
  assert.deepEqual(await check(SSOCOOKIE), { navigate: PLAYSTATION_HOME });
  assert.equal(await check(PLAYSTATION_HOME), null, "never sent back to ssocookie");
});

test("PlayStation treats an empty npsso as signed out: it waits, and only the loaded ssocookie page sends the tab on", async () => {
  const { browser, check } = setUp("playstation-store");
  browser.cookies.jar.push({ name: "npsso", value: "", domain: "ca.account.sony.com" });
  assert.equal(await check(SSOCOOKIE, { status: "loading" }), null);
  assert.equal(await check(PLAYSTATION_HOME), null, "never back to ssocookie");
  assert.deepEqual(await check(SSOCOOKIE), { navigate: PLAYSTATION_HOME }, "Sony sets an empty npsso on invalid_grant");
});

test("PlayStation hands over the npsso that appears after the sign-in on www.playstation.com, from the Handoff's cookie store", async () => {
  const { browser, check } = setUp("playstation-store");
  assert.equal(await check(PLAYSTATION_HOME, { cookieStoreId: "firefox-container-2" }), null);

  browser.cookies.jar.push(
    { name: "npsso", value: "elsewhere", domain: "ca.account.sony.com", storeId: "firefox-default" },
    { name: "npsso", value: "n9ss0", domain: "ca.account.sony.com", storeId: "firefox-container-2", partitionKey: {} },
  );
  assert.deepEqual(await check(PLAYSTATION_HOME, { cookieStoreId: "firefox-container-2" }), { value: "n9ss0" });
  assert.deepEqual(browser.cookies.queried.at(-1), {
    name: "npsso",
    domain: "ca.account.sony.com",
    storeId: "firefox-container-2",
    partitionKey: {},
  });
});

test("no rule logs a sign-in value", async () => {
  for (const storefront of ["humble-bundle", "playstation-store"]) {
    const { browser, check, logged } = setUp(storefront);
    browser.cookies.jar.push(
      { name: "ory_session_abc", value: "s3cret", domain: ".humblebundle.com" },
      { name: "npsso", value: "s3cret", domain: "ca.account.sony.com" },
    );
    await check(HUMBLE_LIBRARY);
    await check(SSOCOOKIE);
    assert.ok(!JSON.stringify(logged).includes("s3cret"), storefront);
  }
});
