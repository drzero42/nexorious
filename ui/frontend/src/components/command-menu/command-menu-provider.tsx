import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { useMediaQuery } from '@/hooks/use-media-query';
import { cn } from '@/lib/utils';
import { CommandMenu } from './command-menu';
import { OpenCommandMenuContext } from './context';
import { isCommandMenuShortcut } from './shortcut';

/**
 * Whether a dialog is open. A popover has the dialog role too, but it is not a
 * dialog to the user: the menu opens over it, and it closes.
 */
function isDialogOpen(): boolean {
  const dialogs = document.querySelectorAll(
    ':is([role="dialog"], [role="alertdialog"])[data-state="open"]',
  );
  return [...dialogs].some((d) => !d.closest('[data-radix-popper-content-wrapper]'));
}

/**
 * The Command menu around the signed-in app: its shortcut works on every page,
 * also while typing in a text field, and does nothing while another dialog is
 * open. Below md the menu fills the screen, presented as finding a game.
 */
export function CommandMenuProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = useState(false);
  const isMobile = useMediaQuery('(max-width: 767px)');
  // Where the focus was when the menu opened, and goes back to when it closes;
  // the dialog has no trigger to return to. Nowhere once an item was picked:
  // the page it opens decides.
  const returnFocusTo = useRef<Element | null>(null);

  const openMenu = useCallback(() => {
    returnFocusTo.current = document.activeElement;
    setOpen(true);
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!isCommandMenuShortcut(e)) return;
      // Also when nothing opens, so the browser's own shortcut stays quiet.
      e.preventDefault();
      if (e.repeat) return;
      if (open) setOpen(false);
      else if (!isDialogOpen()) openMenu();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, openMenu]);

  return (
    <OpenCommandMenuContext.Provider value={openMenu}>
      {children}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            if (returnFocusTo.current instanceof HTMLElement) returnFocusTo.current.focus();
          }}
          className={cn(
            'flex flex-col gap-0 overflow-hidden p-0 md:h-[min(30rem,calc(100dvh-4rem))] md:max-w-xl',
            'max-md:inset-0 max-md:h-dvh max-md:max-h-none max-md:w-full max-md:max-w-none max-md:translate-x-0 max-md:translate-y-0 max-md:rounded-none max-md:border-0',
            'max-md:pt-[env(safe-area-inset-top)] max-md:pr-[env(safe-area-inset-right)] max-md:pb-[env(safe-area-inset-bottom)] max-md:pl-[env(safe-area-inset-left)]',
            'max-md:[&>button]:top-[calc(1rem+env(safe-area-inset-top))]',
          )}
        >
          <DialogHeader className="px-4 pt-4 pb-2 text-left md:sr-only">
            <DialogTitle>
              {isMobile ? t('commandMenu.mobileTitle') : t('commandMenu.title')}
            </DialogTitle>
            <DialogDescription>
              {isMobile ? t('commandMenu.mobileDescription') : t('commandMenu.placeholder')}
            </DialogDescription>
          </DialogHeader>
          <CommandMenu
            findFirst={isMobile}
            onPick={() => {
              returnFocusTo.current = null;
              setOpen(false);
            }}
          />
        </DialogContent>
      </Dialog>
    </OpenCommandMenuContext.Provider>
  );
}
