// The Storefront rules: what a Handoff opens for each Storefront and how it
// knows the user has signed in. The background loads this file; the helper
// announces the Storefronts that have a rule here.

/**
 * What a rule's check found: the value to hand over, a URL to send the
 * Storefront tab to (to a sign-in page when the user is signed out, or to the
 * Storefront's own check of the sign-in), that the Storefront answered
 * something the rule cannot hand over, which ends the Handoff as failed, or
 * nothing yet. The Handoff sends the tab to a URL at most once, so the user is
 * not pulled back while signing in.
 *
 * @typedef {{ value: string } | { navigate: string } | { failed: true } | null} RuleAnswer
 */

/**
 * @typedef {object} StorefrontRule
 * @property {string} storefront Nexorious's name for the Storefront (as in
 *   `storefronts.name`), which the page asks for a Handoff with.
 * @property {string} name The Storefront's name, shown in the approval window.
 * @property {"games"} [handsOver] What the Handoff hands over when it is not
 *   a sign-in: the list of the account's games (Battle.net, which Nexorious
 *   keeps no sign-in for). The approval window words its question by it.
 * @property {string[]} hosts The host permissions (match patterns) the rule
 *   needs; the first Handoff for the Storefront asks for them.
 * @property {(request: { signInUrl?: string }) => string | null} startUrl The
 *   URL the Storefront tab opens, from the page's request (Amazon Games and
 *   Nintendo eShop pass the sign-in URL Nexorious started); null refuses the
 *   request.
 * @property {string[]} [jsonPages] The JSON pages (match patterns) whose
 *   bodies the check needs. Firefox's JSON viewer refuses scripts, so in
 *   Firefox the Handoff reads these pages' bodies as they load in its tab.
 * @property {(context: RuleContext) => Promise<RuleAnswer>} check Looks at
 *   the Storefront tab for the value to hand over. It never throws.
 */

/**
 * What a rule's check looks at: the Storefront tab, its cookie store
 * (undefined in Chrome, whose profile has one), whether the Handoff has sent
 * the tab to a URL the rule answered and, in Firefox, the body of the page the
 * tab is on when the rule names it in `jsonPages`.
 *
 * @typedef {{ tab: chrome.tabs.Tab, cookieStoreId: string | undefined, steered: boolean, body?: string }} RuleContext
 */

/**
 * The cookies of a Storefront tab's cookie store on a domain (or a subdomain
 * of it), partitioned ones included.
 *
 * @param {string | undefined} cookieStoreId the Firefox container, undefined in Chrome
 * @param {{ name?: string, domain: string }} filter
 */
function cookiesInStore(cookieStoreId, filter) {
  return api.cookies.getAll({
    ...filter,
    ...(cookieStoreId !== undefined ? { storeId: cookieStoreId } : {}),
    partitionKey: {},
  });
}

/**
 * The tab's URL, or null when it has none the helper may read.
 *
 * @param {chrome.tabs.Tab} tab
 */
function tabUrl(tab) {
  return parseUrl(tab.url);
}

/**
 * A URL, or null when there is none or it does not parse.
 *
 * @param {string | undefined} text
 */
function parseUrl(text) {
  try {
    return text ? new URL(text) : null;
  } catch {
    return null;
  }
}

/**
 * Whether a host is the domain or a subdomain of it.
 *
 * @param {string} host
 * @param {string} domain
 */
function isOnDomain(host, domain) {
  return host === domain || host.endsWith(`.${domain}`);
}

