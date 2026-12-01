export type ExpiryPreset = '30' | '90' | '365' | 'never';

// The presets in display order. The dialog builds each label from the value.
export const EXPIRY_PRESETS: { value: ExpiryPreset }[] = [
  { value: '30' },
  { value: '90' },
  { value: '365' },
  { value: 'never' },
];

/**
 * Convert an expiry preset into the RFC3339 string the API expects, or null for
 * "never". `now` is injectable so callers/tests can be deterministic.
 */
export function expiryPresetToRFC3339(preset: ExpiryPreset, now: Date = new Date()): string | null {
  if (preset === 'never') return null;
  const days = Number(preset);
  const expiry = new Date(now.getTime() + days * 24 * 60 * 60 * 1000);
  return expiry.toISOString();
}
