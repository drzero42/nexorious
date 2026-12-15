// The helper's background: Firefox's event page and Chrome's service worker
// both run this file after browser-api.js and pairing.js.

/**
 * Whether a message comes from the helper's content script in the top frame
 * of a tab whose exact origin is paired. A content script is registered per
 * host, for every port and page on it, so the origin is checked here.
 *
 * @param {chrome.runtime.MessageSender} sender
 */
async function senderIsPaired(sender) {
  if (sender.id !== api.runtime.id || !sender.tab || sender.frameId !== 0 || !sender.url) return false;
  return isPaired(new URL(sender.url).origin);
}

// A listener answers through sendResponse and returns true, not through a
// promise: in Firefox an async listener answers every message, with
// undefined, and so swallows messages meant for another listener.
api.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (/** @type {{ type?: unknown } | undefined} */ (message)?.type !== "pairing-status") return false;
  senderIsPaired(sender).then(sendResponse, () => sendResponse(false));
  return true;
});
