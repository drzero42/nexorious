// The helper's background: Firefox's event page and Chrome's service worker
// both run this file after browser-api.js and pairing.js.

/**
 * Forgets the private Pairings unless a private window is open. Neither
 * browser clears storage.session when the last private window closes, and in
 * Chrome's default "spanning" mode the background is shared by normal and
 * incognito windows, so the helper does it itself.
 */
async function forgetPrivatePairingsUnlessPrivateWindowOpen() {
  const windows = await api.windows.getAll();
  if (!windows.some((window) => window.incognito)) await forgetPrivatePairings();
}

api.windows.onRemoved.addListener(() => forgetPrivatePairingsUnlessPrivateWindowOpen());
api.runtime.onStartup.addListener(() => forgetPrivatePairingsUnlessPrivateWindowOpen());
// An update or reload empties storage.session while a private window may be
// open; give back the hosts only the lost private Pairings used.
api.runtime.onInstalled.addListener(() => releaseUnusedHosts());

/**
 * Whether a message comes from the helper's content script in the top frame
 * of a tab whose exact origin is paired for that tab. A content script is
 * registered per host, for every port and page on it, so the origin is
 * checked here.
 *
 * @param {chrome.runtime.MessageSender} sender
 */
async function senderIsPaired(sender) {
  if (sender.id !== api.runtime.id || !sender.tab || sender.frameId !== 0 || !sender.url) return false;
  return isPaired(new URL(sender.url).origin, sender.tab.incognito);
}

// A listener answers through sendResponse and returns true, not through a
// promise: in Firefox an async listener answers every message, with
// undefined, and so swallows messages meant for another listener.
api.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (/** @type {{ type?: unknown } | undefined} */ (message)?.type !== "pairing-status") return false;
  senderIsPaired(sender).then(sendResponse, () => sendResponse(false));
  return true;
});
