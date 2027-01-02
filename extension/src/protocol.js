// The Handoff protocol between a paired Nexorious page and the helper (ADR
// 0015), defined once here. The content script and the background both load
// this file; the SPA keeps a TypeScript copy of it.
//
// The page and the content script talk with window.postMessage, within the
// page's own origin. Every message carries `source` (who sent it) and
// `version` (the protocol version it speaks).
//
// From the page (`source: "nexorious"`):
//   { type: "hello" }                       ask the helper to announce itself
//   { type: "handoff", id, storefront, signInUrl? }
//                                           ask for a Handoff; `id` is the
//                                           page's, echoed in the answers;
//                                           Amazon Games passes the sign-in
//                                           URL Nexorious started
//   { type: "cancel", id }                  cancel the Handoff
//   { type: "check", id }                   "I have signed in": check again
//
// From the helper (`source: "nexorious-browser-helper"`):
//   { type: "announce", storefronts }       the helper is here, paired, and
//                                           runs Handoffs for these Storefronts;
//                                           sent on load and on "hello"
//   { type: "unpaired" }                    this origin is no longer paired
//   { type: "progress", id, state: "waiting" }
//                                           the Storefront tab is open and the
//                                           helper waits for a sign-in, or
//                                           to read Battle.net's lists
//   { type: "result", id, value }           the sign-in, or Battle.net's two
//                                           lists of games as one JSON object;
//                                           the Handoff is over
//   { type: "result", id, error }           the Handoff ended without one;
//                                           `error` is one of HANDOFF_ERRORS
//
// The helper answers every version in `versions`, in the version the page
// asked in, so after an incompatible change it keeps answering the previous
// one for a while.
//
// `var`, not `const`: the content script may run twice in a page (see
// content.js).

/**
 * @typedef {"declined" | "cancelled" | "failed" | "busy" | "not-paired"} HandoffError
 * @typedef {{ value: string } | { error: HandoffError }} HandoffResult
 * @typedef {{ type: "hello" }
 *   | { type: "handoff", id: string, storefront: string, signInUrl?: string }
 *   | { type: "cancel", id: string }
 *   | { type: "check", id: string }} PageRequest
 */

var HANDOFF_PROTOCOL = Object.freeze({
  /** The version the helper announces itself in. */
  version: 1,
  /** Every version the helper answers. */
  versions: Object.freeze([1]),
  /** The `source` of a message from the page. */
  pageSource: "nexorious",
  /** The `source` of a message from the helper. */
  helperSource: "nexorious-browser-helper",
});

/** The name of the port the content script opens to the background for one Handoff. */
var HANDOFF_PORT = "handoff";

/** The errors a Handoff can end with. */
var HANDOFF_ERRORS = Object.freeze(
  /** @type {const} */ (["declined", "cancelled", "failed", "busy", "not-paired"]),
);

/**
 * The page's request in a posted message, with the version it speaks, or
 * null when the message is not a well-formed request in a version the helper
 * answers.
 *
 * @param {unknown} data
 * @returns {{ version: number, request: PageRequest } | null}
 */
function readPageRequest(data) {
  if (typeof data !== "object" || data === null) return null;
  const message = /** @type {Record<string, unknown>} */ (data);
  if (message.source !== HANDOFF_PROTOCOL.pageSource) return null;
  const version = message.version;
  if (typeof version !== "number" || !HANDOFF_PROTOCOL.versions.includes(version)) return null;

  switch (message.type) {
    case "hello":
      return { version, request: { type: "hello" } };
    case "handoff": {
      const { id, storefront, signInUrl } = message;
      if (typeof id !== "string" || typeof storefront !== "string") return null;
      if (signInUrl !== undefined && typeof signInUrl !== "string") return null;
      return { version, request: { type: "handoff", id, storefront, ...(signInUrl !== undefined ? { signInUrl } : {}) } };
    }
    case "cancel":
    case "check": {
      const { id, type } = message;
      if (typeof id !== "string") return null;
      return { version, request: { type, id } };
    }
    default:
      return null;
  }
}

/**
 * A message from the helper to the page, in a protocol version.
 *
 * @param {number} version
 * @param {Record<string, unknown>} body
 */
function helperMessage(version, body) {
  return { source: HANDOFF_PROTOCOL.helperSource, version, ...body };
}
