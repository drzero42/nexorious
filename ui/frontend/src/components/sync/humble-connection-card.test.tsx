import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { ApiErrorException } from '@/api/client';
import { HumbleConnectionCard } from './humble-connection-card';
import * as hooks from '@/hooks';

vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

function stubConnectHumble(mutateAsync = vi.fn().mockResolvedValue(undefined)) {
  vi.spyOn(hooks, 'useConnectHumble').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectHumble>> as ReturnType<
    typeof hooks.useConnectHumble
  >);
  return mutateAsync;
}

const notConnected = { connected: false, credentialsError: false, disabled: false };

describe('HumbleConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubConnectHumble();
  });

  it('renders not-configured state with session cookie form', async () => {
    render(<HumbleConnectionCard {...notConnected} />);

    expect(await screen.findByText('Humble Bundle Connection')).toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect Humble Bundle' })).toBeInTheDocument();
  });

  it('renders humblebundle.com as an external link opening in a new tab', async () => {
    render(<HumbleConnectionCard {...notConnected} />);

    await userEvent.click(
      screen.getByRole('button', { name: /How do I get my ory_session_ cookie\?/ }),
    );

    const link = await screen.findByRole('link', { name: /humblebundle\.com/ });
    expect(link).toHaveAttribute('href', 'https://www.humblebundle.com');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('uses a single-line text input so Enter submits the form', async () => {
    const mutateAsync = stubConnectHumble();

    render(<HumbleConnectionCard {...notConnected} />);

    const field = screen.getByLabelText('Session cookie (ory_session_…)');
    expect(field).toHaveAttribute('type', 'text');

    // Typing the value then pressing Enter must submit (a <textarea> would insert a newline).
    await userEvent.type(field, 'ory_session_x=v{Enter}');

    await waitFor(() => {
      expect(mutateAsync).toHaveBeenCalledWith('ory_session_x=v');
    });
  });

  it("shows the server's coded refusal of a cookie on its field, in the interface's words", async () => {
    stubConnectHumble(
      vi
        .fn()
        .mockRejectedValue(
          new ApiErrorException(
            'server-written sentence',
            400,
            undefined,
            'invalid_session_cookie',
          ),
        ),
    );

    render(<HumbleConnectionCard {...notConnected} />);

    await userEvent.type(
      screen.getByLabelText('Session cookie (ory_session_…)'),
      'stale-cookie{Enter}',
    );

    expect(
      await screen.findByText(
        'Humble Bundle did not accept that session cookie. Copy it again and try again.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toHaveValue('stale-cookie');
  });

  it('renders connected state with disconnect option', () => {
    render(<HumbleConnectionCard {...notConnected} connected />);

    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
  });
});
