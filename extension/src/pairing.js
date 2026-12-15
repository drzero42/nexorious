// Pairings: the Nexorious origins the user lets ask the helper for Handoffs.
// The background, the popup and the options page load this file after
// browser-api.js.
//
// A Pairing is an exact origin (scheme, host, port), kept in storage.local.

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
const CONTENT_SCRIPT_FILES = ["browser-api.js", "protocol.js", "content.js"];

/** The storage.local key of the paired origins. */
const PAIRINGS_KEY = "pairings";

/** @returns {Promise<string[]>} the paired origins */
async function loadPairings() {
  const stored = await api.storage.local.get(PAIRINGS_KEY);
  return /** @type {string[]} */ (stored[PAIRINGS_KEY] ?? []);
}

/** @param {(origins: string[]) => string[]} change */
async function updatePairings(change) {
  await api.storage.local.set({ [PAIRINGS_KEY]: change(await loadPairings()) });
}

/**
 * Whether an origin is paired.
 *
 * @param {string} origin
 */
async function isPaired(origin) {
  return (await loadPairings()).includes(origin);
}

/**
 * Asks the browser for host permission on an origin's host and pairs the
 * origin when the user grants it; resolves to whether it did. Call it straight
 * from the click or submit handler: it asks before any await, because Firefox
 * drops the user gesture after one. Pairing finishes here, not on
 * permissions.onAdded, which Firefox does not fire.
 *
 * @param {string} origin
 * @returns {Promise<boolean>}
 */
function requestAndPair(origin) {
  return api.permissions.request({ origins: [hostPattern(origin)] }).then(async (granted) => {
    if (granted) await pairOrigin(origin);
    return granted;
  });
}

/**
 * Pairs an origin once the user has granted host permission for it.
 *
 * @param {string} origin
 */
async function pairOrigin(origin) {
  await updatePairings((origins) => [...origins.filter((paired) => paired !== origin), origin]);
  await startContentScript(origin);
}

/**
 * The id of the content script registration for a host pattern, and whether
 * it is registered.
 *
 * @param {string} pattern
 */
async function contentScriptRegistration(pattern) {
  const id = PAIRING_SCRIPT_PREFIX + pattern;
  const [registered] = await api.scripting.getRegisteredContentScripts({ ids: [id] });
  return { id, registered: registered !== undefined };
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
  const { id, registered } = await contentScriptRegistration(pattern);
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
 * Removes an origin's Pairing. Once no Pairing uses its host, the helper gives
 * back the host permission and drops the content script registration.
 *
 * @param {string} origin
 */
async function unpairOrigin(origin) {
  await updatePairings((origins) => origins.filter((paired) => paired !== origin));
  const pattern = hostPattern(origin);
  if ((await loadPairings()).some((paired) => hostPattern(paired) === pattern)) return;

  const { id, registered } = await contentScriptRegistration(pattern);
  if (registered) await api.scripting.unregisterContentScripts({ ids: [id] });
  await api.permissions.remove({ origins: [pattern] });
}
