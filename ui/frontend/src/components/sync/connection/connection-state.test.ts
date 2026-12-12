import { describe, it, expect } from 'vitest';
import { connectionState } from './connection-state';

describe('connectionState', () => {
  // disabled, credentialsError, connected → status, canSync, needsAttention, showForm
  it.each([
    [true, true, true, 'unavailable', false, true, false],
    [true, true, false, 'unavailable', false, true, false],
    [true, false, true, 'unavailable', false, true, false],
    [true, false, false, 'unavailable', false, true, false],
    [false, true, true, 'signInError', true, true, true],
    [false, true, false, 'signInError', false, true, true],
    [false, false, true, 'connected', true, false, false],
    [false, false, false, 'notConnected', false, true, true],
  ] as const)(
    'disabled=%s credentialsError=%s connected=%s → %s',
    (disabled, credentialsError, connected, status, canSync, needsAttention, showForm) => {
      expect(connectionState({ disabled, credentialsError, connected })).toEqual({
        status,
        canSync,
        needsAttention,
        showForm,
      });
    },
  );
});
