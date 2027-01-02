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
   * @param {string | undefined} url undefined on a page the helper may not read
   * @param {{ status?: string, cookieStoreId?: string, body?: string, steered?: boolean }} [options]
   *   `body` is the page's body as the Handoff reads it in Firefox; `steered` whether the
   *   Handoff has sent the tab to a URL of the rule's
   */
  const check = async (url, { status = "complete", cookieStoreId, body, steered = false } = {}) => {
    const tab = /** @type {chrome.tabs.Tab} */ (/** @type {unknown} */ ({ id: 100, url, status }));
    const answer = await rule.check({ tab, cookieStoreId, steered, ...(body !== undefined ? { body } : {}) });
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

const EPIC_REDIRECT = "https://www.epicgames.com/id/api/redirect?clientId=34a02cf8f4414e29b15921876da36f9a&responseType=code";
const EPIC_LOGIN = `https://www.epicgames.com/id/login?redirectUrl=${encodeURIComponent(EPIC_REDIRECT)}`;

/** @param {unknown} authorizationCode */
function epicBody(authorizationCode) {
  return JSON.stringify({ warning: "Do not share this code with any 3rd party service.", redirectUrl: "https://localhost/launcher/authorized", authorizationCode, exchangeCode: null, sid: null });
}

test("Epic opens its redirect page, names it as a JSON page, and asks for www.epicgames.com", () => {
  const { rule } = setUp("epic-games-store");
  assert.equal(rule.startUrl({}), EPIC_REDIRECT);
  assert.deepEqual([...(rule.jsonPages ?? [])], ["https://www.epicgames.com/id/api/redirect*"]);
  assert.deepEqual([...rule.hosts], ["https://www.epicgames.com/*"]);
});

test("Epic, signed in, hands over the authorizationCode from the redirect page's body (Firefox)", async () => {
  const { browser, check } = setUp("epic-games-store");
  assert.deepEqual(await check(EPIC_REDIRECT, { body: epicBody("c0de") }), { value: "c0de" });
  assert.deepEqual(await check(EPIC_REDIRECT, { status: "loading", body: epicBody("c0de") }), { value: "c0de" }, "a read body does not wait for the load");
  assert.deepEqual(browser.scripting.injected, [], "nothing is injected when the body is known");
});

test("Epic, signed in, reads the redirect page's <pre> in Chrome", async () => {
  const { browser, check } = setUp("epic-games-store");
  browser.scripting.pages.set(100, { pre: epicBody("chr0me") });
  assert.deepEqual(await check(EPIC_REDIRECT), { value: "chr0me" });
  assert.equal(await check(EPIC_REDIRECT, { status: "loading" }), null, "it waits for the page to load");
});

test("Epic, signed out, sends the tab to sign in with the redirect page to come back to", async () => {
  const { browser, check } = setUp("epic-games-store");
  assert.deepEqual(await check(EPIC_REDIRECT, { body: epicBody(null) }), { navigate: EPIC_LOGIN });
  assert.deepEqual(await check(EPIC_REDIRECT, { body: epicBody("") }), { navigate: EPIC_LOGIN });
  browser.scripting.pages.set(100, { pre: epicBody(null) });
  assert.deepEqual(await check(EPIC_REDIRECT), { navigate: EPIC_LOGIN }, "Chrome");
});

test("Epic waits on the login page, on a page that is not JSON, and when the page cannot be read", async () => {
  const { browser, check } = setUp("epic-games-store");
  browser.scripting.pages.set(100, { pre: epicBody("c0de") });
  assert.equal(await check(EPIC_LOGIN), null, "on the login page");
  assert.equal(await check("https://www.epicgames.com/id/api/redirectother", { body: epicBody("c0de") }), null, "another page");
  assert.equal(await check("about:blank"), null, "the tab has not loaded the start URL");
  assert.equal(await check(EPIC_REDIRECT, { body: "<html>Access denied</html>" }), null, "an HTML body");
  assert.equal(await check(EPIC_REDIRECT, { body: "[1, 2]" }), null, "JSON that is not an object");
  assert.equal(await check(EPIC_REDIRECT, { body: JSON.stringify({ errorCode: "errors.com.epicgames.common.throttled" }) }), null, "JSON without authorizationCode");
  assert.equal(await check(EPIC_REDIRECT, { body: epicBody(42) }), null, "a code that is not a string");

  browser.scripting.pages.set(100, {});
  assert.equal(await check(EPIC_REDIRECT), null, "no <pre>");
  browser.scripting.pages.delete(100);
  assert.equal(await check(EPIC_REDIRECT), null, "the page refuses the script, as Firefox's JSON viewer does");
});

const GOG_SIGN_IN =
  "https://login.gog.com/auth?client_id=46899977096215655&redirect_uri=https%3A%2F%2Fembed.gog.com%2Fon_login_success%3Forigin%3Dclient&response_type=code&layout=client2";
const GOG_LANDING = "https://embed.gog.com/on_login_success?origin=client&code=g0gc0de";

test("GOG opens GOG's sign-in page and asks for the landing host", () => {
  const { rule } = setUp("gog");
  assert.equal(rule.startUrl({}), GOG_SIGN_IN);
  assert.deepEqual([...rule.hosts], ["https://embed.gog.com/*"]);
});

test("GOG hands over the whole landing URL once it carries a code, and reads no cookie", async () => {
  const { browser, check } = setUp("gog");
  assert.equal(await check(GOG_SIGN_IN), null, "still on the sign-in page");
  assert.equal(await check("https://embed.gog.com/on_login_success?origin=client"), null, "no code");
  assert.equal(await check("https://embed.gog.com/on_login_success?origin=client&code="), null, "an empty code");
  assert.equal(await check("https://embed.gog.com/other?code=g0gc0de"), null, "another page");
  assert.equal(await check("https://embed.gog.com.example.org/on_login_success?code=g0gc0de"), null, "another host");
  assert.deepEqual(await check(GOG_LANDING), { value: GOG_LANDING });
  assert.deepEqual(browser.cookies.queried, []);
});

const AMAZON_LANDING = "https://www.amazon.com/?openid.oa2.authorization_code=ANc0de&openid.mode=id_res";

test("Amazon Games opens the request's sign-in URL only when it is https on amazon.com or a subdomain", () => {
  const { rule } = setUp("amazon-games");
  assert.deepEqual([...rule.hosts], ["https://www.amazon.com/*"]);
  assert.equal(rule.startUrl({ signInUrl: "https://amazon.com/ap/signin?x=1" }), "https://amazon.com/ap/signin?x=1");
  assert.equal(rule.startUrl({ signInUrl: "https://www.amazon.com/ap/signin?x=1" }), "https://www.amazon.com/ap/signin?x=1");

  assert.equal(rule.startUrl({}), null, "no sign-in URL");
  assert.equal(rule.startUrl({ signInUrl: "http://www.amazon.com/ap/signin" }), null, "http");
  assert.equal(rule.startUrl({ signInUrl: "not a url" }), null, "not a URL");
  assert.equal(rule.startUrl({ signInUrl: "https://amazon.com.example.org/ap/signin" }), null, "amazon.com.example.org");
  assert.equal(rule.startUrl({ signInUrl: "https://evilamazon.com/ap/signin" }), null, "evilamazon.com");
});

test("Amazon Games hands over the whole landing URL once it carries an authorization code, and reads no cookie", async () => {
  const { browser, check } = setUp("amazon-games");
  assert.equal(await check("https://www.amazon.com/ap/signin?x=1"), null, "still signing in");
  assert.equal(await check("https://www.amazon.com/?openid.mode=cancel"), null, "no code");
  assert.equal(await check("https://www.amazon.com/?openid.oa2.authorization_code="), null, "an empty code");
  assert.equal(await check("https://amazon.com.example.org/?openid.oa2.authorization_code=ANc0de"), null, "another host");
  assert.deepEqual(await check(AMAZON_LANDING), { value: AMAZON_LANDING });
  const elsewhere = "https://www.amazon.com/ap/maplanding?openid.oa2.authorization_code=ANc0de";
  assert.deepEqual(await check(elsewhere), { value: elsewhere }, "any page on www.amazon.com");
  assert.deepEqual(browser.cookies.queried, []);
});

const NINTENDO_SIGN_IN = "https://accounts.nintendo.com/connect/1.0.0/authorize?state=x&session_token_code_challenge=y";
const NINTENDO_LINK = "npf5c38e31cd085304b://auth#session_token_code=c0de&state=x&session_state=z";

test("Nintendo eShop opens the request's sign-in URL only when it is https on accounts.nintendo.com", () => {
  const { rule } = setUp("nintendo-eshop");
  assert.deepEqual([...rule.hosts], ["https://accounts.nintendo.com/*"]);
  assert.equal(rule.startUrl({ signInUrl: NINTENDO_SIGN_IN }), NINTENDO_SIGN_IN);
  assert.equal(rule.startUrl({}), null, "no sign-in URL");
  assert.equal(rule.startUrl({ signInUrl: "http://accounts.nintendo.com/connect" }), null, "http");
  assert.equal(rule.startUrl({ signInUrl: "https://nintendo.com/connect" }), null, "another host on nintendo.com");
  assert.equal(rule.startUrl({ signInUrl: "https://accounts.nintendo.com.example.org/connect" }), null, "a lookalike host");
});

test("Nintendo eShop hands over the link of the Select this person button the user clicks, and stops the browser opening it", async () => {
  const { browser, check } = setUp("nintendo-eshop");
  browser.scripting.pages.set(100, {});
  assert.equal(await check(NINTENDO_SIGN_IN), null, "nothing before a click");
  assert.equal(browser.scripting.click(100, "https://www.nintendo.com/"), false, "another link is left alone");
  assert.equal(await check(NINTENDO_SIGN_IN), null);
  assert.equal(browser.scripting.click(100, NINTENDO_LINK), true, "the browser does not try to open the link");
  assert.deepEqual(await check(NINTENDO_SIGN_IN), { value: NINTENDO_LINK });
});

test("Nintendo eShop listens for the click once per page, however often it checks", async () => {
  const { browser, check } = setUp("nintendo-eshop");
  browser.scripting.pages.set(100, {});
  await check(NINTENDO_SIGN_IN);
  await check(NINTENDO_SIGN_IN);
  assert.equal(browser.scripting.pages.get(100)?.listeners?.length, 1);
});

test("Nintendo eShop waits while the page loads, on another host, or when the page cannot be read", async () => {
  const { browser, check } = setUp("nintendo-eshop");
  browser.scripting.pages.set(100, {});
  assert.equal(await check(NINTENDO_SIGN_IN, { status: "loading" }), null, "loading");
  assert.equal(await check("https://accounts.nintendo.com.example.org/connect"), null, "another host");
  assert.equal(browser.scripting.pages.get(100)?.listeners, undefined, "no listener on a page it does not read");
  browser.scripting.pages.delete(100);
  assert.equal(await check(NINTENDO_SIGN_IN), null, "unreadable");
});

test("no rule logs a sign-in value", async () => {
  for (const storefront of ["humble-bundle", "playstation-store", "epic-games-store", "gog", "amazon-games", "nintendo-eshop"]) {
    const { browser, check, logged } = setUp(storefront);
    browser.cookies.jar.push(
      { name: "ory_session_abc", value: "s3cret", domain: ".humblebundle.com" },
      { name: "npsso", value: "s3cret", domain: "ca.account.sony.com" },
    );
    browser.scripting.pages.set(100, { pre: epicBody("s3cret") });
    await check(HUMBLE_LIBRARY);
    await check(SSOCOOKIE);
    await check(EPIC_REDIRECT);
    await check(EPIC_REDIRECT, { body: epicBody("s3cret") });
    await check("https://embed.gog.com/on_login_success?origin=client&code=s3cret");
    await check("https://www.amazon.com/?openid.oa2.authorization_code=s3cret");
    browser.scripting.pages.set(100, {});
    await check(NINTENDO_SIGN_IN);
    browser.scripting.click(100, "npf5c38e31cd085304b://auth#session_token_code=s3cret");
    await check(NINTENDO_SIGN_IN);
    assert.ok(!JSON.stringify(logged).includes("s3cret"), storefront);
  }
});

const STEAM_START = "https://login.steampowered.com/favicon.ico";
const STEAM_REFRESH = "https://login.steampowered.com/jwt/refresh?redir=https%3A%2F%2Fstore.steampowered.com%2Flogin%2F";
const STEAM_COOKIE = { name: "steamRefresh_steam", value: "76561198012345678%7C%7Ca.b.c", domain: "login.steampowered.com" };

test("Steam asks for login.steampowered.com only, and sends the tab from its start page to Steam's own check", async () => {
  const { browser, rule, check } = setUp("steam");
  assert.deepEqual([...rule.hosts], ["https://login.steampowered.com/*"]);
  assert.equal(rule.startUrl({}), STEAM_START);
  browser.cookies.jar.push(STEAM_COOKIE);

  assert.equal(await check(undefined), null, "the blank page the tab opens on");
  assert.deepEqual(await check(STEAM_START), { navigate: STEAM_REFRESH });
});

test("Steam hands over the cookie as the browser holds it, only once the check has sent the tab off the sign-in host", async () => {
  const { browser, check } = setUp("steam");
  browser.cookies.jar.push(STEAM_COOKIE);

  for (const url of [STEAM_START, STEAM_REFRESH]) {
    const answer = await check(url, { steered: true });
    assert.ok(!answer || !("value" in answer), `not on ${url}`);
  }
  assert.deepEqual(await check(undefined, { steered: true }), { value: STEAM_COOKIE.value });
});

test("Steam waits when the user is signed out or did not stay signed in, and looks only in the Handoff's cookie store", async () => {
  const { browser, check } = setUp("steam");
  const signedOut = { steered: true, cookieStoreId: "firefox-container-2" };
  browser.cookies.jar.push({ ...STEAM_COOKIE, storeId: "firefox-default" });
  assert.equal(await check(undefined, signedOut), null);

  browser.cookies.jar.push({ ...STEAM_COOKIE, value: "", storeId: "firefox-container-2" });
  assert.equal(await check(undefined, signedOut), null, "an empty cookie is no sign-in");

  browser.cookies.jar.push({ ...STEAM_COOKIE, value: "new", storeId: "firefox-container-2" });
  assert.deepEqual(await check(undefined, signedOut), { value: "new" });
});

const BATTLE_NET_OVERVIEW = "https://account.battle.net/overview";
const GAMES_AND_SUBS = JSON.stringify({ gameAccounts: [{ titleId: 5272175, localizedGameName: "Overwatch" }] });
const CLASSIC_GAMES = JSON.stringify({
  classicGames: [
    { localizedGameName: "Diablo II", cdKeys: ["ABCD-s3cret"] },
    { localizedGameName: "Warcraft III", expansions: [{ localizedGameName: "The Frozen Throne", cdKeys: ["EFGH-s3cret"] }] },
  ],
});

/** A signed-in Battle.net account page in tab 100, answering its two lists. */
function battleNetPage(responses = {}) {
  return {
    responses: {
      "/api/games-and-subs": { status: 200, body: GAMES_AND_SUBS },
      "/api/classic-games": { status: 200, body: CLASSIC_GAMES },
      ...responses,
    },
  };
}

test("Battle.net opens the account page, asks for account.battle.net only, and hands over a list of games", () => {
  const { rule } = setUp("battle-net");
  assert.equal(rule.startUrl({}), BATTLE_NET_OVERVIEW);
  assert.deepEqual([...rule.hosts], ["https://account.battle.net/*"]);
  assert.equal(rule.handsOver, "games");
});

test("Battle.net hands over both lists, read from inside the account page, in the shape the Sync takes", async () => {
  const { browser, check } = setUp("battle-net");
  browser.scripting.pages.set(100, battleNetPage());

  const answer = await check(BATTLE_NET_OVERVIEW);

  const handedOver = JSON.parse(answer.value);
  assert.deepEqual(Object.keys(handedOver).sort(), ["classic_games", "games_and_subs"]);
  assert.deepEqual(JSON.parse(handedOver.games_and_subs), JSON.parse(GAMES_AND_SUBS));
  assert.deepEqual(browser.scripting.pages.get(100)?.fetched, ["/api/games-and-subs", "/api/classic-games"]);
});

test("Battle.net removes every CD key inside the tab and keeps the rest of the classic games", async () => {
  const { browser, check, logged } = setUp("battle-net");
  browser.scripting.pages.set(100, battleNetPage());

  const answer = await check(BATTLE_NET_OVERVIEW);

  assert.ok(!answer.value.includes("cdKeys") && !answer.value.includes("s3cret"), "no CD key in the value");
  assert.deepEqual(JSON.parse(JSON.parse(answer.value).classic_games), {
    classicGames: [
      { localizedGameName: "Diablo II" },
      { localizedGameName: "Warcraft III", expansions: [{ localizedGameName: "The Frozen Throne" }] },
    ],
  });
  assert.ok(!JSON.stringify(logged).includes("Overwatch"), "no game is logged");
});

test("Battle.net reads nothing while the tab is off account.battle.net, on /login, loading, or unreadable", async () => {
  const { browser, check } = setUp("battle-net");
  browser.scripting.pages.set(100, battleNetPage());
  assert.equal(await check(undefined), null, "a sign-in page the helper may not read");
  assert.equal(await check("https://eu.account.battle.net/login/en/"), null, "another host");
  assert.equal(await check("https://account.battle.net.example.org/overview"), null, "a lookalike host");
  assert.equal(await check("https://account.battle.net/login/en/?ref=overview"), null, "on /login");
  assert.equal(await check(BATTLE_NET_OVERVIEW, { status: "loading" }), null, "still loading");
  assert.equal(browser.scripting.pages.get(100)?.fetched, undefined, "nothing was requested");

  browser.scripting.pages.delete(100);
  assert.equal(await check(BATTLE_NET_OVERVIEW), null, "unreadable");
});

test("Battle.net fails, and hands nothing over, when a list does not answer 200 with JSON", async () => {
  const cases = {
    "a list answers 401": { "/api/classic-games": { status: 401, body: "{}" } },
    "a list answers a sign-in page": { "/api/games-and-subs": { status: 200, body: "<html>Log in</html>" } },
    "a list does not answer": { "/api/classic-games": undefined },
  };
  for (const [name, responses] of Object.entries(cases)) {
    const { browser, check } = setUp("battle-net");
    browser.scripting.pages.set(100, battleNetPage(responses));
    assert.deepEqual(await check(BATTLE_NET_OVERVIEW), { failed: true }, name);
  }
});

test("Battle.net never asks for /api/, which names the user's IP address", async () => {
  const { browser, check } = setUp("battle-net");
  browser.scripting.pages.set(100, battleNetPage({ "/api/": { status: 200, body: "{}" } }));
  await check(BATTLE_NET_OVERVIEW);
  assert.ok(!browser.scripting.pages.get(100)?.fetched?.includes("/api/"));
});
