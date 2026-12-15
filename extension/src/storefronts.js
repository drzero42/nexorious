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

/** @type {StorefrontRule[]} */
const storefrontRules = [];

/**
 * The rule for a Storefront, if the helper has one.
 *
 * @param {string} storefront
 */
function storefrontRule(storefront) {
  return storefrontRules.find((rule) => rule.storefront === storefront);
}
