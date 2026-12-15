import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import type { SyncStorefront } from '@/types';
import { postToHelper, readHelperMessage } from './protocol';
import { forgetBrowserHelper, useBrowserHelper } from './presence';

/**
 * Where a card's Handoff is: none running, the helper's approval window open,
 * or the Storefront tab open and the helper waiting for a sign-in.
 */
export type HandoffPhase = 'idle' | 'approving' | 'waiting';

let lastId = 0;

/**
 * One Connection card's Handoff for its Storefront through the paired
 * Browser helper. `available` says whether the helper supports the
 * Storefront; `start` asks for a Handoff and passes the sign-in it hands back
 * to `onValue`. Only answers to the card's running request count. A card that
 * unmounts while its Handoff runs cancels it.
 */
export function useHandoff(storefront: SyncStorefront) {
  const { t } = useTranslation('sync');
  const supported = useBrowserHelper();
  const [phase, setPhase] = useState<HandoffPhase>('idle');
  const running = useRef<{ id: string; onValue: (value: string) => void } | null>(null);

  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      const message = readHelperMessage(event);
      const request = running.current;
      if (!request || !message || !('id' in message) || message.id !== request.id) return;
      if (message.type === 'progress') {
        setPhase('waiting');
        return;
      }
      running.current = null;
      setPhase('idle');
      if ('value' in message) {
        request.onValue(message.value);
        return;
      }
      switch (message.error) {
        case 'busy':
          toast.error(t('browserHelper.busy'));
          break;
        case 'failed':
          toast.error(t('browserHelper.failed'));
          break;
        case 'not-paired':
          forgetBrowserHelper();
          break;
        case 'declined':
        case 'cancelled':
          break;
      }
    };
    window.addEventListener('message', onMessage);
    return () => {
      window.removeEventListener('message', onMessage);
      const request = running.current;
      if (request) {
        running.current = null;
        postToHelper({ type: 'cancel', id: request.id });
      }
    };
  }, [t]);

  const start = (onValue: (value: string) => void, signInUrl?: string) => {
    if (running.current) return;
    lastId += 1;
    const id = `handoff-${lastId}`;
    running.current = { id, onValue };
    setPhase('approving');
    postToHelper({
      type: 'handoff',
      id,
      storefront,
      ...(signInUrl !== undefined ? { signInUrl } : {}),
    });
  };

  const cancel = () => {
    const request = running.current;
    if (!request) return;
    running.current = null;
    setPhase('idle');
    postToHelper({ type: 'cancel', id: request.id });
  };

  const check = () => {
    const request = running.current;
    if (request) postToHelper({ type: 'check', id: request.id });
  };

  return {
    /** A paired helper has announced itself, whatever it supports. */
    helperPresent: supported !== null,
    /** The paired helper runs Handoffs for this Storefront. */
    available: supported?.includes(storefront) ?? false,
    phase,
    start,
    cancel,
    check,
  };
}

export type Handoff = ReturnType<typeof useHandoff>;
