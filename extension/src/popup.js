// The toolbar button's popup. On a page carrying Nexorious's marker it offers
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

/** @returns {Promise<Page | null>} */
async function readActivePage() {
  const [tab] = await api.tabs.query({ active: true, currentWindow: true });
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
readActivePage().then(async (page) => {
  listen(page);
  await render(page);
});
