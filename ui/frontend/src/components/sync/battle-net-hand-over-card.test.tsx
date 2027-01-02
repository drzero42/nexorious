import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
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
