// Apple keyboards open the Command menu with ⌘ K; Ctrl K deletes to the end of
// the line in a text field there.
const isApple = /Mac|iPhone|iPad/.test(navigator.platform);

/** The shortcut that opens the Command menu, as shown and as aria-keyshortcuts names it. */
export const commandMenuKeys = isApple
  ? { label: '⌘ K', aria: 'Meta+K' }
  : { label: 'Ctrl K', aria: 'Control+K' };

/** Whether a key press is the Command menu's shortcut. */
export function isCommandMenuShortcut(e: KeyboardEvent): boolean {
  const [modifier, other] = isApple ? [e.metaKey, e.ctrlKey] : [e.ctrlKey, e.metaKey];
  return e.key.toLowerCase() === 'k' && modifier && !other && !e.altKey && !e.shiftKey;
}