/** Humble Bundle: the `ory_session_…` cookie, as `name=value`. */
const humbleBundleRule = /** @type {StorefrontRule} */ ({
  storefront: "humble-bundle",
  name: "Humble Bundle",
  hosts: ["https://*.humblebundle.com/*"],
  startUrl: () => "https://www.humblebundle.com/home/library",
  async check({ tab, cookieStoreId }) {
    // Wait until the user is past the sign-in page and the page has loaded.
    const url = tabUrl(tab);
    if (!url || !isOnDomain(url.hostname, "humblebundle.com") || url.pathname.startsWith("/login")) return null;
    if (tab.status !== "complete") return null;
    const sessions = (await cookiesInStore(cookieStoreId, { domain: "humblebundle.com" })).filter((cookie) =>
      cookie.name.startsWith("ory_session_"),
    );
    // The one that expires last; a session cookie (no expiry) counts as the newest.
    const expiry = (/** @type {chrome.cookies.Cookie} */ cookie) => cookie.expirationDate ?? Infinity;
    const newest = sessions.reduce(
      (/** @type {chrome.cookies.Cookie | null} */ best, cookie) => (!best || expiry(cookie) > expiry(best) ? cookie : best),
      null,
    );
    return newest ? { value: `${newest.name}=${newest.value}` } : null;
  },
});

/** The page that shows the NPSSO, which the PlayStation tab opens. */
const PLAYSTATION_SSOCOOKIE_URL = "https://ca.account.sony.com/api/v1/ssocookie";

/**
 * PlayStation: the `npsso` cookie's value. Signed out, the `ssocookie` page
 * sends the tab to www.playstation.com, where the user clicks Sign In; that
 * sign-in sets `npsso` itself.
 */
const playStationRule = /** @type {StorefrontRule} */ ({
  storefront: "playstation-store",
  name: "PlayStation",
  hosts: ["https://ca.account.sony.com/*"],
  startUrl: () => PLAYSTATION_SSOCOOKIE_URL,
  async check({ tab, cookieStoreId }) {
    const npsso = await cookiesInStore(cookieStoreId, { name: "npsso", domain: "ca.account.sony.com" });
    // Sony sets an empty npsso when a sign-in does not complete: not a sign-in.
    const signIn = npsso.find((cookie) => cookie.value !== "");
    if (signIn) return { value: signIn.value };
    // Signed out (no npsso, or an empty one), the loaded ssocookie page sends
    // the tab on to sign in. Never back to ssocookie: an empty npsso there
    // loops between the two pages.
    const url = tabUrl(tab);
    const onSsoCookie = url !== null && `${url.origin}${url.pathname}` === PLAYSTATION_SSOCOOKIE_URL;
    return onSsoCookie && tab.status === "complete" ? { navigate: "https://www.playstation.com/" } : null;
  },
});

/** Epic's redirect page for the launcher's client id, which answers JSON with an `authorizationCode` (EPIC_AUTH_URL in the SPA). */
const EPIC_REDIRECT_URL =
  "https://www.epicgames.com/id/api/redirect?clientId=34a02cf8f4414e29b15921876da36f9a&responseType=code";

/**
 * The text of a JSON page Chrome shows in the tab: Chrome puts it in a
 * `<pre>`. Null when the page cannot be read, as in Firefox, whose JSON
 * viewer refuses scripts.
 *
 * @param {number} tabId
 */
async function jsonPageText(tabId) {
  try {
    const [injection] = await api.scripting.executeScript({
      target: { tabId },
      func: () => document.querySelector("pre")?.textContent ?? null,
    });
    return typeof injection?.result === "string" ? injection.result : null;
  } catch {
    return null;
  }
}

/**
 * The value of a key in a JSON object; not found when the text is not a JSON
 * object or lacks the key.
 *
 * @param {string} text
 * @param {string} key
 * @returns {{ found: false } | { found: true, value: unknown }}
 */
function jsonField(text, key) {
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { found: false };
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed) || !(key in parsed)) return { found: false };
  return { found: true, value: parsed[key] };
}

/**
 * Epic Games Store: the `authorizationCode` in the body of Epic's
 * redirect page, which is in no cookie or URL. Signed out, the page answers
 * a null or empty code; Epic's login page brings the tab back to it.
 */
