import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { CircleDashed, Edit, Heart, HeartOff, Library, ListPlus, Tag, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { GAME_SHORTCUTS } from '@/components/keyboard-shortcuts/shortcuts';
import { useChangeUserGame } from '@/hooks/use-games';
import { setGameReturn } from '@/lib/game-return';
import type { UserGame } from '@/types';
import { useCurrentGame, type CurrentGame } from './current-game';
import type { GameStepName } from './game-step';
import type { CommandEntry } from './use-command-entries';

/** A dialog the menu gives way to. */
export interface GameDialog {
  kind: 'move' | 'remove';
  game: UserGame;
}

/** Opens the current game's Edit page. */
export function openEditPage(navigate: ReturnType<typeof useNavigate>, current: CurrentGame) {
  // The Edit page leads to the game's page, and that one's Back here.
  if (current.list) setGameReturn(current.list);
  void navigate({ to: '/games/$id/edit', params: { id: current.id } });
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
  const { mutateAsync: changeGame } = useChangeUserGame(current?.id ?? '');

  if (!current || !game) return { title: '', entries: [] };
  const { title } = game.game;

  const setLoved = async (isLoved: boolean) => {
    try {
      await changeGame({ isLoved });
    } catch (err) {
      toast.error(errorText(err, t('edit.updateFailed', { ns: 'games' })));
    }
  };

  const entries: CommandEntry[] = [
    {
      id: stepEntryId('status'),
      label: t('commandMenu.game.setStatus'),
      icon: <CircleDashed />,
      shortcut: [GAME_SHORTCUTS.status],
      then: 'stay',
      run: () => onStep('status'),
    },
    {
      id: 'game:love',
      label: game.is_loved ? t('commandMenu.game.unlove') : t('commandMenu.game.love'),
      icon: game.is_loved ? <HeartOff /> : <Heart />,
      shortcut: [GAME_SHORTCUTS.love],
      then: 'return',
      run: () => void setLoved(!game.is_loved),
    },
    {
      id: stepEntryId('pools'),
      label: t('commandMenu.game.poolsStep'),
      icon: <ListPlus />,
      shortcut: [GAME_SHORTCUTS.pools],
      then: 'stay',
      run: () => onStep('pools'),
    },
    {
      id: stepEntryId('tags'),
      label: t('commandMenu.game.tagsStep'),
      icon: <Tag />,
      shortcut: [GAME_SHORTCUTS.tags],
      then: 'stay',
      run: () => onStep('tags'),
    },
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
      id: 'game:remove',
      label: t('remove', { ns: 'common' }),
      icon: <Trash2 />,
      run: () => onDialog({ kind: 'remove', game }),
    },
  ];
  return { title, entries };
}
