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
    const options = codeOptions(err.params);
    if (i18n.exists(err.code, options)) {
      return i18n.t(err.code as never, options) as string;
    }
  }
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}

/**
 * The i18next options a server code's catalog text is looked up with, for an
 * API error and a job or item failure alike. The params go under `replace`, so
 * a param named like an i18next option (`lng`, `context`, `ns`) only fills its
 * placeholder; `count` is passed as the option too, so it picks the plural
 * form.
 */
export function codeOptions(params: Record<string, unknown> | null | undefined) {
  const replace = params ?? {};
  return {
    ns: 'errors',
    replace,
    ...(typeof replace.count === 'number' ? { count: replace.count } : {}),
  } as const;
}