const epicRule = /** @type {StorefrontRule} */ ({
  storefront: "epic-games-store",
  name: "Epic Games Store",
  hosts: ["https://www.epicgames.com/*"],
  jsonPages: ["https://www.epicgames.com/id/api/redirect*"],
  startUrl: () => EPIC_REDIRECT_URL,
  async check({ tab, body }) {
    const url = tabUrl(tab);
    const redirect = new URL(EPIC_REDIRECT_URL);
    if (!url || url.origin !== redirect.origin || url.pathname !== redirect.pathname) return null;
    let text = body ?? null;
    if (text === null) {
      if (tab.status !== "complete" || tab.id === undefined) return null;
      text = await jsonPageText(tab.id);
      if (text === null) return null;
    }
    const code = jsonField(text, "authorizationCode");
    if (!code.found) return null;
    if (typeof code.value === "string" && code.value !== "") return { value: code.value };
    if (code.value === null || code.value === "") {
      return { navigate: `https://www.epicgames.com/id/login?redirectUrl=${encodeURIComponent(EPIC_REDIRECT_URL)}` };
    }
    return null;
  },
});

/**
 * The tab's whole URL once it is on the landing page and carries a non-empty
 * query parameter; nothing before that.
 *
 * @param {chrome.tabs.Tab} tab
 * @param {(url: URL) => boolean} isLanding whether the tab's URL is on the landing page
 * @param {string} param
 * @returns {RuleAnswer}
 */
function landingUrlWithParam(tab, isLanding, param) {
  const url = tabUrl(tab);
  if (!url || !isLanding(url) || !url.searchParams.get(param)) return null;
  return { value: url.href };
}

/** GOG's sign-in page, which lands on embed.gog.com (GOG_AUTH_URL in the SPA). */
const GOG_SIGN_IN_URL =
  "https://login.gog.com/auth?client_id=46899977096215655&redirect_uri=https%3A%2F%2Fembed.gog.com%2Fon_login_success%3Forigin%3Dclient&response_type=code&layout=client2";

/** GOG: the landing page's whole URL, whose `code` Nexorious reads. */
const gogRule = /** @type {StorefrontRule} */ ({
  storefront: "gog",
  name: "GOG",
  hosts: ["https://embed.gog.com/*"],
  startUrl: () => GOG_SIGN_IN_URL,
  check: async ({ tab }) =>
    landingUrlWithParam(tab, (url) => `${url.origin}${url.pathname}` === "https://embed.gog.com/on_login_success", "code"),
});

/**
 * Amazon Games: the landing page's whole URL, whose
 * `openid.oa2.authorization_code` Nexorious reads with the attempt it
 * started. The tab opens that attempt's sign-in URL, from the request, only
 * when it is an https URL on amazon.com.
 */
const amazonGamesRule = /** @type {StorefrontRule} */ ({
  storefront: "amazon-games",
  name: "Amazon Games",
  hosts: ["https://www.amazon.com/*"],
  startUrl({ signInUrl }) {
    const url = parseUrl(signInUrl);
    return url && url.protocol === "https:" && isOnDomain(url.hostname, "amazon.com") ? signInUrl : null;
  },
  check: async ({ tab }) =>
    landingUrlWithParam(tab, (url) => url.origin === "https://www.amazon.com", "openid.oa2.authorization_code"),
});

/** The start of the Nintendo Switch Online app's sign-in link, which a browser cannot open. */
const NINTENDO_LINK_PREFIX = "npf5c38e31cd085304b://auth";

/**
 * The link of the "Select this person" button the user clicked in the
 * Nintendo tab, from any of its frames, or null before a click or when the
 * tab cannot be read. Each check runs in every frame; the first one there
 * starts listening for a click on the button, keeps the clicked button's
 * link and stops the browser from following it, which it cannot. With
 * several people on the page, the click says which one.
 *
 * @param {number} tabId
 */
