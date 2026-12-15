// The helper's background: Firefox's event page and Chrome's service worker
// both run this file after browser-api.js, protocol.js, pairing.js,
// storefronts.js and handoff.js. It answers the content script and the
// approval window, and tells open pages when their origin is unpaired.

/** The name of the content script's port for one Handoff. */
const HANDOFF_PORT = "handoff";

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

// A listener answers through sendResponse and returns true, not through a
// promise: in Firefox an async listener answers every message, with
// undefined, and so swallows messages meant for another listener.
api.runtime.onMessage.addListener((message, sender, sendResponse) => {
  const { type, handoff: handoffId, allowed } = /** @type {Record<string, unknown>} */ (message ?? {});
  switch (type) {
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
  /** @param {Record<string, unknown>} answer */
  const answer = (answer) => {
    if (gone) return;
    try {
      port.postMessage(answer);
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
