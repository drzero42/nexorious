// The toolbar button's popup. On a page carrying Nexorious's marker it offers
// to pair the page's origin; on a paired origin it offers Unpair; anywhere
// else it says how to pair.

/** @typedef {{ tabId: number, origin: string, incognito: boolean, isNexorious: boolean }} Page */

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

/** @returns {Promise<Page | null>} */
async function readActivePage() {
  const [tab] = await api.tabs.query({ active: true, currentWindow: true });
  const origin = tab?.url ? pairingOrigin(tab.url) : null;
  if (tab?.id === undefined || !origin) return null;
  return { tabId: tab.id, origin, incognito: tab.incognito, isNexorious: await hasNexoriousMarker(tab.id) };
}

/** @param {Page | null} page */
async function render(page) {
  const kind = page && (await pairingKind(page.origin, page.incognito));
  const paired = kind !== null;

  pageElement("paired").hidden = !paired;
  pageElement("paired-private").hidden = kind !== "private";
  pageElement("pair").hidden = paired || !page?.isNexorious;
  pageElement("other").hidden = paired || Boolean(page?.isNexorious);
  pageElement("pair-denied").hidden = true;
  pageElement("pair-failed").hidden = true;
}

/** @param {Page | null} page */
function listen(page) {
  pageElement("pair-button").addEventListener("click", () => {
    if (!page) return;
    requestAndPair(page.origin, page.incognito)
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
    unpairOrigin(page.origin, page.incognito).then(() => render(page));
  });

  pageElement("options-link").addEventListener("click", (event) => {
    event.preventDefault();
    api.runtime.openOptionsPage().then(() => window.close());
  });
}

localizePage();
readActivePage().then(async (page) => {
  listen(page);
  await render(page);
});
