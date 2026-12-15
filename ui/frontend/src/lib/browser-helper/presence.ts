import { useSyncExternalStore } from 'react';
import { postToHelper, readHelperMessage } from './protocol';

// Whether a paired Browser helper is on this page, and the Storefronts it
// runs Handoffs for. Every Connection card shares it: the first card to
// subscribe asks the helper to announce itself (its content script may have
// announced before React mounted), and the last to go forgets the answer.

let storefronts: readonly string[] | null = null;
const listeners = new Set<() => void>();

function set(next: readonly string[] | null) {
  storefronts = next;
  for (const listener of listeners) listener();
}

function onMessage(event: MessageEvent) {
  const message = readHelperMessage(event);
  if (message?.type === 'announce') set(message.storefronts);
  else if (message?.type === 'unpaired') set(null);
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  if (listeners.size === 1) {
    window.addEventListener('message', onMessage);
    postToHelper({ type: 'hello' });
  }
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) {
      window.removeEventListener('message', onMessage);
      storefronts = null;
    }
  };
}

/** Forgets the helper, as after a Handoff that ended with `not-paired`. */
export function forgetBrowserHelper() {
  set(null);
}

/**
 * The Storefronts the paired helper on this page runs Handoffs for, or null
 * when no helper has announced itself.
 */
export function useBrowserHelper(): readonly string[] | null {
  return useSyncExternalStore(
    subscribe,
    () => storefronts,
    () => null,
  );
}
