import { commandKey, withCommandKey } from '@/lib/command-key';

/** The shortcut that opens the Command menu, as shown and as aria-keyshortcuts names it. */
export const commandMenuKeys = {
  label: `${commandKey.label} K`,
  aria: `${commandKey.aria}+K`,
};

/** Whether a key press is the Command menu's shortcut. */
export function isCommandMenuShortcut(e: KeyboardEvent): boolean {
  return e.key.toLowerCase() === 'k' && withCommandKey(e);
}
