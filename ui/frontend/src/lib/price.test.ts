import { describe, expect, it } from 'vitest';
import { formatPrice, parseDiscount, parsePrice, priceInput } from './price';

describe('parsePrice', () => {
  it.each([
    ['12.50', 1250],
    ['12,5', 1250],
    [' 7 ', 700],
    ['0', 0],
    ['0.07', 7],
    ['1.250', null],
    ['1,234.50', null],
    ['-5', null],
    ['', null],
    ['abc', null],
  ])('reads %j as %j', (text, want) => {
    expect(parsePrice(text)).toBe(want);
  });

  it('reads back what priceInput wrote', () => {
    for (const amount of [0, 7, 1099, 1500]) expect(parsePrice(priceInput(amount))).toBe(amount);
  });
});

describe('formatPrice', () => {
  it('shows an amount in its currency, one without decimals included', () => {
    expect(formatPrice(1739, 'EUR')).toBe('€17.39');
    expect(formatPrice(320000, 'JPY')).toBe('¥3,200');
  });
});

describe('parseDiscount', () => {
  it.each([
    ['50', 50],
    ['1', 1],
    ['100', 100],
    ['0', null],
    ['101', null],
    ['12.5', null],
    ['', null],
  ])('reads %j as %j', (text, want) => {
    expect(parseDiscount(text)).toBe(want);
  });
});
