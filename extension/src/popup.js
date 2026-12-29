// The toolbar button's popup (a tab of its own in Firefox for Android). On
// the page it was opened from, when that carries Nexorious's marker it offers
// to pair the page's origin; on a paired origin it offers Unpair; anywhere
// else it says how to pair.

/** @typedef {{ tabId: number, origin: string, isNexorious: boolean }} Page */

/**
 * Whether the tab shows a Nexorious, by the marker in its SPA's index.html.
 * The toolbar click grants activeTab, which lets the popup read the page.
 *
 * @param {number} tabId
 */
async function hasNexoriousMarker(tabId) {
  try {
    const [injection] = await api.scripting.executeScript({
      target: { tabId },
      func: () => document.querySelector('meta[name="application-name"]')?.getAttribute("content") ?? null,
    });
    return injection?.result === "Nexorious";
  } catch {
    // A page the helper may not script (the browser's own pages, a store).
    return false;
  }
}

/**
 * The tab the popup was opened from. On desktop that is the active tab.
 * Firefox for Android opens the popup as a tab of its own, which is then the
 * active one: the page is its opener, or else the tab used last before it.
 *
 * @returns {Promise<chrome.tabs.Tab | undefined>}
 */
async function openedFromTab() {
  const [active] = await api.tabs.query({ active: true, currentWindow: true });
  if (active?.url?.split(/[?#]/)[0] !== api.runtime.getURL("popup.html")) return active;
  if (active.openerTabId !== undefined) {
    const opener = await api.tabs.get(active.openerTabId).catch(() => undefined);
    if (opener) return opener;
  }
  const others = (await api.tabs.query({ currentWindow: true })).filter((tab) => tab.id !== active.id);
  return others.reduce(
    (/** @type {chrome.tabs.Tab | undefined} */ last, tab) => ((tab.lastAccessed ?? 0) > (last?.lastAccessed ?? 0) ? tab : last),
    undefined,
  );
}

/** @returns {Promise<Page | null>} */
async function readOpenedFromPage() {
  const tab = await openedFromTab();
  const origin = tab?.url ? pairingOrigin(tab.url) : null;
  if (tab?.id === undefined || !origin) return null;
  return { tabId: tab.id, origin, isNexorious: await hasNexoriousMarker(tab.id) };
}

/** @param {Page | null} page */
async function render(page) {
  const paired = page !== null && (await isPaired(page.origin));

  pageElement("paired").hidden = !paired;
  pageElement("pair").hidden = paired || !page?.isNexorious;
  pageElement("other").hidden = paired || Boolean(page?.isNexorious);
  pageElement("pair-denied").hidden = true;
  pageElement("pair-failed").hidden = true;
  pageElement("pair-refused").hidden = true;
}

/** @param {Page | null} page */
function listen(page) {
  // Whether the browser will prompt for the host permission, known before
  // the click: the click handler asks before any await. When it prompts, the
  // popup closes once the background holds the request, so it does not cover
  // the prompt; the background finishes the Pairing.
  let prompts = true;
  if (page) {
    api.permissions.contains({ origins: [hostPattern(page.origin)] }).then((held) => {
      prompts = !held;
    });
  }

  pageElement("pair-button").addEventListener("click", () => {
    if (!page) return;
    if (!pairingAllowed(page.origin)) {
      pageElement("pair-refused").hidden = false;
      return;
    }
    requestPairing(page.origin, prompts ? () => window.close() : undefined)
      .then(async (granted) => {
        if (!granted) {
          pageElement("pair-denied").hidden = false;
          return;
        }
        await render(page);
      })
      .catch(() => {
        pageElement("pair-failed").hidden = false;
      });
  });

  pageElement("unpair-button").addEventListener("click", () => {
    if (!page) return;
    unpairOrigin(page.origin).then(() => render(page));
  });

  pageElement("options-link").addEventListener("click", (event) => {
    event.preventDefault();
    api.runtime.openOptionsPage().then(() => window.close());
  });
}

localizePage();
readOpenedFromPage().then(async (page) => {
  listen(page);
  await render(page);
});
