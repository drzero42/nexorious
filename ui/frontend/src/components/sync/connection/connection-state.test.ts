import { describe, it, expect } from 'vitest';
import { connectionState } from './connection-state';

describe('connectionState', () => {
  // credentialsError, connected → status, canSync, needsAttention, showForm, signInError
  it.each([
    [true, true, 'signInError', true, true, true, true],
    [true, false, 'signInError', false, true, true, true],
    [false, true, 'connected', true, false, false, false],
    [false, false, 'notConnected', false, true, true, false],
  ] as const)(
    'credentialsError=%s connected=%s → %s',
    (credentialsError, connected, status, canSync, needsAttention, showForm, signInError) => {
      expect(connectionState({ credentialsError, connected })).toEqual({
        status,
        canSync,
        needsAttention,
        showForm,
        signInError,
      });
    },
  );
});
