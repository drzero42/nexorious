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

/** The name suffixes an http origin may be paired on, besides localhost. */
const LOCAL_NAME_SUFFIXES = [".localhost", ".local", ".home.arpa", ".internal"];

/**
 * Whether an origin may be paired: https on any host, or http on a local or
 * private address only, so a Pairing never sends a sign-in in the clear over
 * the internet. The host is checked as URL gives it, never resolved.
 *
 * @param {string} origin
 */
function pairingAllowed(origin) {
  const { protocol, hostname } = new URL(origin);
  if (protocol === "https:") return true;
  if (protocol !== "http:") return false;
  if (hostname === "localhost" || LOCAL_NAME_SUFFIXES.some((suffix) => hostname.endsWith(suffix))) return true;
  if (hostname.startsWith("[")) return privateIPv6(hostname.slice(1, -1));
  const octets = hostname.match(/^(\d+)\.(\d+)\.(\d+)\.(\d+)$/)?.slice(1).map(Number);
  return octets !== undefined && privateIPv4(octets);
}

/**
 * Whether an IPv4 address is loopback, private or link-local.
 *
 * @param {number[]} octets
 */
function privateIPv4([a, b]) {
  return a === 127 || a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254);
}

/**
 * Whether an IPv6 address, as URL serializes it (lower case, shortest form),
 * is loopback, unique local or link-local.
 *
 * @param {string} address
 */
function privateIPv6(address) {
  if (address === "::1") return true;
  const first = address.startsWith("::") ? 0 : parseInt(address.split(":")[0], 16);
  return (first & 0xfe00) === 0xfc00 || (first & 0xffc0) === 0xfe80;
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
 * Whether an origin is paired: stored, and allowed by pairingAllowed. A
 * Pairing stored before the rule refused its origin stays in the list, so the
 * user can remove it, but it is not paired.
 *
 * @param {string} origin
 */
async function isPaired(origin) {
  return pairingAllowed(origin) && (await loadPairings()).includes(origin);
}

/**
 * The error requestPairing and requestAndPair reject with for an origin that
 * pairingAllowed refuses.
 *
 * @param {string} origin
 */
function refusedPairingError(origin) {
  return new Error(`${origin} may not be paired: http is allowed only on a local or private address`);
}

/** The popup's messages to the background about a Pairing it asked for. */
const PAIRING_REQUESTED = "pairing-requested";
const PAIRING_DENIED = "pairing-denied";
const PAIRING_CHECK = "pairing-check";

/**
 * Asks the browser for host permission on an origin's host and has the
 * background pair the origin once the user grants it, for the popup: Firefox
 * closes the popup when the prompt takes focus, so the popup may be gone by
 * then. Resolves to whether the user granted it, and rejects when the origin
 * is still not paired after a grant. Call it straight from the click handler:
 * it asks before any await, because Firefox drops the user gesture after one.
 * It rejects, without asking, an origin that pairingAllowed refuses.
 * `whenAsked` runs once the background holds the request, from when on the
 * popup may close without losing the Pairing.
 *
 * @param {string} origin
 * @param {() => unknown} [whenAsked]
 * @returns {Promise<boolean>}
 */
function requestPairing(origin, whenAsked) {
  if (!pairingAllowed(origin)) return Promise.reject(refusedPairingError(origin));
  const backgroundTold = api.runtime.sendMessage({ type: PAIRING_REQUESTED, origin });
  const userAnswer = api.permissions.request({ origins: [hostPattern(origin)] });
  if (whenAsked) backgroundTold.then(whenAsked, () => {});
  return Promise.all([backgroundTold, userAnswer]).then(async ([, granted]) => {
    if (!granted) {
      await api.runtime.sendMessage({ type: PAIRING_DENIED, origin });
      return false;
    }
    if ((await api.runtime.sendMessage({ type: PAIRING_CHECK, origin })) !== true) {
      throw new Error(`${origin} is not paired`);
    }
    return true;
  });
}

/**
 * Asks the browser for host permission on an origin's host and pairs the
 * origin when the user grants it; resolves to whether it did. For the options
 * page, which stays open while the browser asks; the popup uses
 * requestPairing. Call it straight from the submit handler: it asks before any
 * await, because Firefox drops the user gesture after one. It rejects, without
 * asking, an origin that pairingAllowed refuses.
 *
 * @param {string} origin
 * @returns {Promise<boolean>}
 */
function requestAndPair(origin) {
  if (!pairingAllowed(origin)) return Promise.reject(refusedPairingError(origin));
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
