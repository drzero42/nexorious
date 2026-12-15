// The SPA's copy of the Handoff protocol the Browser helper defines in
// extension/src/protocol.js (ADR 0015). protocol.guard.test.ts fails when the
// two disagree on the version, the sources, the message types or the errors.

export const HANDOFF_PROTOCOL = {
  /** The version the SPA speaks; it ignores helper messages in any other. */
  version: 1,
  /** The `source` of a message from the page. */
  pageSource: 'nexorious',
  /** The `source` of a message from the helper. */
  helperSource: 'nexorious-browser-helper',
} as const;

/** The errors a Handoff can end with. */
export const HANDOFF_ERRORS = ['declined', 'cancelled', 'failed', 'busy', 'not-paired'] as const;
type HandoffError = (typeof HANDOFF_ERRORS)[number];

/** The message types the page sends. */
export const PAGE_MESSAGE_TYPES = ['hello', 'handoff', 'cancel', 'check'] as const;
/** The message types the helper sends. */
export const HELPER_MESSAGE_TYPES = ['announce', 'unpaired', 'progress', 'result'] as const;

type PageRequest =
  | { type: 'hello' }
  | { type: 'handoff'; id: string; storefront: string; signInUrl?: string }
  | { type: 'cancel'; id: string }
  | { type: 'check'; id: string };

export type HelperMessage =
  | { type: 'announce'; storefronts: string[] }
  | { type: 'unpaired' }
  | { type: 'progress'; id: string; state: 'waiting' }
  | { type: 'result'; id: string; value: string }
  | { type: 'result'; id: string; error: HandoffError };

/** Posts a request to the helper's content script, within the page's own origin. */
export function postToHelper(request: PageRequest) {
  window.postMessage(
    { source: HANDOFF_PROTOCOL.pageSource, version: HANDOFF_PROTOCOL.version, ...request },
    window.location.origin,
  );
}

/**
 * The helper's message in a posted message event, or null when the event is
 * not a well-formed helper message from this page's origin in the version the
 * SPA speaks.
 */
export function readHelperMessage(event: MessageEvent): HelperMessage | null {
  if (event.source !== window || event.origin !== window.location.origin) return null;
  const data: unknown = event.data;
  if (typeof data !== 'object' || data === null) return null;
  const message = data as Record<string, unknown>;
  if (message.source !== HANDOFF_PROTOCOL.helperSource) return null;
  if (message.version !== HANDOFF_PROTOCOL.version) return null;

  switch (message.type) {
    case 'announce': {
      const { storefronts } = message;
      if (!Array.isArray(storefronts)) return null;
      return {
        type: 'announce',
        storefronts: storefronts.filter((s): s is string => typeof s === 'string'),
      };
    }
    case 'unpaired':
      return { type: 'unpaired' };
    case 'progress': {
      const { id, state } = message;
      if (typeof id !== 'string' || state !== 'waiting') return null;
      return { type: 'progress', id, state };
    }
    case 'result': {
      const { id, value, error } = message;
      if (typeof id !== 'string') return null;
      if (typeof value === 'string') return { type: 'result', id, value };
      const known = HANDOFF_ERRORS.find((e) => e === error);
      return { type: 'result', id, error: known ?? 'failed' };
    }
    default:
      return null;
  }
}
