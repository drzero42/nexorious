// The Storefront rules: what a Handoff opens for each Storefront and how it
// knows the user has signed in. The background loads this file; the helper
// announces the Storefronts that have a rule here.

/**
 * What a rule's check found: the sign-in value, a URL to send the Storefront
 * tab to (to a sign-in page when the user is signed out), or nothing yet. The
 * Handoff sends the tab to a URL at most once, so the user is not pulled back
 * while signing in.
 *
 * @typedef {{ value: string } | { navigate: string } | null} RuleAnswer
 */

/**
 * @typedef {object} StorefrontRule
 * @property {string} storefront Nexorious's name for the Storefront (as in
 *   `storefronts.name`), which the page asks for a Handoff with.
 * @property {string} name The Storefront's name, shown in the approval window.
 * @property {string[]} hosts The host permissions (match patterns) the rule
 *   needs; the first Handoff for the Storefront asks for them.
 * @property {(request: { signInUrl?: string }) => string | null} startUrl The
 *   URL the Storefront tab opens, from the page's request (Amazon Games passes
 *   the sign-in URL Nexorious started); null refuses the request.
 * @property {string[]} [jsonPages] The JSON pages (match patterns) whose
 *   bodies the check needs. Firefox's JSON viewer refuses scripts, so in
 *   Firefox the Handoff reads these pages' bodies as they load in its tab.
 * @property {(context: RuleContext) => Promise<RuleAnswer>} check Looks at
 *   the Storefront tab for the sign-in. It never throws.
 */

/**
 * What a rule's check looks at: the Storefront tab, its cookie store
 * (undefined in Chrome, whose profile has one) and, in Firefox, the body of
 * the page the tab is on when the rule names it in `jsonPages`.
 *
 * @typedef {{ tab: chrome.tabs.Tab, cookieStoreId: string | undefined, body?: string }} RuleContext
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

/** legendary's redirect page, which answers JSON with an `authorizationCode` (EPIC_AUTH_URL in the SPA). */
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
 * Epic Games Store: the `authorizationCode` in the body of legendary's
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

/** The scheme of the Nintendo Switch Online app's sign-in link, which a browser cannot open. */
const NINTENDO_LINK_PREFIX = "npf5c38e31cd085304b://auth";

/**
 * What a Nintendo page frame reports: the link of the "Select this person"
 * button the user clicked, if any, and (for the prototype, #2044) how many
 * such links it holds, its open shadow roots, whether its HTML names the
 * scheme at all, and whether this check is the one that started listening
 * for the click.
 *
 * @typedef {{ clicked: string | null, links: number, shadowRoots: number, schemeInHtml: boolean, listenedNow: boolean }} NintendoFrame
 */

/**
 * The Nintendo page, read in every frame of its tab: each frame listens for
 * a click on a "Select this person" button (from the first check on), keeps
 * the clicked button's link and stops the browser from opening it. With
 * several people on the page, the user's click says which one. Null when no
 * frame can be read.
 *
 * @param {number} tabId
 * @returns {Promise<{ clicked: string | null, frames: number, links: number, shadowRoots: number, schemeInHtml: boolean, listenedNow: boolean } | null>}
 */
async function nintendoPage(tabId) {
  let injections;
  try {
    injections = await api.scripting.executeScript({
      target: { tabId, allFrames: true },
      func: () => {
        const prefix = "npf5c38e31cd085304b://auth";
        // Kept in the helper's own script world, which the page cannot see
        // and which lasts as long as the page does.
        const world = /** @type {{ nexoriousNintendo?: { clicked: string | null } }} */ (
          /** @type {unknown} */ (globalThis)
        );
        let listenedNow = false;
        if (!world.nexoriousNintendo) {
          const state = { clicked: /** @type {string | null} */ (null) };
          world.nexoriousNintendo = state;
          listenedNow = true;
          window.addEventListener(
            "click",
            (event) => {
              const button = event.composedPath().find((target) => {
                const element = /** @type {Partial<Element>} */ (target);
                return typeof element.getAttribute === "function" && (element.getAttribute("href") ?? "").startsWith(prefix);
              });
              if (!button) return;
              // The browser cannot open the link; keep it instead.
              event.preventDefault();
              event.stopImmediatePropagation();
              state.clicked = /** @type {Element} */ (button).getAttribute("href");
            },
            true,
          );
        }
        /** @type {(Document | ShadowRoot)[]} */
        const roots = [document];
        let links = 0;
        for (let i = 0; i < roots.length; i += 1) {
          const root = roots[i];
          links += root.querySelectorAll(`a[href^="${prefix}"]`).length;
          for (const element of Array.from(root.querySelectorAll("*"))) {
            if (element.shadowRoot) roots.push(element.shadowRoot);
          }
        }
        const scheme = prefix.slice(0, prefix.indexOf(":"));
        return {
          clicked: world.nexoriousNintendo.clicked,
          links,
          shadowRoots: roots.length - 1,
          schemeInHtml: document.documentElement.outerHTML.includes(scheme),
          listenedNow,
        };
      },
    });
  } catch {
    return null;
  }
  const frames = /** @type {NintendoFrame[]} */ (
    injections.map((injection) => injection.result).filter((result) => result && typeof result === "object")
  );
  if (frames.length === 0) return null;
  const sum = (/** @type {(frame: NintendoFrame) => number} */ count) =>
    frames.reduce((total, frame) => total + count(frame), 0);
  return {
    clicked: frames.find((frame) => typeof frame.clicked === "string")?.clicked ?? null,
    frames: frames.length,
    links: sum((frame) => frame.links),
    shadowRoots: sum((frame) => frame.shadowRoots),
    schemeInHtml: frames.some((frame) => frame.schemeInHtml === true),
    listenedNow: frames.some((frame) => frame.listenedNow === true),
  };
}

/**
 * Nintendo eShop (prototype, #2044): the link of the "Select this person"
 * button the user clicks on accounts.nintendo.com. The tab opens the
 * attempt's sign-in URL, from the request, only when it is an https URL on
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
    const page = await nintendoPage(tab.id);
    if (page === null) {
      console.info("nintendo-eshop prototype: the page could not be read", url.pathname);
      return null;
    }
    // Never the link itself: only where and how many.
    const seen = {
      path: url.pathname,
      frames: page.frames,
      links: page.links,
      shadowRoots: page.shadowRoots,
      schemeInHtml: page.schemeInHtml,
      listenedNow: page.listenedNow,
    };
    if (typeof page.clicked === "string" && page.clicked.startsWith(NINTENDO_LINK_PREFIX)) {
      console.info("nintendo-eshop prototype: the user clicked a link", seen);
      return { value: page.clicked };
    }
    console.info("nintendo-eshop prototype: no click yet", seen);
    return null;
  },
});

/** @type {StorefrontRule[]} */
const storefrontRules = [humbleBundleRule, playStationRule, epicRule, gogRule, amazonGamesRule, nintendoEShopRule];

/**
 * The rule for a Storefront, if the helper has one.
 *
 * @param {string} storefront
 */
function storefrontRule(storefront) {
  return storefrontRules.find((rule) => rule.storefront === storefront);
}
