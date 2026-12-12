import type { SyncConfig } from '@/types';

/** What a storefront Connection shows the user, in its badge and its card. */
export type ConnectionStatus = 'unavailable' | 'signInError' | 'connected' | 'notConnected';

export interface StorefrontConnectionState {
  status: ConnectionStatus;
  /** A sync is offered. */
  canSync: boolean;
  /** The store page opens its connection section by itself. */
  needsAttention: boolean;
  /** A connection card shows its sign-in form. */
  showForm: boolean;
  /** The stored sign-in was rejected; the form asks for a new one. */
  signInError: boolean;
}

/**
 * The one place the frontend combines a store's `connected`, `credentialsError`
 * and `disabled` flags. Every badge, sync button, the store page's connection
 * section and every connection card read their state from it.
 *
 * A store this server cannot sync wins over everything: it is unavailable, is
 * offered no sync and no form, and still needs attention, because its
 * connection section is where the user reads why and can disconnect. A sync is
 * still offered while a sign-in error shows.
 */
export function connectionState(
  config: Pick<SyncConfig, 'connected' | 'credentialsError' | 'disabled'>,
): StorefrontConnectionState {
  const { connected, credentialsError, disabled } = config;
  if (disabled) {
    return {
      status: 'unavailable',
      canSync: false,
      needsAttention: true,
      showForm: false,
      signInError: false,
    };
  }
  if (credentialsError) {
    return {
      status: 'signInError',
      canSync: connected,
      needsAttention: true,
      showForm: true,
      signInError: true,
    };
  }
  if (connected) {
    return {
      status: 'connected',
      canSync: true,
      needsAttention: false,
      showForm: false,
      signInError: false,
    };
  }
  return {
    status: 'notConnected',
    canSync: false,
    needsAttention: true,
    showForm: true,
    signInError: false,
  };
}
