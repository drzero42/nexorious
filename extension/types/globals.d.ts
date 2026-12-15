// Firefox's extension API, which `api` (browser-api.js) prefers over Chrome's.
// Its shape in Manifest V3 matches `chrome` closely enough to type it that way.
declare var browser: typeof chrome | undefined;
