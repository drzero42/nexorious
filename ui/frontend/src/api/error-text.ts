import { i18n } from '@/i18n';
import { ApiErrorException } from './client';

/**
 * Turns a failed call into the text shown to the user, in this order: the
 * `errors` catalog's text for the server's error code, filled with the error's
 * params; the server's message; the caller's per-action fallback. An error
 * without a code, or with a code the catalogs do not know, shows the server's
 * English message. Every place that shows an API error goes through here, so
 * how server errors become display text lives in one place.
 */
export function errorText(err: unknown, fallback: string): string {
  if (err instanceof ApiErrorException && err.code) {
    const text = codeText(err.code, err.params);
    if (text !== null) return text;
  }
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}

// The part of a TFunction codeText uses: any namespace's `t` fits, as the
// lookup names its namespace.
type Translate = (
  key: never,
  options: { ns: 'errors'; replace: Record<string, unknown> },
) => unknown;

/**
 * The `errors` catalog's text for a server code, filled with its params, for
 * an API error and a job or item failure alike; null for a code the catalogs
 * do not know. The params go under `replace`, so a param named like an
 * i18next option (`lng`, `context`, `ns`) only fills its placeholder; `count`
 * is passed as the option too, so it picks the plural form. A component passes
 * the `t` of its `useTranslation`, so it shows the text again when the
 * language changes.
 */
export function codeText(
  code: string,
  params: Record<string, unknown> | null | undefined,
  t: Translate = i18n.t,
): string | null {
  const replace = params ?? {};
  const options = {
    ns: 'errors',
    replace,
    ...(typeof replace.count === 'number' ? { count: replace.count } : {}),
  } as const;
  if (!i18n.exists(code, options)) return null;
  return t(code as never, options) as string;
}
