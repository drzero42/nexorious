import { describe, it, expect } from 'vitest';
import { LANGUAGES } from './languages';
import { resources } from './resources';

// Every language's catalog has exactly the keys English has, so no language
// shows a half-translated interface, and each entry keeps English's
// placeholders and markup, so interpolation and <Trans> still work.
//
// Plural keys are compared by their base key: a language has exactly the
// plural forms its own rules use (Spanish has `_many`, English does not).
// `_zero` is i18next's own form for a count of 0, used in any language, so a
// language has it exactly where English has it.

type Catalog = { [key: string]: string | Catalog };

const PLURAL = /_(zero|one|two|few|many|other)$/;

function flatten(catalog: Catalog, prefix = ''): Map<string, string> {
  const out = new Map<string, string>();
  for (const [key, value] of Object.entries(catalog)) {
    if (typeof value === 'string') out.set(prefix + key, value);
    else for (const [k, v] of flatten(value, `${prefix}${key}.`)) out.set(k, v);
  }
  return out;
}

// The placeholders ({{count}}) and markup tags (<strong>, </strong>) of an
// entry, in a canonical order: a translation may move them, not change them.
function tokens(text: string): string[] {
  return [...text.matchAll(/{{\s*[^}]+?\s*}}|<\/?[a-zA-Z0-9]+\s*\/?>/g)]
    .map((m) => m[0].replace(/\s/g, ''))
    .sort();
}

// The keys a language must have for English's keys: every plural base key gets
// the language's own categories, `_zero` stays as it is.
function expectedKeys(en: Map<string, string>, lng: string): Set<string> {
  const categories = new Intl.PluralRules(lng).resolvedOptions().pluralCategories;
  const keys = new Set<string>();
  for (const key of en.keys()) {
    const form = PLURAL.exec(key)?.[1];
    if (!form || form === 'zero') keys.add(key);
    else for (const c of categories) keys.add(`${key.replace(PLURAL, '')}_${c}`);
  }
  return keys;
}

// The English entry a translated key corresponds to: itself, or for a plural
// form English does not have, English's `_other`.
function englishEntry(en: Map<string, string>, key: string): string | undefined {
  if (en.has(key)) return en.get(key);
  if (PLURAL.test(key)) return en.get(key.replace(PLURAL, '_other'));
  return undefined;
}

const english = resources.en as Record<string, Catalog>;
const translations = Object.entries(resources as Record<string, Record<string, Catalog>>).filter(
  ([lng]) => lng !== 'en',
);

describe('translation catalogs', () => {
  it('has a catalog for every language offered, and offers every catalog', () => {
    expect(Object.keys(resources).sort()).toEqual(LANGUAGES.map((l) => l.code).sort());
  });

  describe.each(translations)('%s', (lng, catalogs) => {
    it('has the namespaces English has', () => {
      expect(Object.keys(catalogs).sort()).toEqual(Object.keys(english).sort());
    });

    describe.each(Object.keys(english))('%s', (ns) => {
      const en = flatten(english[ns]!);
      const translated = flatten(catalogs[ns] ?? {});

      it('has exactly the keys English has', () => {
        const expected = expectedKeys(en, lng);
        const missing = [...expected].filter((k) => !translated.has(k));
        const extra = [...translated.keys()].filter((k) => !expected.has(k));
        expect({ missing, extra }).toEqual({ missing: [], extra: [] });
      });

      it("keeps each entry's placeholders and markup", () => {
        const differing = [...translated]
          .filter(([key, text]) => {
            const source = englishEntry(en, key);
            return source !== undefined && tokens(text).join() !== tokens(source).join();
          })
          .map(([key]) => key);
        expect(differing).toEqual([]);
      });

      it('translates no entry to an empty string', () => {
        const empty = [...translated].filter(([, text]) => text.trim() === '').map(([key]) => key);
        expect(empty).toEqual([]);
      });
    });
  });
});
