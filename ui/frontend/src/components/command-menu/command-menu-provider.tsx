import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { MoveToLibraryDialog } from '@/components/games/move-to-library-dialog';
import { RemoveGameDialog } from '@/components/games/remove-game-dialog';
import type { GameShortcut } from '@/components/keyboard-shortcuts/shortcuts';
import { ShortcutsDialog } from '@/components/keyboard-shortcuts/shortcuts-dialog';
import { useShortcuts } from '@/components/keyboard-shortcuts/use-shortcuts';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { useMediaQuery } from '@/hooks/use-media-query';
import { forgetWanted, keepListFocus } from '@/lib/list-focus';
import { navigateToGameReturn } from '@/lib/game-return';
import { isDialogOpen } from '@/lib/open-dialog';
import { cn } from '@/lib/utils';
import { CommandMenu } from './command-menu';
import { OpenCommandMenuContext } from './context';
import { findCurrentGame, findFetched, listAt, type CurrentGame } from './current-game';
import { GameStep } from './game-step';
import { RemoveCopyDialog } from './remove-copy-dialog';
import { isCommandMenuShortcut } from './shortcut';
import type { GameStepAt, GameStepName } from './step-props';
import { openEditPage, stepEntryId, useToggleLove, type GameDialog } from './use-game-entries';

/**
 * The Command menu around the signed-in app: its shortcut works on every page,
 * also while typing in a text field, and does nothing while another dialog is
 * open. Below md the menu fills the screen, presented as finding a game. The
 * single-key shortcuts and the overlay that lists them are here too: they act
 * on the same current game.
 */
export function CommandMenuProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = useState(false);
  const isMobile = useMediaQuery('(max-width: 767px)');
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const location = useRouterState({ select: (s) => s.location });
  // The game that was current when the menu opened: the menu, its steps and
  // the dialogs it opens keep to it, also when it leaves the list behind them.
  const [current, setCurrent] = useState<CurrentGame | null>(null);
  // The steps the user is in, the open one last; none while the menu itself shows.
  const [steps, setSteps] = useState<GameStepAt[]>([]);
  const step = steps.at(-1);
  // The step was opened by its own shortcut, not from the menu: Esc closes it.
  const [openedAtStep, setOpenedAtStep] = useState(false);
  // The item that opened the step the user came back from.
  const [cameFrom, setCameFrom] = useState<string | null>(null);
  const [gameDialog, setGameDialog] = useState<GameDialog | null>(null);
  const [overlayOpen, setOverlayOpen] = useState(false);
  // Where the focus was when the menu opened, and goes back to when the menu,
  // or a dialog opened from it, closes: neither has a trigger to return to.
  const openedFrom = useRef<Element | null>(null);
  // Not once an item was picked that opens something: that decides.
  const returnFocus = useRef(true);

  const openMenuAt = useCallback(
    (firstStep: GameStepName | null) => {
      openedFrom.current = document.activeElement;
      returnFocus.current = true;
      setCurrent(findCurrentGame(location, document.activeElement, queryClient));
      setSteps(firstStep ? [{ name: firstStep }] : []);
      setOpenedAtStep(firstStep !== null);
      setCameFrom(null);
      setOpen(true);
    },
    [location, queryClient],
  );
  const openMenu = useCallback(() => openMenuAt(null), [openMenuAt]);

  const closeMenu = (withFocusReturned: boolean) => {
    returnFocus.current = withFocusReturned;
    setOpen(false);
  };
  const leaveStep = () => {
    if (!step) return;
    setCameFrom(step.picked ?? stepEntryId(step.name));
    setOpenedAtStep(false);
    setSteps(steps.slice(0, -1));
  };
  const openStep = (next: GameStepAt) => {
    setCameFrom(null);
    setSteps([...steps, next]);
  };
  const focusOpenedFrom = (e: Event) => {
    e.preventDefault();
    if (openedFrom.current instanceof HTMLElement) openedFrom.current.focus();
  };
  const dialogProps = {
    open: true,
    onOpenChange: (isOpen: boolean) => {
      if (!isOpen) setGameDialog(null);
    },
    onCloseAutoFocus: focusOpenedFrom,
  };

  const { pathname } = location;
  const onList = listAt(location) !== undefined || /^\/(pools|sync\/[^/]+)\/?$/.test(pathname);
  useEffect(() => {
    if (onList) return keepListFocus();
    forgetWanted();
  }, [onList, pathname]);

  const toggleLove = useToggleLove();
  const actOnGame = (action: GameShortcut): boolean => {
    const acted = findCurrentGame(location, document.activeElement, queryClient);
    const game = acted && findFetched(queryClient, acted.id);
    if (!game) return false;
    if (action === 'edit') openEditPage(navigate, acted);
    else if (action === 'love') toggleLove(game);
    else openMenuAt(action);
    return true;
  };
  useShortcuts({
    onList,
    goTo: (path) => void navigate({ to: path }),
    actOnGame,
    openOverlay: () => {
      openedFrom.current = document.activeElement;
      setOverlayOpen(true);
    },
  });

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
            if (returnFocus.current) focusOpenedFrom(e);
            else e.preventDefault();
          }}
          onEscapeKeyDown={(e) => {
            if (!step || openedAtStep) return;
            e.preventDefault();
            leaveStep();
          }}
          className={cn(
            'flex flex-col gap-0 overflow-hidden p-0 md:h-[min(30rem,calc(100dvh-4rem))] md:max-w-xl',
            'max-md:inset-0 max-md:h-dvh max-md:max-h-none max-md:w-full max-md:max-w-none max-md:translate-x-0 max-md:translate-y-0 max-md:rounded-none max-md:border-0',
            'max-md:pt-[env(safe-area-inset-top)] max-md:pr-[env(safe-area-inset-right)] max-md:pb-[env(safe-area-inset-bottom)] max-md:pl-[env(safe-area-inset-left)]',
            'max-md:[&>button]:top-[calc(1rem+env(safe-area-inset-top))]',
          )}
        >
          {step && current ? (
            <GameStep
              key={steps.length}
              step={step.name}
              picked={step.picked}
              initialItem={cameFrom}
              onNext={(picked) => openStep({ name: step.name, picked })}
              current={current}
              onBack={leaveStep}
              onDone={() => closeMenu(true)}
              onDialog={(dialog) => {
                closeMenu(false);
                setGameDialog(dialog);
              }}
            />
          ) : (
            <>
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
                current={current}
                initialItem={cameFrom}
                onPick={closeMenu}
                onStep={(name) => openStep({ name })}
                onDialog={setGameDialog}
                onShortcuts={() => setOverlayOpen(true)}
              />
            </>
          )}
        </DialogContent>
      </Dialog>
      <ShortcutsDialog
        open={overlayOpen}
        onOpenChange={setOverlayOpen}
        onCloseAutoFocus={focusOpenedFrom}
      />
      {gameDialog?.kind === 'move' && (
        <MoveToLibraryDialog game={gameDialog.game} {...dialogProps} />
      )}
      {gameDialog?.kind === 'removeCopy' && (
        <RemoveCopyDialog game={gameDialog.game} copy={gameDialog.copy} {...dialogProps} />
      )}
      {current && gameDialog?.kind === 'remove' && (
        <RemoveGameDialog
          userGameId={current.id}
          title={gameDialog.game.game.title}
          onRemoved={() => {
            // On its own page, as that page's Remove; in a list, the user stays.
            if (!current.list) navigateToGameReturn(navigate, current.id);
          }}
          {...dialogProps}
        />
      )}
    </OpenCommandMenuContext.Provider>
  );
}
