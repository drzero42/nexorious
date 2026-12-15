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
 * @property {(context: { tab: chrome.tabs.Tab, cookieStoreId: string | undefined }) => Promise<RuleAnswer>} check
 *   Looks at the Storefront tab and its cookie store (undefined in Chrome,
 *   whose profile has one) for the sign-in.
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
  try {
    return tab.url ? new URL(tab.url) : null;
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

/** @type {StorefrontRule[]} */
const storefrontRules = [humbleBundleRule, playStationRule];

/**
 * The rule for a Storefront, if the helper has one.
 *
 * @param {string} storefront
 */
function storefrontRule(storefront) {
  return storefrontRules.find((rule) => rule.storefront === storefront);
}
