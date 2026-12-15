// The browser's extension API. Firefox offers it as `browser`, Chrome as
// `chrome`; both return promises in Manifest V3. Every other source file reaches
// the API through `api`, and tests replace it with a fake (test/fake-browser.mjs).
const api = /** @type {typeof chrome} */ (globalThis.browser || globalThis.chrome);
