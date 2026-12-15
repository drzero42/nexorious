import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { GOGConnectionCard } from './gog-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';

function stubConnectGOG(mutateAsync = vi.fn().mockResolvedValue({ account: 'goguser' })) {
  vi.spyOn(hooks, 'useConnectGOG').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectGOG>> as ReturnType<typeof hooks.useConnectGOG>);
  return mutateAsync;
}

describe('GOGConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('asks for the URL or authorization code', async () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...cardProps()} />);

    expect(await screen.findByText('GOG Connection')).toBeInTheDocument();
    expect(screen.getByLabelText('GOG URL or Authorization Code')).toBeInTheDocument();
    expect(
      screen.getByPlaceholderText('Paste the full GOG URL or just the code'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect GOG' })).toBeInTheDocument();
  });

  it('shows the account and Disconnect when connected', () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...cardProps({ connected: true, account: 'goguser' })} />);

    expect(screen.getByText(/Connected as goguser/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
  });

  it('requires a code', async () => {
    stubConnectGOG();
    render(<GOGConnectionCard {...cardProps()} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));
    expect(await screen.findByText('Enter the GOG URL or authorization code')).toBeInTheDocument();
  });

  it('connects with the entered code and clears the form', async () => {
    const mutateAsync = stubConnectGOG();
    render(<GOGConnectionCard {...cardProps()} />);

    const input = screen.getByLabelText('GOG URL or Authorization Code');
    await userEvent.type(input, 'my-gog-code');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));

    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('my-gog-code'));
    await waitFor(() => expect(input).toHaveValue(''));
  });

  it('shows a connect error on the code field and keeps what was typed', async () => {
    stubConnectGOG(vi.fn().mockRejectedValue(new Error('Code expired')));
    render(<GOGConnectionCard {...cardProps()} />);

    const input = screen.getByLabelText('GOG URL or Authorization Code');
    await userEvent.type(input, 'old-code');
    await userEvent.click(await screen.findByRole('button', { name: 'Connect GOG' }));

    expect(await screen.findByText('Code expired')).toBeInTheDocument();
    expect(input).toHaveValue('old-code');
  });
});

describe('GOGConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  afterEach(() => helper.restore());

  it('connects with the sign-in the helper hands back', async () => {
    const mutateAsync = stubConnectGOG();
    helper = fakeBrowserHelper({ storefronts: ['gog'] });
    render(<GOGConnectionCard {...cardProps()} />);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Get sign-in from this browser' }),
    );
    expect(helper.lastSent('handoff')).toMatchObject({ storefront: 'gog' });

    helper.value('handed-sign-in');

    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('handed-sign-in'));
  });
});
