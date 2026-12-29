// The helper's background: Firefox's event page and Chrome's service worker
// both run this file after browser-api.js, protocol.js, pairing.js,
// storefronts.js and handoff.js. It answers the content script and the
// approval window, finishes the Pairings the popup asks for, registers the
// content script again for every Pairing after an update, and tells open
// pages when their origin is unpaired.

/**
 * The origin of a sender that is the helper's content script in the top frame
 * of a tab, or null. A content script is registered per host, for every port
 * and page on it, so the caller checks that the origin is paired.
 *
 * @param {chrome.runtime.MessageSender | undefined} sender
 */
function contentScriptOrigin(sender) {
  if (!sender || sender.id !== api.runtime.id || !sender.tab || sender.frameId !== 0 || !sender.url) return null;
  return new URL(sender.url).origin;
}

/**
 * Whether a sender is the helper's approval window.
 *
 * @param {chrome.runtime.MessageSender} sender
 */
function senderIsApprovalWindow(sender) {
  if (sender.id !== api.runtime.id || !sender.url) return false;
  return sender.url.split(/[?#]/)[0] === api.runtime.getURL(APPROVAL_PAGE);
}

/**
 * What the content script announces to its page: the Storefronts the helper
 * has a rule for, or null when the page's origin is not paired.
 *
 * @param {chrome.runtime.MessageSender} sender
 */
async function pairingStatus(sender) {
  const origin = contentScriptOrigin(sender);
  if (!origin || !(await isPaired(origin))) return null;
  return { storefronts: storefrontRules.map((rule) => rule.storefront) };
}

/**
 * Whether a sender is the helper's toolbar popup. Firefox for Android opens
 * the popup as a tab, so the sender may name a tab; its URL is still the
 * popup's, which no content script's is.
 *
 * @param {chrome.runtime.MessageSender} sender
 */
function senderIsPopup(sender) {
  if (sender.id !== api.runtime.id || !sender.url) return false;
  return sender.url.split(/[?#]/)[0] === api.runtime.getURL("popup.html");
}

// The Pairing the popup asked for, which the background finishes: the popup
// may close while the browser asks the user (Firefox closes it as the prompt
// takes focus). The request is kept in storage.session, so it survives the
// browser stopping and restarting the background meanwhile, until it expires.

/** The storage.session key of the Pairing the popup asked for. */
const PENDING_PAIRING_KEY = "pendingPairing";

/** How long the background waits for the user to grant a Pairing. */
const PENDING_PAIRING_MS = 5 * 60 * 1000;

/** How often the background checks whether the user granted it. */
const PENDING_PAIRING_CHECK_INTERVAL_MS = 1000;

/** @typedef {{ origin: string, expires: number }} PendingPairing */

/** @type {ReturnType<typeof setInterval> | undefined} */
let pendingPairingTimer;

/** @type {Promise<unknown>} */
let pairingQueue = Promise.resolve();

/**
 * Runs a step on the pending Pairing after every step before it, so that two
 * checks never pair the same origin at once.
 *
 * @template T
 * @param {() => Promise<T>} step
 * @returns {Promise<T>}
 */
function queuePairingStep(step) {
  const run = pairingQueue.then(step);
  pairingQueue = run.catch(() => {});
  return run;
}

/** @returns {Promise<PendingPairing | null>} */
async function loadPendingPairing() {
  const stored = await api.storage.session.get(PENDING_PAIRING_KEY);
  return /** @type {PendingPairing | undefined} */ (stored[PENDING_PAIRING_KEY]) ?? null;
}

async function dropPendingPairing() {
  await api.storage.session.remove(PENDING_PAIRING_KEY);
  clearInterval(pendingPairingTimer);
  pendingPairingTimer = undefined;
}

/**
 * Pairs the pending origin once the user has granted its host permission,
 * and drops the request once it has expired. Firefox may not fire
 * permissions.onAdded, so while a request waits the background checks it on
 * a timer too.
 */
async function checkPendingPairing() {
  const pending = await loadPendingPairing();
  if (!pending || Date.now() >= pending.expires) {
    await dropPendingPairing();
    return;
  }
  if (!(await api.permissions.contains({ origins: [hostPattern(pending.origin)] }))) {
    pendingPairingTimer ??= setInterval(
      () => queuePairingStep(checkPendingPairing).catch(() => {}),
      PENDING_PAIRING_CHECK_INTERVAL_MS,
    );
    return;
  }
  await pairOrigin(pending.origin);
  await dropPendingPairing();
}

/** @param {string} origin */
async function startPendingPairing(origin) {
  /** @type {PendingPairing} */
  const pending = { origin, expires: Date.now() + PENDING_PAIRING_MS };
  await api.storage.session.set({ [PENDING_PAIRING_KEY]: pending });
  await checkPendingPairing();
}

/**
 * Drops the pending request for an origin the user denied, so a later grant
 * of its host does not pair it.
 *
 * @param {string} origin
 */
async function denyPendingPairing(origin) {
  if ((await loadPendingPairing())?.origin === origin) await dropPendingPairing();
}

/**
 * Registers the content script again for every stored Pairing, and runs it in
 * their open tabs: both browsers clear registered content scripts when the
 * helper is updated. A Pairing pairingAllowed refuses is skipped, and one that
 * fails (the user may have removed its host permission in the browser's
 * settings) leaves the others. The Pairings go one at a time, because
 * Pairings on one host share a registration.
 */
async function startPairingContentScripts() {
  for (const origin of (await loadPairings()).filter(pairingAllowed)) {
    try {
      await startContentScript(origin);
    } catch {
      // Not an error the user sees; the next Pairing still starts.
    }
  }
}

// On every reason, not only "update": startContentScript skips a
// registration that still exists, and the content script may run again in a
// page.
api.runtime.onInstalled.addListener(() => {
  startPairingContentScripts().catch(() => {});
});

api.permissions.onAdded.addListener(() => {
  queuePairingStep(checkPendingPairing).catch(() => {});
});
// A request left from before the background last stopped.
queuePairingStep(checkPendingPairing).catch(() => {});

/**
 * Answers the popup's messages about the Pairing it asked for.
 *
 * @param {unknown} type
 * @param {string} origin
 */
function answerPairingRequest(type, origin) {
  switch (type) {
    case PAIRING_REQUESTED:
      return queuePairingStep(() => startPendingPairing(origin)).then(() => true);
    case PAIRING_DENIED:
      return queuePairingStep(() => denyPendingPairing(origin)).then(() => true);
    case PAIRING_CHECK:
      return queuePairingStep(checkPendingPairing).then(() => isPaired(origin));
    default:
      return Promise.resolve(null);
  }
}

// A listener answers through sendResponse and returns true, not through a
// promise: in Firefox an async listener answers every message, with
// undefined, and so swallows messages meant for another listener.
api.runtime.onMessage.addListener((message, sender, sendResponse) => {
  const { type, handoff: handoffId, allowed, origin } = /** @type {Record<string, unknown>} */ (message ?? {});
  switch (type) {
    case PAIRING_REQUESTED:
    case PAIRING_DENIED:
    case PAIRING_CHECK: {
      if (!senderIsPopup(sender) || typeof origin !== "string" || pairingOrigin(origin) !== origin || !pairingAllowed(origin)) {
        return false;
      }
      answerPairingRequest(type, origin).then(sendResponse, () => sendResponse(null));
      return true;
    }
    case "pairing-status":
      pairingStatus(sender).then(sendResponse, () => sendResponse(null));
      return true;
    case "approval-details": {
      const handoff = senderIsApprovalWindow(sender) ? handoffAwaitingApproval(handoffId) : null;
      if (!handoff) return false;
      handoff.approvalDetails().then(sendResponse, () => sendResponse(null));
      return true;
    }
    case "approval-answer": {
      const handoff = senderIsApprovalWindow(sender) ? handoffAwaitingApproval(handoffId) : null;
      if (!handoff) return false;
      handoff.answerApproval(allowed === true);
      sendResponse(true);
      return false;
    }
    default:
      return false;
  }
});

// The content script opens a port for each Handoff the page asks for, sends
// the request on it, then "cancel", "check" or "keepalive"; the port
// disconnects when the page goes away.
api.runtime.onConnect.addListener((port) => {
  if (port.name !== HANDOFF_PORT) return;
  const origin = contentScriptOrigin(port.sender);
  const tab = port.sender?.tab;
  if (!origin || !tab) {
    port.disconnect();
    return;
  }

  /** @type {Handoff | null} */
  let handoff = null;
  let asked = false;
  let gone = false;
  /** @param {Record<string, unknown>} message */
  const answer = (message) => {
    if (gone) return;
    try {
      port.postMessage(message);
    } catch {
      // The page went away while answering; onDisconnect ends the Handoff.
    }
  };

  port.onMessage.addListener((message) => {
    const { type, storefront, signInUrl } = /** @type {Record<string, unknown>} */ (message ?? {});
    if (type === "handoff" && !asked && typeof storefront === "string") {
      asked = true;
      const request = { storefront, ...(typeof signInUrl === "string" ? { signInUrl } : {}) };
      isPaired(origin).then(
        (paired) => {
          if (gone) return;
          if (!paired) answer({ type: "result", error: "not-paired" });
          else handoff = startHandoff(request, { origin, tab, answer });
        },
        () => answer({ type: "result", error: "failed" }),
      );
    } else if (type === "cancel") {
      handoff?.end({ error: "cancelled" });
    } else if (type === "check") {
      handoff?.check();
    }
  });

  port.onDisconnect.addListener(() => {
    gone = true;
    handoff?.end(null);
  });
});

/**
 * Tells the open tabs on an origin that it is no longer paired, and ends a
 * Handoff it asked for. A tab's URL is hidden without host permission, which
 * unpairing may just have given back, so every tab whose URL is unknown is
 * told too; the content script checks the origin.
 *
 * @param {string} origin
 */
async function noticeUnpaired(origin) {
  if (runningHandoff?.origin === origin) runningHandoff.end({ error: "not-paired" });
  const tabs = await api.tabs.query({});
  await Promise.allSettled(
    tabs
      .filter((tab) => tab.id !== undefined && (!tab.url || new URL(tab.url).origin === origin))
      .map((tab) =>
        api.tabs.sendMessage(/** @type {number} */ (tab.id), { type: "unpaired", origin }, { frameId: 0 }),
      ),
  );
}

// The popup and the options page unpair; the background sees it in storage.
api.storage.onChanged.addListener((changes, areaName) => {
  const change = changes[PAIRINGS_KEY];
  if (areaName !== "local" || !change) return;
  const now = new Set(/** @type {string[]} */ (change.newValue ?? []));
  for (const origin of /** @type {string[]} */ (change.oldValue ?? [])) {
    if (!now.has(origin)) noticeUnpaired(origin);
  }
});
