import { useState } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { ListChecks, Plus } from 'lucide-react';
import type { FoundGame, FoundPool } from '@/api/search';
import { ShortcutKeys } from '@/components/keyboard-shortcuts/shortcut-keys';
import { useShortcutsEnabled } from '@/components/keyboard-shortcuts/use-shortcuts';
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { useDebouncedValue } from '@/hooks/use-debounced-value';
import { gameKeys } from '@/hooks/use-games';
import { useCommandMenuSearch } from '@/hooks/use-command-menu-search';
import { setGameReturn, setReturnToGame } from '@/lib/game-return';
import type { UserGame } from '@/types';
import { userGameIdOf, type CurrentGame } from './current-game';
import { FoundGameRow } from './found-game-row';
import type { GameStepName } from './step-props';
import { labelMatches } from './label-matches';
import { useCommandEntries, type CommandEntry } from './use-command-entries';
import { useGameEntries, type GameDialog } from './use-game-entries';
import { useItemSelection } from './use-item-selection';

const ADD_QUERY = 'add-query';

interface CommandMenuProps {
  /** List what was found before the pages and the things to do. */
  findFirst: boolean;
  /** The game to act on, if any. */
  current: CurrentGame | null;
  /** The item selected to start with, when it is listed; else the first. */
  initialItem: string | null;
  /** An item was picked and the menu closes, giving the focus back or not. */
  onPick: (returnFocus: boolean) => void;
  onStep: (step: GameStepName) => void;
  onDialog: (dialog: GameDialog) => void;
  /** Opens the overlay that lists the keyboard shortcuts. */
  onShortcuts: () => void;
}

/** The Command menu's search box and list. Mounted anew each time it is shown. */
export function CommandMenu({
  findFirst,
  current,
  initialItem,
  onPick,
  onStep,
  onDialog,
  onShortcuts,
}: CommandMenuProps) {
  const { t } = useTranslation('shell');
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { pages, actions } = useCommandEntries(onShortcuts);
  const shortcutsEnabled = useShortcutsEnabled();
  const { title: gameTitle, entries: gameEntries } = useGameEntries(current, onStep, onDialog);

  const [input, setInput] = useState('');

  const query = input.trim();
  const searched = useDebouncedValue(query, 150);
  const { data, isPlaceholderData, isError, isFetching } = useCommandMenuSearch(searched);
  const isSearching = query !== searched || isPlaceholderData || (isFetching && !data);

  const shown = (entries: CommandEntry[]) =>
    query === '' ? entries : entries.filter((e) => labelMatches(e.label, query));
  const shownGameEntries = shown(gameEntries);
  const shownPages = shown(pages);
  const shownActions = shown(actions);
  const games = query === '' ? [] : (data?.games ?? []);
  const pools = query === '' ? [] : (data?.pools ?? []);

  const commandIds = [...shownGameEntries, ...shownPages, ...shownActions]
    .filter((e) => !e.disabled)
    .map((e) => e.id);
  const foundIds = [...games, ...pools].map((found) => found.id);
  const { first, selected, select, selectFirst } = useItemSelection(
    [
      ...(findFirst ? [...foundIds, ...commandIds] : [...commandIds, ...foundIds]),
      ...(query === '' ? [] : [ADD_QUERY]),
    ],
    initialItem,
  );

  const pick = (run: () => void, then?: CommandEntry['then']) => () => {
    if (then !== 'stay') onPick(then === 'return');
    run();
  };

  const openGame = (game: FoundGame) => {
    const currentId = userGameIdOf(pathname);
    const current =
      currentId && queryClient.getQueryData<UserGame>(gameKeys.detail(currentId))?.game;
    if (currentId && current) setReturnToGame(currentId, current.title);
    else setGameReturn({ to: '/games', label: 'games' });
    void navigate({ to: '/games/$id', params: { id: game.id } });
  };
  const openPool = (pool: FoundPool) =>
    void navigate({ to: '/pools/$id', params: { id: pool.id } });

  const commandGroup = (heading: string, entries: CommandEntry[]) =>
    entries.length > 0 && (
      <CommandGroup heading={heading}>
        {entries.map((e) => (
          <CommandItem key={e.id} value={e.id} disabled={e.disabled} onSelect={pick(e.run, e.then)}>
            {e.icon}
            {e.label}
            {shortcutsEnabled && e.shortcut && (
              <span aria-hidden="true" className="ml-auto">
                <ShortcutKeys keys={e.shortcut} />
              </span>
            )}
          </CommandItem>
        ))}
      </CommandGroup>
    );

  const commands = (
    <>
      {commandGroup(gameTitle, shownGameEntries)}
      {commandGroup(t('commandMenu.goTo'), shownPages)}
      {commandGroup(t('commandMenu.do'), shownActions)}
    </>
  );

  const note = isError
    ? t('commandMenu.searchFailed')
    : games.length > 0
      ? data?.more_games && t('commandMenu.moreGames', { count: games.length })
      : isSearching
        ? t('commandMenu.searching')
        : t('commandMenu.noGames');

  const found = query !== '' && (
    <>
      {games.length > 0 && (
        <CommandGroup heading={t('commandMenu.games')}>
          {games.map((game) => (
            <CommandItem
              key={game.id}
              value={game.id}
              className="gap-3"
              onSelect={pick(() => openGame(game))}
            >
              <FoundGameRow game={game} />
            </CommandItem>
          ))}
        </CommandGroup>
      )}
      {note && (
        <p role="status" className="px-3 py-2 text-body-sm text-muted-foreground">
          {note}
        </p>
      )}
      {pools.length > 0 && (
        <CommandGroup heading={t('commandMenu.pools')}>
          {pools.map((pool) => (
            <CommandItem key={pool.id} value={pool.id} onSelect={pick(() => openPool(pool))}>
              <ListChecks />
              {pool.name}
            </CommandItem>
          ))}
        </CommandGroup>
      )}
    </>
  );

  return (
    <Command
      label={t('commandMenu.title')}
      shouldFilter={false}
      value={selected}
      onValueChange={select}
      className="min-h-0 flex-1 rounded-none"
    >
      <CommandInput
        autoFocus
        value={input}
        onValueChange={(value) => {
          setInput(value);
          selectFirst();
        }}
        onKeyDown={(e) => {
          // The first item is about to change: Enter must not open a game found
          // for the query before, or add one the running search will find.
          if (
            e.key === 'Enter' &&
            isSearching &&
            selected === first &&
            !commandIds.includes(first)
          ) {
            e.stopPropagation();
          }
        }}
        placeholder={t('commandMenu.placeholder')}
        className="pr-8 text-base md:text-sm"
      />
      <CommandList className="max-h-none flex-1">
        {findFirst ? (
          <>
            {found}
            {commands}
          </>
        ) : (
          <>
            {commands}
            {found}
          </>
        )}
        {query !== '' && (
          <CommandGroup>
            <CommandItem
              value={ADD_QUERY}
              onSelect={pick(() => void navigate({ to: '/games/add', search: { q: query } }))}
            >
              <Plus />
              {t('commandMenu.addQuery', { query })}
            </CommandItem>
          </CommandGroup>
        )}
      </CommandList>
    </Command>
  );
}
