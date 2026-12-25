import { useEffect, useEffectEvent, useRef } from 'react';
import { useSettings } from '@/hooks/use-settings';
import { dropListFocus, moveListFocus, type Direction } from '@/lib/list-focus';
import { isDialogOpen } from '@/lib/open-dialog';
import {
  GAME_SHORTCUTS,
  OVERLAY_SHORTCUT,
  PAGE_SHORTCUTS,
  REVIEW_SHORTCUTS,
  type GameShortcut,
  type ReviewShortcut,
} from './shortcuts';

const MODIFIERS = ['Shift', 'Control', 'Alt', 'AltGraph', 'Meta', 'CapsLock'];

const MOVES: Record<string, Direction> = {
  J: 'next',
  K: 'previous',
  ArrowUp: 'up',
  ArrowDown: 'down',
  ArrowLeft: 'left',
  ArrowRight: 'right',
};

// Where a key types or picks an option: text fields, dropdowns, and whatever is
// inside an open menu or popover.
const KEEPS_KEYS = [
  'input:not([type="checkbox"]):not([type="radio"]):not([type="button"]):not([type="submit"])',
  'textarea',
  'select',
  '[contenteditable]:not([contenteditable="false"])',
  '[role="textbox"]',
  '[role="combobox"]',
  '[role="listbox"]',
  '[role="menu"]',
  '[data-radix-popper-content-wrapper]',
].join(', ');

/** Whether dnd-kit is dragging something: it then takes the keys itself. */
function isDragging(): boolean {
  return !!document.querySelector('[aria-roledescription="sortable"][aria-pressed="true"]');
}

function entryOf<K extends string>(keys: Record<K, string>, key: string): K | undefined {
  return (Object.keys(keys) as K[]).find((name) => keys[name] === key);
}

/** Presses the focused Unmatched game's button for it; returns false without one. */
function reviewUnmatched(action: ReviewShortcut): boolean {
  const button = document.activeElement
    ?.closest('[data-unmatched-ids]')
    ?.querySelector<HTMLElement>(`[data-review="${action}"]`);
  button?.click();
  return !!button;
}

interface ShortcutActions {
  /** Whether the page is a list to move through: of games, pools or Unmatched games. */
  onList: boolean;
  goTo: (path: string) => void;
  /** Acts on the current game; returns false without one. */
  actOnGame: (action: GameShortcut) => boolean;
  openOverlay: () => void;
}

/** Whether the user has the shortcuts on; not before that is known. */
export function useShortcutsEnabled(): boolean {
  const { data: settings } = useSettings();
  return settings?.keyboardShortcuts ?? false;
}

/** Listens for the single-key shortcuts, unless the user turned them off. */
export function useShortcuts({ onList, goTo, actOnGame, openOverlay }: ShortcutActions) {
  const enabled = useShortcutsEnabled();
  // G was pressed: the next key picks a page, whatever else it does.
  const pickingPage = useRef(false);

  /** Does what a key is for; returns whether it was for anything. */
  const run = (e: KeyboardEvent, afterG: boolean): boolean => {
    // `/` and `?` go by the character: some layouts need Shift for them.
    if (!afterG && !e.repeat && e.key === '/') {
      const search = document.querySelector<HTMLElement>('[data-page-search]');
      search?.focus();
      return !!search;
    }
    if (!afterG && !e.repeat && e.key === OVERLAY_SHORTCUT) {
      openOverlay();
      return true;
    }
    if (e.shiftKey) return false;

    const key = e.key.length === 1 ? e.key.toUpperCase() : e.key;
    if (key === 'G') {
      pickingPage.current = true;
      return true;
    }
    if (afterG) {
      const page = entryOf(PAGE_SHORTCUTS, key);
      if (page) goTo(page);
      return !!page;
    }
    if (onList && key in MOVES) return moveListFocus(MOVES[key]);
    if (e.repeat) return false;
    if (key === 'Escape') return onList && dropListFocus();
    const review = entryOf(REVIEW_SHORTCUTS, key);
    if (review) return reviewUnmatched(review);
    const action = entryOf(GAME_SHORTCUTS, key);
    return !!action && actOnGame(action);
  };

  const onKeyDown = useEffectEvent((e: KeyboardEvent) => {
    if (MODIFIERS.includes(e.key)) return;
    const afterG = pickingPage.current;
    pickingPage.current = false;
    if (!enabled || e.defaultPrevented || e.isComposing) return;
    if (e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.target instanceof Element && e.target.closest(KEEPS_KEYS)) return;
    if (isDialogOpen() || isDragging()) return;
    if (run(e, afterG)) e.preventDefault();
  });

  useEffect(() => {
    const forgetG = () => {
      pickingPage.current = false;
    };
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('pointerdown', forgetG);
    window.addEventListener('blur', forgetG);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('pointerdown', forgetG);
      window.removeEventListener('blur', forgetG);
    };
  }, []);
}
