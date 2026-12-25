import { useState } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { ListChecks, Plus } from 'lucide-react';
import type { FoundGame, FoundPool } from '@/api/search';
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
import { FoundGameRow } from './found-game-row';
import { useCommandEntries, type CommandEntry } from './use-command-entries';

const ADD_QUERY = 'add-query';

// Lower case, without accents, split into words.
function wordsOf(text: string): string[] {
  return text
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean);
}

/** Whether every word typed starts a word of the label. */
function labelMatches(label: string, query: string): boolean {
  const typed = wordsOf(query);
  const words = wordsOf(label);
  return typed.length > 0 && typed.every((w) => words.some((l) => l.startsWith(w)));
}

/** The user game whose page or Edit page a path is, if any. */
function userGameIdOf(pathname: string): string | undefined {
  const id = /^\/games\/([^/]+)(?:\/edit)?\/?$/.exec(pathname)?.[1];
  return id === 'add' ? undefined : id;
}

interface CommandMenuProps {
  /** List what was found before the pages and the things to do. */
  findFirst: boolean;
  /** An item was picked; the menu closes. */
  onPick: () => void;
}

/** The Command menu's search box and list. Mounted anew each time it opens. */
export function CommandMenu({ findFirst, onPick }: CommandMenuProps) {
  const { t } = useTranslation('shell');
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const { pages, actions } = useCommandEntries();

  const [input, setInput] = useState('');
  // The item the user moved to; null follows the first one, so results that
  // arrive above it take the selection.
  const [movedTo, setMovedTo] = useState<string | null>(null);

  const query = input.trim();
  const searched = useDebouncedValue(query, 150);
  const { data, isPlaceholderData, isError, isFetching } = useCommandMenuSearch(searched);
  const isSearching = query !== searched || isPlaceholderData || (isFetching && !data);

  const shown = (entries: CommandEntry[]) =>
    query === '' ? entries : entries.filter((e) => labelMatches(e.label, query));
  const shownPages = shown(pages);
  const shownActions = shown(actions);
  const games = query === '' ? [] : (data?.games ?? []);
  const pools = query === '' ? [] : (data?.pools ?? []);

  const commandIds = [...shownPages, ...shownActions].filter((e) => !e.disabled).map((e) => e.id);
  const foundIds = [...games, ...pools].map((found) => found.id);
  const ids = findFirst ? [...foundIds, ...commandIds] : [...commandIds, ...foundIds];
  const first = ids[0] ?? (query === '' ? '' : ADD_QUERY);
  const selected =
    movedTo !== null && (movedTo === ADD_QUERY || ids.includes(movedTo)) ? movedTo : first;

  const pick = (run: () => void) => () => {
    onPick();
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
          <CommandItem key={e.id} value={e.id} disabled={e.disabled} onSelect={pick(e.run)}>
            {e.icon}
            {e.label}
          </CommandItem>
        ))}
      </CommandGroup>
    );

  const commands = (
    <>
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
      onValueChange={(id) => setMovedTo(id === first ? null : id)}
      className="min-h-0 flex-1 rounded-none"
    >
      <CommandInput
        value={input}
        onValueChange={(value) => {
          setInput(value);
          setMovedTo(null);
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
