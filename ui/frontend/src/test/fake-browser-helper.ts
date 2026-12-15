import { act } from '@testing-library/react';
import { vi } from 'vitest';
import { HANDOFF_PROTOCOL } from '@/lib/browser-helper/protocol';

interface FakeHelperOptions {
  /** The Storefronts the helper announces on `hello`; undefined for no helper. */
  storefronts?: string[];
}

/**
 * A Browser helper's content script, faked at the page protocol: it records
 * what the page posts, answers `hello` with an announce when it has
 * Storefronts, and posts helper messages to the page on demand.
 */
export function fakeBrowserHelper({ storefronts }: FakeHelperOptions = {}) {
  const sent: Record<string, unknown>[] = [];

  /**
   * Posts a helper message to the page. `envelope` overrides the message's
   * `source` or `version`; `from` makes it come from another origin or
   * another window (`window: null`).
   */
  const post = (
    body: Record<string, unknown>,
    envelope: Record<string, unknown> = {},
    from: { origin?: string; window?: Window | null } = {},
  ) => {
    act(() => {
      window.dispatchEvent(
        new MessageEvent('message', {
          data: {
            source: HANDOFF_PROTOCOL.helperSource,
            version: HANDOFF_PROTOCOL.version,
            ...body,
            ...envelope,
          },
          origin: from.origin ?? window.location.origin,
          source: from.window === undefined ? window : from.window,
        }),
      );
    });
  };

  const spy = vi.spyOn(window, 'postMessage').mockImplementation((message: unknown) => {
    const data = message as Record<string, unknown>;
    if (data.source !== HANDOFF_PROTOCOL.pageSource) return;
    sent.push(data);
    // The content script answers after the page's call returns.
    if (data.type === 'hello' && storefronts) {
      setTimeout(() => post({ type: 'announce', storefronts }));
    }
  });

  /** The page's last request of a type. */
  const lastSent = (type: string) => sent.filter((m) => m.type === type).at(-1);

  /** The id of the page's running Handoff request. */
  const handoffId = () => {
    const handoff = lastSent('handoff');
    if (!handoff) throw new Error('the page asked for no Handoff');
    return handoff.id as string;
  };

  return {
    sent,
    lastSent,
    post,
    announce: (list: string[]) => post({ type: 'announce', storefronts: list }),
    unpaired: () => post({ type: 'unpaired' }),
    waiting: () => post({ type: 'progress', id: handoffId(), state: 'waiting' }),
    value: (value: string) => post({ type: 'result', id: handoffId(), value }),
    error: (error: string) => post({ type: 'result', id: handoffId(), error }),
    restore: () => spy.mockRestore(),
  };
}
