// The browser's extension API. Firefox offers it as `browser`, Chrome as
// `chrome`; both return promises in Manifest V3. Every other source file reaches
// the API through `api`, and tests replace it with a fake (test/fake-browser.mjs).
//
// `var`, not `const`: pairing runs the content script (this file, then
// content.js) in the tabs already open, and running it again in a tab whose
// scripts share a scope would fail on a second `const api`.
var api = /** @type {typeof chrome} */ (globalThis.browser || globalThis.chrome);
