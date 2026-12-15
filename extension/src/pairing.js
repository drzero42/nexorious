// Pairings: the Nexorious origins the user lets ask the helper for Handoffs.
// The background, the popup and the options page load this file after
// browser-api.js.
//
// A Pairing is an exact origin (scheme, host, port). A normal Pairing lives in
// storage.local and applies in every tab. A Pairing made in a private window
// lives in storage.session and applies only in private tabs; the helper forgets
// it when the last private window closes.

/**
 * The origin a typed URL pairs, or null unless it is an http or https URL.
 *
 * @param {string} text
 * @returns {string | null}
 */
function pairingOrigin(text) {
  let url;
  try {
    url = new URL(text.trim());
  } catch {
    return null;
  }
  return url.protocol === "http:" || url.protocol === "https:" ? url.origin : null;
}

/**
 * The match pattern for an origin's host. A match pattern has no port, so it
 * covers every port on the host; the background checks the exact origin.
 * Host permissions and content script registrations are held per pattern.
 *
 * @param {string} origin
 */
function hostPattern(origin) {
  const { protocol, hostname } = new URL(origin);
  return `${protocol}//${hostname}/*`;
}

/** The ids of content script registrations for a host pattern start with this. */
const PAIRING_SCRIPT_PREFIX = "pairing:";

/** The files the content script runs, in order. */
const CONTENT_SCRIPT_FILES = ["browser-api.js", "content.js"];

/** @typedef {{ normal: string[], private: string[] }} Pairings */

/** @returns {Promise<Pairings>} */
async function loadPairings() {
  const [{ pairings = [] }, { privatePairings = [] }] = await Promise.all([
    api.storage.local.get("pairings"),
    api.storage.session.get("privatePairings"),
  ]);
  return { normal: /** @type {string[]} */ (pairings), private: /** @type {string[]} */ (privatePairings) };
}

/** @param {Pairings} pairings */
async function storePairings(pairings) {
  await Promise.all([
    api.storage.local.set({ pairings: pairings.normal }),
    api.storage.session.set({ privatePairings: pairings.private }),
  ]);
}

/**
 * Whether an origin is paired for a tab: a normal Pairing applies in every
 * tab, a private one only in a private tab (`tab.incognito`).
 *
 * @param {string} origin
 * @param {boolean} incognito
 */
async function isPaired(origin, incognito) {
  const pairings = await loadPairings();
  return pairings.normal.includes(origin) || (incognito && pairings.private.includes(origin));
}

/**
 * Pairs an origin once the user has granted host permission for it. A Pairing
 * made in a private tab is private; one made in a normal tab is normal and
 * replaces a private Pairing of the same origin.
 *
 * @param {string} origin
 * @param {boolean} incognito
 */
async function pairOrigin(origin, incognito) {
  const pairings = await loadPairings();
  if (!pairings.normal.includes(origin)) {
    if (incognito) {
      if (!pairings.private.includes(origin)) pairings.private.push(origin);
    } else {
      pairings.normal.push(origin);
      pairings.private = pairings.private.filter((paired) => paired !== origin);
    }
    await storePairings(pairings);
  }
  await startContentScript(origin);
}

/**
 * Registers the content script for an origin's host, unless it is already,
 * and runs it in the origin's open tabs: a registration applies only to pages
 * loaded after it.
 *
 * @param {string} origin
 */
async function startContentScript(origin) {
  const pattern = hostPattern(origin);
  const id = PAIRING_SCRIPT_PREFIX + pattern;
  const [registered] = await api.scripting.getRegisteredContentScripts({ ids: [id] });
  if (!registered) {
    await api.scripting.registerContentScripts([
      { id, matches: [pattern], js: CONTENT_SCRIPT_FILES, runAt: "document_idle" },
    ]);
  }
  const tabs = await api.tabs.query({ url: pattern });
  // A tab that cannot take the script (still loading, an error page) picks up
  // the registration when it next loads, so a failure here is not an error.
  await Promise.allSettled(
    tabs
      .filter((tab) => tab.id !== undefined && tab.url && new URL(tab.url).origin === origin)
      .map((tab) =>
        api.scripting.executeScript({ target: { tabId: /** @type {number} */ (tab.id) }, files: CONTENT_SCRIPT_FILES }),
      ),
  );
}

/**
 * Unpair, as the popup offers it on a paired origin: it removes the normal
 * Pairing, and in a private tab the private one too. A private Pairing is
 * invisible to a normal tab, so a normal tab leaves it alone.
 *
 * @param {string} origin
 * @param {boolean} incognito
 */
async function unpairOrigin(origin, incognito) {
  await removePairings(origin, { normal: true, private: incognito });
}

/**
 * Removes one Pairing, as the options page lists them.
 *
 * @param {string} origin
 * @param {boolean} isPrivate
 */
async function removePairing(origin, isPrivate) {
  await removePairings(origin, { normal: !isPrivate, private: isPrivate });
}

/**
 * @param {string} origin
 * @param {{ normal: boolean, private: boolean }} kinds which kinds of Pairing to remove
 */
async function removePairings(origin, kinds) {
  const pairings = await loadPairings();
  if (kinds.normal) pairings.normal = pairings.normal.filter((paired) => paired !== origin);
  if (kinds.private) pairings.private = pairings.private.filter((paired) => paired !== origin);
  await storePairings(pairings);
  await releaseUnusedHosts([hostPattern(origin)]);
}

/**
 * Gives back the host permission and drops the content script registration
 * of every host no Pairing uses any more. The candidates are the hosts with a
 * registration, plus `patterns`: storage.session is empty after a browser
 * restart, so a forgotten private Pairing may leave a registration behind.
 *
 * @param {string[]} [patterns] host patterns a caller just stopped using
 */
async function releaseUnusedHosts(patterns = []) {
  const pairings = await loadPairings();
  const used = new Set([...pairings.normal, ...pairings.private].map(hostPattern));
  const scriptIds = (await api.scripting.getRegisteredContentScripts())
    .map((script) => script.id)
    .filter((id) => id.startsWith(PAIRING_SCRIPT_PREFIX));
  const candidates = new Set([...patterns, ...scriptIds.map((id) => id.slice(PAIRING_SCRIPT_PREFIX.length))]);
  const unused = [...candidates].filter((pattern) => !used.has(pattern));
  if (unused.length === 0) return;

  const unusedIds = scriptIds.filter((id) => unused.includes(id.slice(PAIRING_SCRIPT_PREFIX.length)));
  if (unusedIds.length > 0) await api.scripting.unregisterContentScripts({ ids: unusedIds });
  await api.permissions.remove({ origins: unused });
}

/** Forgets every private Pairing and gives back the hosts only they used. */
async function forgetPrivatePairings() {
  await api.storage.session.remove("privatePairings");
  await releaseUnusedHosts();
}
