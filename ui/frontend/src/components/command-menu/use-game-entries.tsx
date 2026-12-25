import type { ReactNode } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import {
  Calendar,
  CircleDashed,
  Clock,
  Edit,
  Heart,
  HeartOff,
  KeyRound,
  Library,
  ListPlus,
  MonitorUp,
  MonitorX,
  NotebookPen,
  Star,
  Tag,
  Trash2,
} from 'lucide-react';
import { GAME_SHORTCUTS } from '@/components/keyboard-shortcuts/shortcuts';
import { useHoursSynced } from '@/hooks/use-hours-synced';
import { useChangeUserGameCopies, useToggleLoved } from '@/hooks/use-games';
import { setGameReturn } from '@/lib/game-return';
import { NOTES_HASH } from '@/lib/notes-hash';
import type { UserGame, UserGamePlatform } from '@/types';
import { useCurrentGame, type CurrentGame } from './current-game';
import type { GameStepName } from './step-props';
import type { CommandEntry } from './use-command-entries';
import { useShowFailure } from './use-show-failure';

/** A dialog the menu gives way to. */
export type GameDialog =
  | { kind: 'move' | 'remove'; game: UserGame }
  | { kind: 'removeCopy'; game: UserGame; copy: UserGamePlatform };

/** Loves or unloves a game, and says so when that fails. */
export function useToggleLove(): (game: UserGame) => void {
  const showFailure = useShowFailure();
  const toggleLoved = useToggleLoved();
  return (game) => showFailure(toggleLoved(game));
}

/** Opens the current game's Edit page, with the cursor in the notes if asked. */
export function openEditPage(
  navigate: ReturnType<typeof useNavigate>,
  current: CurrentGame,
  inNotes = false,
) {
  // The Edit page leads to the game's page, and that one's Back here.
  if (current.list) setGameReturn(current.list);
  void navigate({
    to: '/games/$id/edit',
    params: { id: current.id },
    hash: inNotes ? NOTES_HASH : undefined,
  });
}

/** The id of the item that opens a step. */
export function stepEntryId(step: GameStepName): string {
  return `game:${step}`;
}

/** The things to do with the current game, under its title; none without one. */
export function useGameEntries(
  current: CurrentGame | null,
  onStep: (step: GameStepName) => void,
  onDialog: (dialog: GameDialog) => void,
): { title: string; entries: CommandEntry[] } {
  const { t } = useTranslation(['shell', 'games', 'common']);
  const navigate = useNavigate();
  const { data: game } = useCurrentGame(current);
  const toggleLove = useToggleLove();
  const isHoursSynced = useHoursSynced();
  const { adding } = useChangeUserGameCopies(current?.id ?? '');

  if (!current || !game) return { title: '', entries: [] };
  const { title } = game.game;

  const stepEntry = (
    step: GameStepName,
    label: string,
    icon: ReactNode,
    shortcut?: string,
  ): CommandEntry => ({
    id: stepEntryId(step),
    label,
    icon,
    shortcut: shortcut ? [shortcut] : undefined,
    then: 'stay',
    run: () => onStep(step),
  });
  const copies = game.platforms;
  const [onlyCopy] = copies.length === 1 && adding.length === 0 ? copies : [];

  // A Wishlist game has no Copies; Move to library gives it its first.
  const copyEntries: CommandEntry[] = [];
  if (!game.is_wishlisted) {
    copyEntries.push(stepEntry('addCopy', t('commandMenu.game.addCopy'), <MonitorUp />));
  }
  if (!game.is_wishlisted && copies.length > 0) {
    copyEntries.push(stepEntry('ownership', t('commandMenu.game.setOwnership'), <KeyRound />));
    if (copies.some((copy) => !isHoursSynced(copy.storefront))) {
      copyEntries.push(stepEntry('hours', t('commandMenu.game.setHours'), <Clock />));
    }
    copyEntries.push(stepEntry('acquired', t('commandMenu.game.setAcquired'), <Calendar />), {
      ...stepEntry('removeCopy', t('commandMenu.game.removeCopy'), <MonitorX />),
      ...(onlyCopy && {
        then: undefined,
        run: () => onDialog({ kind: 'removeCopy', game, copy: onlyCopy }),
      }),
    });
  }

  const entries: CommandEntry[] = [
    stepEntry('status', t('commandMenu.game.setStatus'), <CircleDashed />, GAME_SHORTCUTS.status),
    stepEntry('rating', t('commandMenu.game.setRating'), <Star />),
    {
      id: 'game:love',
      label: game.is_loved ? t('commandMenu.game.unlove') : t('commandMenu.game.love'),
      icon: game.is_loved ? <HeartOff /> : <Heart />,
      shortcut: [GAME_SHORTCUTS.love],
      then: 'return',
      run: () => toggleLove(game),
    },
    stepEntry('pools', t('commandMenu.game.poolsStep'), <ListPlus />, GAME_SHORTCUTS.pools),
    stepEntry('tags', t('commandMenu.game.tagsStep'), <Tag />, GAME_SHORTCUTS.tags),
    ...copyEntries,
    ...(game.is_wishlisted
      ? [
          {
            id: 'game:move',
            label: t('detail.moveToLibrary', { ns: 'games' }),
            icon: <Library />,
            run: () => onDialog({ kind: 'move', game }),
          },
        ]
      : []),
    {
      id: 'game:edit',
      label: t('edit', { ns: 'common' }),
      icon: <Edit />,
      shortcut: [GAME_SHORTCUTS.edit],
      run: () => openEditPage(navigate, current),
    },
    {
      id: 'game:notes',
      label: t('commandMenu.game.editNotes'),
      icon: <NotebookPen />,
      run: () => openEditPage(navigate, current, true),
    },
    {
      id: 'game:remove',
      label: t('remove', { ns: 'common' }),
      icon: <Trash2 />,
      run: () => onDialog({ kind: 'remove', game }),
    },
  ];
  return { title, entries };
}
