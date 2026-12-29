// The content script on a paired host. It runs after browser-api.js and
// protocol.js, in the top frame of every page on the host, and also in the
// open tabs when the user pairs or the helper is updated, so it may run more
// than once in a page: the first run listens, and every run announces. A run
// whose extension context an update took away stops listening, and leaves the
// page to the updated one.
//
// It passes the Handoff protocol (protocol.js) between the page and the
// background. It accepts messages only from the page itself, in its own
// origin, and posts only to that origin. For each Handoff it opens a port to
// the background and sends a keepalive on it every 20 seconds, because Chrome
// stops an idle service worker after about 30.

/** How often a running Handoff's port is kept alive, in ms. */
var HANDOFF_KEEPALIVE_MS = 20_000;

/**
 * The page's running Handoffs by the page's id. `var`, and undefined until
 * the first run sets it, so a later run knows the page is already listened to.
 *
 * @type {Map<string, { port: chrome.runtime.Port, timer: ReturnType<typeof setInterval> }> | undefined}
 */
var pageHandoffs;

/**
 * Posts a helper message to the page, in its own origin only.
 *
 * @param {number} version
 * @param {Record<string, unknown>} body
 */
function postToPage(version, body) {
  window.postMessage(helperMessage(version, body), location.origin);
}

/**
 * Announces the helper to the page if its origin is paired.
 *
 * @param {number} version
 */
function announceToPage(version) {
  api.runtime.sendMessage({ type: "pairing-status" }).then(
    (status) => {
      const storefronts = /** @type {{ storefronts?: unknown } | null} */ (status)?.storefronts;
      if (Array.isArray(storefronts)) postToPage(version, { type: "announce", storefronts });
    },
    () => {},
  );
}

/**
 * The result the background sent, as the page gets it.
 *
 * @param {Record<string, unknown>} message
 * @returns {HandoffResult}
 */
function pageResult(message) {
  if (typeof message.value === "string") return { value: message.value };
  const error = /** @type {HandoffError} */ (message.error);
  return { error: HANDOFF_ERRORS.includes(error) ? error : "failed" };
}

/**
 * Opens a port for the page's Handoff request and passes the answers back.
 *
 * @param {number} version
 * @param {{ id: string, storefront: string, signInUrl?: string }} request
 */
function openPageHandoff(version, request) {
  const handoffs = /** @type {NonNullable<typeof pageHandoffs>} */ (pageHandoffs);
  const { id, storefront, signInUrl } = request;
  if (handoffs.has(id)) return;

  const port = api.runtime.connect({ name: HANDOFF_PORT });
  const timer = setInterval(() => {
    try {
      port.postMessage({ type: "keepalive" });
    } catch {
      // The port is gone; onDisconnect answers the page.
    }
  }, HANDOFF_KEEPALIVE_MS);
  const entry = { port, timer };
  handoffs.set(id, entry);
  const forget = () => {
    clearInterval(timer);
    if (handoffs.get(id) === entry) handoffs.delete(id);
  };

  port.onMessage.addListener((data) => {
    const message = /** @type {Record<string, unknown>} */ (data ?? {});
    if (message.type === "progress") {
      postToPage(version, { type: "progress", id, state: message.state });
    } else if (message.type === "result") {
      forget();
      port.disconnect();
      postToPage(version, { type: "result", id, ...pageResult(message) });
    }
  });
  // The background went away (Chrome stopped its service worker, or the
  // helper was updated) before it answered.
  port.onDisconnect.addListener(() => {
    if (handoffs.get(id) !== entry) return;
    forget();
    postToPage(version, { type: "result", id, error: "failed" });
  });

  try {
    port.postMessage({ type: "handoff", storefront, ...(signInUrl !== undefined ? { signInUrl } : {}) });
  } catch {
    // The background refused the port at once; onDisconnect answers the page.
  }
}

/**
 * Answers the page's requests. Once the helper is updated, Chrome leaves this
 * script running in the page with its extension context gone (`api.runtime`
 * unset), and runs the updated script beside it: this one then stops
 * listening, and leaves the page to that one.
 *
 * @param {MessageEvent} event
 */
function onPageMessage(event) {
  if (!api.runtime?.id) {
    window.removeEventListener("message", onPageMessage);
    return;
  }
  if (event.source !== window || event.origin !== location.origin) return;
  const read = readPageRequest(event.data);
  if (!read) return;
  const { version, request } = read;
  switch (request.type) {
    case "hello":
      announceToPage(version);
      break;
    case "handoff":
      openPageHandoff(version, request);
      break;
    case "cancel":
    case "check":
      try {
        pageHandoffs?.get(request.id)?.port.postMessage({ type: request.type });
      } catch {
        // The port is gone; onDisconnect has answered the page.
      }
      break;
  }
}

if (pageHandoffs === undefined) {
  pageHandoffs = new Map();
  window.addEventListener("message", onPageMessage);
  // The background tells the page's tab when an origin is unpaired.
  api.runtime.onMessage.addListener((message) => {
    const { type, origin } = /** @type {Record<string, unknown>} */ (message ?? {});
    if (type === "unpaired" && origin === location.origin) postToPage(HANDOFF_PROTOCOL.version, { type: "unpaired" });
    return false;
  });
}
announceToPage(HANDOFF_PROTOCOL.version);
