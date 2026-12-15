// Helpers the extension pages (the popup, the options page and the approval
// window) share: their text from the browser's message catalogs (_locales), in
// the browser's language, and their elements by id.

/** @param {string} key */
function message(key) {
  return api.i18n.getMessage(key);
}

/** Sets the text of every element with a `data-i18n` key, and the page's language. */
function localizePage() {
  document.documentElement.lang = api.i18n.getUILanguage();
  for (const element of /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll("[data-i18n]"))) {
    element.textContent = message(/** @type {string} */ (element.dataset.i18n));
  }
}

/**
 * The page's element with an id; the page's HTML has it.
 *
 * @param {string} id
 */
function pageElement(id) {
  return /** @type {HTMLElement} */ (document.getElementById(id));
}
