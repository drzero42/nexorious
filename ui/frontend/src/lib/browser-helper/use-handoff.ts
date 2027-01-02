import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { isHandedOver, type SyncStorefront } from '@/types';
import { postToHelper, readHelperMessage, type HelperMessage } from './protocol';
import { forgetBrowserHelper, useBrowserHelper } from './presence';

/**
 * Where a card's Handoff is: none running, the helper's approval window open,
 * or the Storefront tab open and the helper waiting for what it hands over.
 */
type HandoffPhase = 'idle' | 'approving' | 'waiting';

interface RunningRequest {
  id: string;
  onValue: (value: string) => void;
}

let lastId = 0;

/**
 * One card's Handoff for its Storefront through the paired Browser helper.
 * `available` says whether the helper supports the Storefront; `start` asks
 * for a Handoff and passes what it hands back to `onValue`: a sign-in, or the
 * account's games for a Storefront with no Connection (`handsOver`), which
 * no text calls a sign-in. Only answers to the card's running request count. A card that
 * unmounts while its Handoff runs cancels it.
 */
export function useHandoff(storefront: SyncStorefront) {
  const { t } = useTranslation('sync');
  const announced = useBrowserHelper();
  const handsOver = isHandedOver(storefront) ? ('games' as const) : ('signIn' as const);
  const [phase, setPhase] = useState<HandoffPhase>('idle');
  const running = useRef<RunningRequest | null>(null);

  /** Ends the running request, if any; with `notify`, tells the helper to cancel it. */
  const finish = (notify: boolean) => {
    const request = running.current;
    running.current = null;
    if (request && notify) postToHelper({ type: 'cancel', id: request.id });
    return request;
  };

  const onAnswer = useEffectEvent((message: HelperMessage) => {
    if (!('id' in message) || message.id !== running.current?.id) return;
    if (message.type === 'progress') {
      setPhase('waiting');
      return;
    }
    const request = finish(false);
    setPhase('idle');
    if ('value' in message) {
      request?.onValue(message.value);
      return;
    }
    switch (message.error) {
      case 'busy':
        toast.error(handsOver === 'games' ? t('browserHelper.gamesBusy') : t('browserHelper.busy'));
        break;
      case 'failed':
        toast.error(
          handsOver === 'games' ? t('browserHelper.gamesFailed') : t('browserHelper.failed'),
        );
        break;
      case 'not-paired':
        forgetBrowserHelper();
        break;
      case 'declined':
      case 'cancelled':
        break;
    }
  });

  const onUnmount = useEffectEvent(() => finish(true));

  // Registered once for the card's life, so only unmounting cancels a Handoff.
  useEffect(() => {
    const onMessage = (event: MessageEvent) => {
      const message = readHelperMessage(event);
      if (message) onAnswer(message);
    };
    window.addEventListener('message', onMessage);
    return () => {
      window.removeEventListener('message', onMessage);
      onUnmount();
    };
  }, []);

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
    if (!finish(true)) return;
    setPhase('idle');
  };

  const check = () => {
    const request = running.current;
    if (request) postToHelper({ type: 'check', id: request.id });
  };

  return {
    /** A paired helper has announced itself, whatever it supports. */
    helperPresent: announced !== null,
    /** The paired helper runs Handoffs for this Storefront. */
    available: announced?.includes(storefront) ?? false,
    /** What the Handoff hands over, which its texts are worded by. */
    handsOver,
    phase,
    /** A Handoff runs; the card's manual connect waits for it. */
    running: phase !== 'idle',
    start,
    cancel,
    check,
  };
}

export type Handoff = ReturnType<typeof useHandoff>;
