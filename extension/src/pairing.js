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

/** @typedef {"normal" | "private"} PairingKind */

/**
 * Where each kind of Pairing is stored: a normal one on disk, a private one
 * in memory only.
 *
 * @type {Record<PairingKind, { area: () => chrome.storage.StorageArea, key: string }>}
 */
const PAIRING_STORES = {
  normal: { area: () => api.storage.local, key: "pairings" },
  private: { area: () => api.storage.session, key: "privatePairings" },
};

/**
 * @param {PairingKind} kind
 * @returns {Promise<string[]>}
 */
async function loadPairingsOf(kind) {
  const { area, key } = PAIRING_STORES[kind];
  const stored = await area().get(key);
  return /** @type {string[]} */ (stored[key] ?? []);
}

/** @returns {Promise<Pairings>} */
async function loadPairings() {
  const [normal, privatePairings] = await Promise.all([loadPairingsOf("normal"), loadPairingsOf("private")]);
  return { normal, private: privatePairings };
}

/**
 * Changes one kind of Pairing and writes back only that list, so a change to
 * one kind never writes back a stale copy of the other (the background may be
 * forgetting the private Pairings while the popup pairs).
 *
 * @param {PairingKind} kind
 * @param {(origins: string[]) => string[]} change
 */
async function updatePairingsOf(kind, change) {
  const { area, key } = PAIRING_STORES[kind];
  await area().set({ [key]: change(await loadPairingsOf(kind)) });
}

/**
 * Which Pairing applies to an origin in a tab, if any: a normal Pairing
 * applies in every tab, a private one only in a private tab (`tab.incognito`).
 *
 * @param {string} origin
 * @param {boolean} incognito
 * @returns {Promise<PairingKind | null>}
 */
async function pairingKind(origin, incognito) {
  const pairings = await loadPairings();
  if (pairings.normal.includes(origin)) return "normal";
  if (incognito && pairings.private.includes(origin)) return "private";
  return null;
}

/**
 * Whether an origin is paired for a tab (see pairingKind).
 *
 * @param {string} origin
 * @param {boolean} incognito
 */
async function isPaired(origin, incognito) {
  return (await pairingKind(origin, incognito)) !== null;
}

/**
 * Asks the browser for host permission on an origin's host and pairs the
 * origin when the user grants it; resolves to whether it did. Call it straight
 * from the click or submit handler: it asks before any await, because Firefox
 * drops the user gesture after one. Pairing finishes here, not on
 * permissions.onAdded, which Firefox does not fire.
 *
 * @param {string} origin
 * @param {boolean} incognito whether the user pairs from a private tab or page
 * @returns {Promise<boolean>}
 */
function requestAndPair(origin, incognito) {
  return api.permissions.request({ origins: [hostPattern(origin)] }).then(async (granted) => {
    if (granted) await pairOrigin(origin, incognito);
    return granted;
  });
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
  const without = (/** @type {string[]} */ origins) => origins.filter((paired) => paired !== origin);
  if (!incognito) {
    await updatePairingsOf("normal", (origins) => [...without(origins), origin]);
    await updatePairingsOf("private", without);
  } else if (!(await loadPairingsOf("normal")).includes(origin)) {
    await updatePairingsOf("private", (origins) => [...without(origins), origin]);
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
  await removePairings(origin, incognito ? ["normal", "private"] : ["normal"]);
}

/**
 * Removes one Pairing, as the options page lists them.
 *
 * @param {{ origin: string, kind: PairingKind }} pairing
 */
async function removePairing({ origin, kind }) {
  await removePairings(origin, [kind]);
}

/**
 * @param {string} origin
 * @param {PairingKind[]} kinds
 */
async function removePairings(origin, kinds) {
  for (const kind of kinds) {
    await updatePairingsOf(kind, (origins) => origins.filter((paired) => paired !== origin));
  }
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
  const registeredPatterns = (await api.scripting.getRegisteredContentScripts())
    .map((script) => script.id)
    .filter((id) => id.startsWith(PAIRING_SCRIPT_PREFIX))
    .map((id) => id.slice(PAIRING_SCRIPT_PREFIX.length));
  const unused = [...new Set([...patterns, ...registeredPatterns])].filter((pattern) => !used.has(pattern));
  if (unused.length === 0) return;

  const unusedIds = registeredPatterns
    .filter((pattern) => unused.includes(pattern))
    .map((pattern) => PAIRING_SCRIPT_PREFIX + pattern);
  if (unusedIds.length > 0) await api.scripting.unregisterContentScripts({ ids: unusedIds });
  await api.permissions.remove({ origins: unused });
}

/** Forgets every private Pairing and gives back the hosts only they used. */
async function forgetPrivatePairings() {
  await api.storage.session.remove(PAIRING_STORES.private.key);
  await releaseUnusedHosts();
}
