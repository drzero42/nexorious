import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';

// Colour comes from the theme tokens in globals.css, so both themes and the
// contrast rules hold everywhere (docs/frontend-style.md). This fails on a raw
// Tailwind palette class or a hard-coded hex colour in app code.

const SRC = path.resolve(__dirname, '..');

// User-chosen tag colours are data, not styling.
const ALLOWED = new Set(['components/ui/color-picker.tsx', 'components/ui/tag-selector.tsx']);

const PALETTE_CLASS =
  /\b(?:bg|text|border|ring|fill|stroke|from|to|via|divide|outline|decoration|placeholder)-(?:red|green|blue|yellow|orange|amber|lime|emerald|teal|cyan|sky|indigo|violet|purple|fuchsia|pink|rose|slate|gray|zinc|neutral|stone)-\d{2,3}\b/;

// A hex colour in a string ('#fff') or a Tailwind arbitrary value ([#fff]);
// a bare "#1234" in a comment is an issue reference.
const HEX_COLOUR = /['"`[]#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})['"`\]]/i;

function sourceFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return entry.name === 'test' ? [] : sourceFiles(full);
    return /\.tsx?$/.test(entry.name) && !/\.test\.tsx?$/.test(entry.name) ? [full] : [];
  });
}

function violations(pattern: RegExp): string[] {
  return sourceFiles(SRC).flatMap((file) => {
    const rel = path.relative(SRC, file).split(path.sep).join('/');
    if (ALLOWED.has(rel)) return [];
    return readFileSync(file, 'utf8')
      .split('\n')
      .flatMap((line, i) => (pattern.test(line) ? [`${rel}:${i + 1}: ${line.trim()}`] : []));
  });
}

describe('palette guard', () => {
  it('uses theme tokens instead of Tailwind palette classes', () => {
    expect(violations(PALETTE_CLASS)).toEqual([]);
  });

  it('uses theme tokens instead of hex colours', () => {
    expect(violations(HEX_COLOUR)).toEqual([]);
  });
});