async function nintendoClickedLink(tabId) {
  let injections;
  try {
    injections = await api.scripting.executeScript({
      target: { tabId, allFrames: true },
      args: [NINTENDO_LINK_PREFIX],
      func: (/** @type {string} */ prefix) => {
        // Kept in the helper's own script world, which the page cannot see
        // and which lasts as long as the page does.
        const world = /** @type {{ nexoriousNintendo?: { clicked: string | null } }} */ (
          /** @type {unknown} */ (globalThis)
        );
        if (!world.nexoriousNintendo) {
          const state = { clicked: /** @type {string | null} */ (null) };
          world.nexoriousNintendo = state;
          window.addEventListener(
            "click",
            (event) => {
              const button = event.composedPath().find((target) => {
                const element = /** @type {Partial<Element>} */ (target);
                return typeof element.getAttribute === "function" && (element.getAttribute("href") ?? "").startsWith(prefix);
              });
              if (!button) return;
              event.preventDefault();
              event.stopImmediatePropagation();
              state.clicked = /** @type {Element} */ (button).getAttribute("href");
            },
            true,
          );
        }
        return world.nexoriousNintendo.clicked;
      },
    });
  } catch {
    return null;
  }
  const clicked = injections.map((injection) => injection.result).find((result) => typeof result === "string");
  return typeof clicked === "string" ? clicked : null;
}

/**
 * Nintendo eShop: the link of the "Select this person" button the user
 * clicks on accounts.nintendo.com, whose `session_token_code` Nexorious
 * reads with the attempt it started. The tab opens that attempt's sign-in
 * URL, from the request, only when it is an https URL on
 * accounts.nintendo.com.
 */
const nintendoEShopRule = /** @type {StorefrontRule} */ ({
  storefront: "nintendo-eshop",
  name: "Nintendo eShop",
  hosts: ["https://accounts.nintendo.com/*"],
  startUrl({ signInUrl }) {
    const url = parseUrl(signInUrl);
    return url && url.protocol === "https:" && url.hostname === "accounts.nintendo.com" ? signInUrl : null;
  },
  async check({ tab }) {
    const url = tabUrl(tab);
    if (!url || url.hostname !== "accounts.nintendo.com" || tab.status !== "complete" || tab.id === undefined) return null;
    const link = await nintendoClickedLink(tab.id);
    return link !== null && link.startsWith(NINTENDO_LINK_PREFIX) ? { value: link } : null;
  },
});

/** Steam's sign-in host, the only one the Steam rule may read. */
const STEAM_LOGIN_ORIGIN = "https://login.steampowered.com";

/**
 * Steam's own check of the browser's sign-in: it deletes a cookie it no longer
 * accepts, then sends the tab on to the store, where a signed-out user can
 * sign in.
 */
const STEAM_REFRESH_URL = `${STEAM_LOGIN_ORIGIN}/jwt/refresh?redir=${encodeURIComponent("https://store.steampowered.com/login/")}`;

/**
 * Steam: the `steamRefresh_steam` cookie's value, once Steam has checked it in
 * this tab. A cookie Steam has ended can still be in the browser, so finding
 * one is not enough. The helper cannot read the tab's URL on the store, and
 * neither on the blank page the tab opens on. So the tab starts on a page of
 * the sign-in host that sends it nowhere (its icon; its other pages redirect),
 * and the rule sends it from there to Steam's check: once the URL can no
 * longer be read, Steam has answered.
 */
const steamRule = /** @type {StorefrontRule} */ ({
  storefront: "steam",
  name: "Steam",
  hosts: [`${STEAM_LOGIN_ORIGIN}/*`],
  startUrl: () => `${STEAM_LOGIN_ORIGIN}/favicon.ico`,
  async check({ tab, cookieStoreId, steered }) {
    if (tabUrl(tab)?.origin === STEAM_LOGIN_ORIGIN) return { navigate: STEAM_REFRESH_URL };
    if (!steered) return null;
    const cookies = await cookiesInStore(cookieStoreId, { name: "steamRefresh_steam", domain: "login.steampowered.com" });
    const signIn = cookies.find((cookie) => cookie.value !== "");
    return signIn ? { value: signIn.value } : null;
  },
});

