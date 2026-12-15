// The toolbar button's popup. On a page carrying Nexorious's marker it offers
// to pair the page's origin; on a paired origin it offers Unpair; anywhere
// else it says how to pair.

/** @typedef {{ tabId: number, origin: string, incognito: boolean, isNexorious: boolean }} Page */

/** @param {string} id */
function element(id) {
  return /** @type {HTMLElement} */ (document.getElementById(id));
}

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
  const pairings = await loadPairings();
  const pairedNormally = page !== null && pairings.normal.includes(page.origin);
  const paired = page !== null && (await isPaired(page.origin, page.incognito));

  element("paired").hidden = !paired;
  element("paired-private").hidden = !paired || pairedNormally;
  element("pair").hidden = paired || !page?.isNexorious;
  element("other").hidden = paired || Boolean(page?.isNexorious);
  element("pair-denied").hidden = true;
  element("pair-failed").hidden = true;
}

/** @param {Page | null} page */
function listen(page) {
  element("pair-button").addEventListener("click", () => {
    if (!page) return;
    // Ask in the click handler itself, before any await: Firefox drops the
    // user gesture after one. Pairing finishes here, not on
    // permissions.onAdded, which Firefox does not fire.
    api.permissions
      .request({ origins: [hostPattern(page.origin)] })
      .then(async (granted) => {
        if (!granted) {
          element("pair-denied").hidden = false;
          return;
        }
        await pairOrigin(page.origin, page.incognito);
        await render(page);
      })
      .catch(() => {
        element("pair-failed").hidden = false;
      });
  });

  element("unpair-button").addEventListener("click", () => {
    if (!page) return;
    unpairOrigin(page.origin, page.incognito).then(() => render(page));
  });

  element("options-link").addEventListener("click", (event) => {
    event.preventDefault();
    api.runtime.openOptionsPage().then(() => window.close());
  });
}

localizePage();
readActivePage().then(async (page) => {
  listen(page);
  await render(page);
});
