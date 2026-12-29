// Apple keyboards use ⌘ where others use Ctrl; in a text field there, Ctrl with
// a letter edits the text.
const isApple = /Mac|iPhone|iPad/.test(navigator.platform);

/** The key held for the app's shortcuts with a modifier, as shown and as aria-keyshortcuts names it. */
export const commandKey = isApple
  ? { label: '⌘', aria: 'Meta' }
  : { label: 'Ctrl', aria: 'Control' };

/** Whether a key is pressed with that key held, and no other modifier. */
export function withCommandKey(e: KeyboardEvent): boolean {
  const [modifier, other] = isApple ? [e.metaKey, e.ctrlKey] : [e.ctrlKey, e.metaKey];
  return modifier && !other && !e.altKey && !e.shiftKey;
}
