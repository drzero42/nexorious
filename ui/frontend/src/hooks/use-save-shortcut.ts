import { useEffect, useEffectEvent } from 'react';
import { withCommandKey } from '@/lib/command-key';
import { isDialogOpen } from '@/lib/open-dialog';

/**
 * Saves with Ctrl Enter (⌘ Enter on Apple keyboards) from anywhere on a page,
 * unless saving is disabled. An open dialog, dropdown or popover keeps the key.
 */
export function useSaveShortcut(save: () => void, disabled: boolean) {
  const onKeyDown = useEffectEvent((e: KeyboardEvent) => {
    if (e.key !== 'Enter' || !withCommandKey(e) || isDialogOpen()) return;
    if (e.target instanceof Element && e.target.closest('[data-radix-popper-content-wrapper]')) {
      return;
    }
    // Before the focused control sees it: the notes editor would add a line,
    // and a button would be pressed.
    e.preventDefault();
    e.stopPropagation();
    if (!disabled && !e.repeat) save();
  });

  useEffect(() => {
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, []);
}