/** Battle.net's account site, the only host the Battle.net rule may read. */
const BATTLE_NET_ORIGIN = "https://account.battle.net";

/**
 * The account's two lists of games, as the Battle.net Sync takes them, asked
 * for from inside the account page so the site answers its own page. The CD
 * keys of the classic games are removed there: none leaves the tab. Null when
 * the page cannot be read; failed when a list did not answer 200 with JSON.
 * `/api/` is never asked for: it names the user's IP address.
 *
 * @param {number} tabId
 * @returns {Promise<{ games_and_subs: string, classic_games: string } | { failed: true } | null>}
 */
async function battleNetLists(tabId) {
  let injection;
  try {
    [injection] = await api.scripting.executeScript({
      target: { tabId },
      func: async () => {
        /** @param {string} path */
        const list = async (path) => {
          const response = await fetch(path, { credentials: "same-origin", headers: { Accept: "application/json" } });
          if (response.status !== 200) throw new Error("not 200");
          return JSON.parse(await response.text());
        };
        /** @type {(value: unknown) => unknown} */
        const withoutCdKeys = (value) => {
          if (Array.isArray(value)) return value.map(withoutCdKeys);
          if (typeof value !== "object" || value === null) return value;
          return Object.fromEntries(
            Object.entries(value)
              .filter(([key]) => key !== "cdKeys")
              .map(([key, inner]) => [key, withoutCdKeys(inner)]),
          );
        };
        try {
          const gamesAndSubs = await list("/api/games-and-subs");
          const classicGames = await list("/api/classic-games");
          return { games_and_subs: JSON.stringify(gamesAndSubs), classic_games: JSON.stringify(withoutCdKeys(classicGames)) };
        } catch {
          return { failed: true };
        }
      },
    });
  } catch {
    return null;
  }
  const result = /** @type {Record<string, unknown> | null | undefined} */ (injection?.result);
  if (typeof result !== "object" || result === null) return null;
  const { games_and_subs, classic_games } = result;
  if (typeof games_and_subs !== "string" || typeof classic_games !== "string") return { failed: true };
  return { games_and_subs, classic_games };
}

/**
 * Battle.net: the account's games, not a sign-in, since Nexorious may not
 * connect to Battle.net (ADR 0027). Signed out, the account page sends the
 * tab to Blizzard's sign-in on other hosts, which the helper does not see,
 * and back. The value is the two lists as one JSON object with the names the
 * Battle.net Sync takes them under.
 */
const battleNetRule = /** @type {StorefrontRule} */ ({
  storefront: "battle-net",
  name: "Battle.net",
  handsOver: "games",
  hosts: [`${BATTLE_NET_ORIGIN}/*`],
  startUrl: () => `${BATTLE_NET_ORIGIN}/overview`,
  async check({ tab }) {
    // Wait until the user is past the sign-in and the account page has loaded.
    const url = tabUrl(tab);
    if (!url || url.origin !== BATTLE_NET_ORIGIN || url.pathname.startsWith("/login")) return null;
    if (tab.status !== "complete" || tab.id === undefined) return null;
    const lists = await battleNetLists(tab.id);
    if (lists === null || "failed" in lists) return lists;
    return { value: JSON.stringify(lists) };
  },
});

/** @type {StorefrontRule[]} */
const storefrontRules = [
  humbleBundleRule,
  playStationRule,
  epicRule,
  gogRule,
  amazonGamesRule,
  nintendoEShopRule,
  steamRule,
  battleNetRule,
];

/**
 * The rule for a Storefront, if the helper has one.
 *
 * @param {string} storefront
 */
function storefrontRule(storefront) {
  return storefrontRules.find((rule) => rule.storefront === storefront);
}
