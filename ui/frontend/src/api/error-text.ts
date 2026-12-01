/**
 * Turns a failed call into the text shown to the user: the server's message
 * when there is one, otherwise the caller's per-action fallback. Every place
 * that shows an API error goes through here, so how server errors become
 * display text (and, later, their translation by error code) lives in one
 * place.
 */
export function errorText(err: unknown, fallback: string): string {
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}
