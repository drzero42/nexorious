// Fills the extension pages' text from the browser's message catalogs
// (_locales), in the browser's language.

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
