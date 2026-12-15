// Chrome's background: a service worker that loads the same scripts, in the
// same order, as Firefox's event page (manifests/firefox.json → background.scripts).
importScripts("browser-api.js", "protocol.js", "pairing.js", "storefronts.js", "handoff.js", "background.js");
