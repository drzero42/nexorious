import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { EpicGamesStoreConnectionCard } from './epic-games-store-connection-card';
import * as hooks from '@/hooks';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

function stubConnect(mutateAsync = vi.fn().mockResolvedValue({ account: 'EpicUser123' })) {
  vi.spyOn(hooks, 'useConnectEpicGamesStore').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectEpicGamesStore>> as ReturnType<
    typeof hooks.useConnectEpicGamesStore
  >);
  return mutateAsync;
}

function stubDisconnect(mutateAsync = vi.fn().mockResolvedValue(undefined)) {
  vi.spyOn(hooks, 'useDisconnect').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useDisconnect>> as ReturnType<typeof hooks.useDisconnect>);
  return mutateAsync;
}

const notConnected = { connected: false, credentialsError: false, disabled: false };

describe('EpicGamesStoreConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubConnect();
  });

  it('asks for the authorization code, with the playtime note', async () => {
    render(<EpicGamesStoreConnectionCard {...notConnected} />);

    expect(await screen.findByText('Epic Games Store Connection')).toBeInTheDocument();
    expect(screen.getByLabelText('Authorization Code')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect Epic Games Store' })).toBeInTheDocument();
    expect(
      screen.getByText(/Epic Games Store does not provide playtime data/i),
    ).toBeInTheDocument();
  });

  it('shows the account, the playtime note and Disconnect when connected', async () => {
    render(<EpicGamesStoreConnectionCard {...notConnected} connected account="EpicUser123" />);

    expect(screen.getByText(/Connected as EpicUser123/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
    expect(
      await screen.findByText(/Epic Games Store does not provide playtime data/i),
    ).toBeInTheDocument();
  });

  it('explains a disabled store without naming the backend env var', () => {
    render(<EpicGamesStoreConnectionCard {...notConnected} disabled />);

    expect(screen.getByText(/sync is disabled on this server/i)).toBeInTheDocument();
    expect(screen.getByText(/contact your administrator/i)).toBeInTheDocument();
    // The SPA must not bake in the backend's internal env var name (see #789).
    expect(screen.queryByText(/LEGENDARY_WORK_DIR/)).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Authorization Code')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Disconnect' })).not.toBeInTheDocument();
  });

  // Without legendary nothing can sign in, but a sign-in stored earlier must
  // still be removable from the page, as for Amazon Games (#1488), even when
  // it is flagged.
  it.each([false, true])(
    'keeps Disconnect for a stored sign-in when the server has no legendary (flagged: %s)',
    (credentialsError) => {
      render(
        <EpicGamesStoreConnectionCard
          connected
          credentialsError={credentialsError}
          disabled
          account=""
        />,
      );
      expect(screen.getByText(/sync is disabled on this server/i)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
      expect(screen.queryByLabelText('Authorization Code')).not.toBeInTheDocument();
    },
  );

  it('requires a code', async () => {
    const connect = stubConnect();
    render(<EpicGamesStoreConnectionCard {...notConnected} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Connect Epic Games Store' }));
    expect(await screen.findByText('Authorization code is required')).toBeInTheDocument();
    expect(connect).not.toHaveBeenCalled();
  });

  it('connects with the trimmed code and clears the form', async () => {
    const connect = stubConnect();
    render(<EpicGamesStoreConnectionCard {...notConnected} />);

    const input = screen.getByLabelText('Authorization Code');
    await userEvent.type(input, '  abc123  ');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect Epic Games Store' }));

    await waitFor(() => expect(connect).toHaveBeenCalledWith('abc123'));
    await waitFor(() => expect(input).toHaveValue(''));
  });

  it('shows a connect error on the code field and keeps what was typed', async () => {
    stubConnect(vi.fn().mockRejectedValue(new Error('Code expired')));
    render(<EpicGamesStoreConnectionCard {...notConnected} />);

    const input = screen.getByLabelText('Authorization Code');
    await userEvent.type(input, 'old');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect Epic Games Store' }));

    expect(await screen.findByText('Code expired')).toBeInTheDocument();
    expect(input).toHaveValue('old');
  });

  it('disconnects only once the confirmation is accepted', async () => {
    const disconnect = stubDisconnect();
    render(<EpicGamesStoreConnectionCard {...notConnected} connected account="X" />);

    await userEvent.click(screen.getByRole('button', { name: 'Disconnect' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText('Disconnect Epic Games Store?')).toBeInTheDocument();
    expect(disconnect).not.toHaveBeenCalled();

    await userEvent.click(within(dialog).getByRole('button', { name: 'Disconnect' }));
    await waitFor(() => expect(disconnect).toHaveBeenCalled());
  });
});
