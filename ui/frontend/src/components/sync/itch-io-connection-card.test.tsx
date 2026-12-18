import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { ItchIOConnectionCard } from './itch-io-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';

const loginUrl = 'https://itch.io/user/oauth?client_id=x&code_challenge=c1';

function stubStart(mutateAsync = vi.fn().mockResolvedValue({ attemptId: 'att-1', loginUrl })) {
  vi.spyOn(hooks, 'useStartItchIOLogin').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useStartItchIOLogin>> as ReturnType<
    typeof hooks.useStartItchIOLogin
  >);
  return mutateAsync;
}

function stubConnect(mutateAsync = vi.fn().mockResolvedValue({ account: 'player1' })) {
  vi.spyOn(hooks, 'useConnectItchIO').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectItchIO>> as ReturnType<
    typeof hooks.useConnectItchIO
  >);
  return mutateAsync;
}

describe('ItchIOConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubStart();
    stubConnect();
  });

  it('says nothing about an unofficial connection: itch.io has an official API', () => {
    render(<ItchIOConnectionCard {...cardProps()} />);

    expect(screen.queryByText(/unofficial/i)).not.toBeInTheDocument();
  });

  it('starts a sign-in, links to itch.io, and finishes with the pasted code', async () => {
    const user = userEvent.setup();
    const start = stubStart();
    const connect = stubConnect();
    render(<ItchIOConnectionCard {...cardProps()} />);

    expect(screen.queryByLabelText('Code from itch.io')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Sign in with itch.io' }));
    expect(start).toHaveBeenCalledTimes(1);

    const link = await screen.findByRole('link', { name: /Open itch.io/ });
    expect(link).toHaveAttribute('href', loginUrl);
    expect(link).toHaveAttribute('target', '_blank');

    await user.type(screen.getByLabelText('Code from itch.io'), 'the-code');
    await user.click(screen.getByRole('button', { name: /^Connect / }));

    await waitFor(() => {
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', authCode: 'the-code' });
    });
    expect(await screen.findByRole('button', { name: 'Sign in with itch.io' })).toBeInTheDocument();
  });

  it('requires a code before finishing', async () => {
    const user = userEvent.setup();
    const connect = stubConnect();
    render(<ItchIOConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with itch.io' }));
    await user.click(await screen.findByRole('button', { name: /^Connect / }));

    expect(await screen.findByText('Paste the code itch.io showed you')).toBeInTheDocument();
    expect(screen.getByLabelText('Code from itch.io')).toHaveAttribute('aria-invalid', 'true');
    expect(connect).not.toHaveBeenCalled();
  });

  it('shows a connect error under the code field and keeps what was pasted', async () => {
    const user = userEvent.setup();
    stubConnect(vi.fn().mockRejectedValue(new Error('itch.io did not accept that code')));
    render(<ItchIOConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with itch.io' }));
    await user.type(await screen.findByLabelText('Code from itch.io'), 'old-code');
    await user.click(screen.getByRole('button', { name: /^Connect / }));

    expect(await screen.findByText('itch.io did not accept that code')).toBeInTheDocument();
    expect(screen.getByLabelText('Code from itch.io')).toHaveValue('old-code');
  });

  it('shows the username, where to revoke access, and a disconnect button when connected', () => {
    render(<ItchIOConnectionCard {...cardProps({ connected: true, account: 'player1' })} />);
    expect(screen.getByText('Connected as player1')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /API keys page/ })).toHaveAttribute(
      'href',
      'https://itch.io/user/settings/api-keys',
    );
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sign in with itch.io' })).not.toBeInTheDocument();
  });

  it('asks to sign in again when itch.io refused the stored token', () => {
    render(<ItchIOConnectionCard {...cardProps({ connected: true, credentialsError: true })} />);
    expect(screen.getByText('itch.io no longer accepts this connection')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in to itch.io again' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
  });
});
