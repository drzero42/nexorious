import { useEffect, useEffectEvent } from 'react';
import { withCommandKey } from '@/lib/command-key';
import { isDialogOpen } from '@/lib/open-dialog';

/**
 * Calls back when Ctrl Enter (⌘ Enter on Apple keyboards) is pressed, before
 * the focused control sees it: the notes editor would add a line, and a button
 * would be pressed. The key is only used up when the callback returns true.
 */
function useCommandEnter(onPress: (target: Element, repeat: boolean) => boolean) {
  const onKeyDown = useEffectEvent((e: KeyboardEvent) => {
    if (e.key !== 'Enter' || !withCommandKey(e) || !(e.target instanceof Element)) return;
    if (!onPress(e.target, e.repeat)) return;
    e.preventDefault();
    e.stopPropagation();
  });

  useEffect(() => {
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, []);
}

/**
 * Saves with Ctrl Enter from anywhere on a page without a form, unless saving
 * is disabled. An open dialog, dropdown or popover keeps the key.
 */
export function useSaveShortcut(save: () => void, disabled: boolean) {
  useCommandEnter((target, repeat) => {
    if (isDialogOpen() || target.closest('[data-radix-popper-content-wrapper]')) return false;
    if (!disabled && !repeat) save();
    return true;
  });
}

/** Submits the form around the focused control with Ctrl Enter, in the whole app. */
export function useSubmitShortcut() {
  useCommandEnter((target, repeat) => {
    const submit = target.closest('form')?.querySelector<HTMLButtonElement>('[type="submit"]');
    if (!submit) return false;
    // A disabled button is not pressed, so the form decides when it can be sent.
    if (!repeat) submit.click();
    return true;
  });
}
