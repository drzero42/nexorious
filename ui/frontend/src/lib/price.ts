import { i18n } from '@/i18n';

/** Formats hundredths of a currency, in the interface language. */
export function formatPrice(hundredths: number, currency: string): string {
  try {
    return new Intl.NumberFormat(i18n.language, { style: 'currency', currency }).format(
      hundredths / 100,
    );
  } catch {
    // Not a code Intl knows.
    return `${(hundredths / 100).toFixed(2)} ${currency}`;
  }
}

/**
 * Reads a typed amount, with a point or a comma for decimals, as hundredths.
 * null when it is not an amount.
 */
export function parsePrice(text: string): number | null {
  const match = /^(\d{1,9})(?:[.,](\d{1,2}))?$/.exec(text.trim());
  if (!match) return null;
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
}

/** Writes hundredths as an amount to edit. */
export function priceInput(hundredths: number): string {
  return hundredths % 100 === 0 ? String(hundredths / 100) : (hundredths / 100).toFixed(2);
}

/** Reads a typed minimum discount, 1 to 100 percent; null when it is not one. */
export function parseDiscount(text: string): number | null {
  const percent = Number(text);
  return /^\d{1,3}$/.test(text.trim()) && percent >= 1 && percent <= 100 ? percent : null;
}
