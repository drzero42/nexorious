import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { GOGConnectionCard } from './gog-connection-card';
import * as hooks from '@/hooks';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

function stubConnectGOG(mutateAsync = vi.fn().mockResolvedValue({ account: 'goguser' })) {
  vi.spyOn(hooks, 'useConnectGOG').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectGOG>> as ReturnType<typeof hooks.useConnectGOG>);
  return mutateAsync;
}

const notConnected = { connected: false, credentialsError: false, disabled: false };

describe('GOGConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('asks for the URL or authorization code', async () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...notConnected} />);

    expect(await screen.findByText('GOG Connection')).toBeInTheDocument();
    expect(screen.getByLabelText('GOG URL or Authorization Code')).toBeInTheDocument();
    expect(
      screen.getByPlaceholderText('Paste the full GOG URL or just the code'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect GOG' })).toBeInTheDocument();
  });

  it('shows the account and Disconnect when connected', () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...notConnected} connected account="goguser" />);

    expect(screen.getByText(/Connected as goguser/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
  });

  it('requires a code', async () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...notConnected} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));
    expect(await screen.findByText('Enter the GOG URL or authorization code')).toBeInTheDocument();
  });

  it('connects with the entered code and clears the form', async () => {
    const mutateAsync = stubConnectGOG();
    render(<GOGConnectionCard {...notConnected} />);

    const input = screen.getByLabelText('GOG URL or Authorization Code');
    await userEvent.type(input, 'my-gog-code');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));

    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('my-gog-code'));
    await waitFor(() => expect(input).toHaveValue(''));
  });

  it('shows a connect error on the code field and keeps what was typed', async () => {
    stubConnectGOG(vi.fn().mockRejectedValue(new Error('Code expired')));
    render(<GOGConnectionCard {...notConnected} />);

    const input = screen.getByLabelText('GOG URL or Authorization Code');
    await userEvent.type(input, 'old-code');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));

    expect(await screen.findByText('Code expired')).toBeInTheDocument();
    expect(input).toHaveValue('old-code');
  });
});
