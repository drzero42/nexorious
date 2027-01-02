import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { act, render, screen, waitFor } from '@/test/test-utils';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import { ApiErrorException } from '@/api/client';
import { BattleNetHandOverCard } from './battle-net-hand-over-card';
import * as hooks from '@/hooks';

function stubHandOver(mutateAsync = vi.fn().mockResolvedValue({ jobId: 'job-1' })) {
  vi.spyOn(hooks, 'useHandOverBattleNet').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useHandOverBattleNet>> as ReturnType<
    typeof hooks.useHandOverBattleNet
  >);
  return mutateAsync;
}

const games = '{"gameAccounts":[]}';
const classics = '{"classicGames":[]}';

describe('BattleNetHandOverCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('links to the two pages and says it never syncs by itself', () => {
    stubHandOver();
    render(<BattleNetHandOverCard isSyncing={false} />);

    expect(screen.getByRole('link', { name: /games and subscriptions page/ })).toHaveAttribute(
      'href',
      'https://account.battle.net/api/games-and-subs',
    );
    expect(screen.getByRole('link', { name: /classic games page/ })).toHaveAttribute(
      'href',
      'https://account.battle.net/api/classic-games',
    );
    expect(screen.getByText(/never syncs by itself/)).toBeInTheDocument();
  });

  it('hands over what was pasted in the two boxes', async () => {
    const mutateAsync = stubHandOver();
    render(<BattleNetHandOverCard isSyncing={false} />);

    await userEvent.click(screen.getByLabelText('Games and subscriptions'));
    await userEvent.paste(games);
    await userEvent.click(screen.getByLabelText('Classic games'));
    await userEvent.paste(classics);
    await userEvent.click(screen.getByRole('button', { name: 'Sync Battle.net' }));

    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({ gamesAndSubs: games, classicGames: classics }),
    );
  });

  it('asks for at least one page without calling the server', async () => {
    const mutateAsync = stubHandOver();
    render(<BattleNetHandOverCard isSyncing={false} />);

    await userEvent.click(screen.getByRole('button', { name: 'Sync Battle.net' }));

    expect(
      await screen.findByText('Paste the text of at least one of the two pages.'),
    ).toBeInTheDocument();
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it('shows a refused text under the box it was pasted in, and keeps it', async () => {
    stubHandOver(
      vi
        .fn()
        .mockRejectedValue(
          new ApiErrorException(
            'server-written sentence',
            400,
            undefined,
            'battle_net_classic_games_invalid',
          ),
        ),
    );
    render(<BattleNetHandOverCard isSyncing={false} />);

    await userEvent.click(screen.getByLabelText('Games and subscriptions'));
    await userEvent.paste(games);
    const classicBox = screen.getByLabelText('Classic games');
    await userEvent.click(classicBox);
    await userEvent.paste('<html>Log in</html>');
    await userEvent.click(screen.getByRole('button', { name: 'Sync Battle.net' }));

    await waitFor(() => expect(classicBox).toHaveAttribute('aria-invalid', 'true'));
    expect(classicBox).toHaveAccessibleDescription(/The text under “Classic games” is not/);
    expect(classicBox).toHaveValue('<html>Log in</html>');
    expect(screen.getByLabelText('Games and subscriptions')).not.toHaveAttribute(
      'aria-invalid',
      'true',
    );
  });

  it('cannot start a second sync while one runs', () => {
    stubHandOver();
    render(<BattleNetHandOverCard isSyncing />);
    expect(screen.getByRole('button', { name: 'Syncing...' })).toBeDisabled();
  });
});

describe('BattleNetHandOverCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  const getGames = { name: 'Get my games from this browser' };
  const handedOver = JSON.stringify({ games_and_subs: games, classic_games: classics });

  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => helper.restore());

  it('is the pasting card alone without a helper, or with one that has no Battle.net', async () => {
    stubHandOver();
    helper = fakeBrowserHelper({ storefronts: ['gog'] });
    render(<BattleNetHandOverCard isSyncing={false} />);
    await waitFor(() => expect(helper.lastSent('hello')).toBeDefined());
    await act(() => new Promise((r) => setTimeout(r)));

    expect(screen.queryByRole('button', getGames)).not.toBeInTheDocument();
    expect(screen.queryByText('Or paste the two pages yourself:')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Games and subscriptions')).toBeInTheDocument();
  });

  it('starts a sync with the two lists the helper hands over, and nothing is pasted', async () => {
    const mutateAsync = stubHandOver();
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing={false} />);

    await userEvent.click(await screen.findByRole('button', getGames));
    expect(helper.lastSent('handoff')).toMatchObject({ version: 1, storefront: 'battle-net' });
    helper.waiting();
    expect(screen.getByRole('status')).toHaveTextContent(
      'Sign in in the tab that opened, if it asks you to. The Browser helper then reads your list of games.',
    );
    expect(screen.getByRole('button', { name: 'Sync Battle.net' })).toBeDisabled();
    helper.value(handedOver);

    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({ gamesAndSubs: games, classicGames: classics }),
    );
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Battle.net sync started'));
    expect(screen.getByLabelText('Games and subscriptions')).toHaveValue('');
  });

  it('says the helper could not read the games, with no word of a sign-in, when the Handoff fails', async () => {
    const mutateAsync = stubHandOver();
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing={false} />);
    await userEvent.click(await screen.findByRole('button', getGames));

    helper.error('failed');

    expect(toast.error).toHaveBeenCalledWith(
      'The Browser helper could not read your list of games. Try again, or paste the two pages below.',
    );
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it('starts no sync with a value that is not the two lists', async () => {
    const mutateAsync = stubHandOver();
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing={false} />);

    for (const value of ['ory_session=abc', JSON.stringify({ games_and_subs: games })]) {
      await userEvent.click(await screen.findByRole('button', getGames));
      helper.value(value);
    }

    expect(toast.error).toHaveBeenCalledTimes(2);
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it('shows why the server refused what the helper handed over', async () => {
    stubHandOver(
      vi
        .fn()
        .mockRejectedValue(
          new ApiErrorException('A sync is already running', 409, undefined, 'sync_in_progress'),
        ),
    );
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing={false} />);
    await userEvent.click(await screen.findByRole('button', getGames));

    helper.value(handedOver);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('A sync is already running. Wait for it to finish.'),
    );
    expect(screen.getByLabelText('Classic games')).not.toHaveAttribute('aria-invalid', 'true');
  });

  it('does not tell a user who pasted nothing how to paste, when the server refuses a list', async () => {
    stubHandOver(
      vi
        .fn()
        .mockRejectedValue(
          new ApiErrorException(
            'server-written sentence',
            400,
            undefined,
            'battle_net_games_and_subs_invalid',
          ),
        ),
    );
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing={false} />);
    await userEvent.click(await screen.findByRole('button', getGames));

    helper.value(handedOver);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'The Browser helper could not read your list of games. Try again, or paste the two pages below.',
      ),
    );
    expect(screen.getByLabelText('Games and subscriptions')).not.toHaveAttribute(
      'aria-invalid',
      'true',
    );
  });

  it('cannot start a Handoff while a sync runs', async () => {
    stubHandOver();
    helper = fakeBrowserHelper({ storefronts: ['battle-net'] });
    render(<BattleNetHandOverCard isSyncing />);
    expect(await screen.findByRole('button', getGames)).toBeDisabled();
  });
});
