import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { MicrosoftStoreConnectionCard } from './microsoft-store-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';
import { toast } from 'sonner';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

// interval 0: the card asks again at once, so the tests need no fake clock.
const signIn = {
  attemptId: 'att-1',
  userCode: 'ABCD1234',
  verificationUri: 'https://www.microsoft.com/link',
  expiresIn: 900,
  interval: 0,
};

function stubStart(mutateAsync = vi.fn().mockResolvedValue(signIn)) {
  vi.spyOn(hooks, 'useStartMicrosoftStoreLogin').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useStartMicrosoftStoreLogin>> as ReturnType<
    typeof hooks.useStartMicrosoftStoreLogin
  >);
  return mutateAsync;
}

function stubConnect(mutateAsync: ReturnType<typeof vi.fn>) {
  vi.spyOn(hooks, 'useConnectMicrosoftStore').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectMicrosoftStore>> as ReturnType<
    typeof hooks.useConnectMicrosoftStore
  >);
  return mutateAsync;
}

describe('MicrosoftStoreConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubStart();
  });

  it('says the connection is unofficial before the user signs in', () => {
    stubConnect(vi.fn());
    render(<MicrosoftStoreConnectionCard {...cardProps()} />);

    expect(screen.getByText(/unofficial/i)).toBeInTheDocument();
  });

  it('shows the code and keeps asking until Microsoft says it was entered', async () => {
    const user = userEvent.setup();
    const connect = stubConnect(
      vi
        .fn()
        .mockResolvedValueOnce(null)
        .mockResolvedValueOnce(null)
        .mockResolvedValueOnce({ connected: true, account: 'Player One' }),
    );
    render(<MicrosoftStoreConnectionCard {...cardProps()} />);

    await user.click(screen.getByRole('button', { name: 'Sign in with Microsoft' }));

    await waitFor(() => expect(connect).toHaveBeenCalledTimes(3));
    expect(connect).toHaveBeenCalledWith('att-1');
    await waitFor(() =>
      expect(toast.success).toHaveBeenCalledWith(expect.stringContaining('Player One')),
    );
    // The sign-in is over: the code is gone and nothing asks again.
    await waitFor(() =>
      expect(screen.queryByTestId('microsoft-store-code')).not.toBeInTheDocument(),
    );
    expect(connect).toHaveBeenCalledTimes(3);
  });

  it('shows the code and where to enter it while it waits', async () => {
    const user = userEvent.setup();
    // Never answers: the card stays waiting.
    stubConnect(vi.fn().mockReturnValue(new Promise(() => {})));
    render(<MicrosoftStoreConnectionCard {...cardProps()} />);

    await user.click(screen.getByRole('button', { name: 'Sign in with Microsoft' }));

    expect(await screen.findByTestId('microsoft-store-code')).toHaveTextContent('ABCD1234');
    const link = screen.getByRole('link', { name: /Open Microsoft's sign-in page/ });
    expect(link).toHaveAttribute('href', 'https://www.microsoft.com/link');
    expect(link).toHaveAttribute('target', '_blank');
    expect(screen.getByText(/Waiting for you to enter the code/)).toBeInTheDocument();
  });

  it('stops asking and says why when the server refuses the sign-in', async () => {
    const user = userEvent.setup();
    const connect = stubConnect(
      vi
        .fn()
        .mockResolvedValueOnce(null)
        .mockRejectedValueOnce(new Error('The sign-in was declined at Microsoft. Start again.')),
    );
    render(<MicrosoftStoreConnectionCard {...cardProps()} />);

    await user.click(screen.getByRole('button', { name: 'Sign in with Microsoft' }));

    await waitFor(() => expect(toast.error).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Sign in with Microsoft' })).toBeInTheDocument(),
    );
    expect(connect).toHaveBeenCalledTimes(2);
  });

  it('abandons the first sign-in when a new one is started', async () => {
    const user = userEvent.setup();
    const second = { ...signIn, attemptId: 'att-2', userCode: 'WXYZ9876' };
    stubStart(vi.fn().mockResolvedValueOnce(signIn).mockResolvedValueOnce(second));
    const connect = stubConnect(vi.fn().mockReturnValue(new Promise(() => {})));
    render(<MicrosoftStoreConnectionCard {...cardProps()} />);

    await user.click(screen.getByRole('button', { name: 'Sign in with Microsoft' }));
    await screen.findByText('ABCD1234');
    await user.click(screen.getByRole('button', { name: 'Start a new sign-in' }));

    expect(await screen.findByText('WXYZ9876')).toBeInTheDocument();
    await waitFor(() => expect(connect).toHaveBeenCalledWith('att-2'));
  });

  it('shows the account and no sign-in button when connected', () => {
    stubConnect(vi.fn());
    render(
      <MicrosoftStoreConnectionCard {...cardProps({ connected: true, account: 'Player One' })} />,
    );

    expect(screen.getByText('Connected as Player One')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Sign in with Microsoft' }),
    ).not.toBeInTheDocument();
  });
});
