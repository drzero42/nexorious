import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { AmazonGamesConnectionCard } from './amazon-games-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';

function stubStart(
  mutateAsync = vi
    .fn()
    .mockResolvedValue({ attemptId: 'att-1', loginUrl: 'https://amazon.com/ap/signin?x=1' }),
) {
  vi.spyOn(hooks, 'useStartAmazonGamesLogin').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useStartAmazonGamesLogin>> as ReturnType<
    typeof hooks.useStartAmazonGamesLogin
  >);
  return mutateAsync;
}

function stubConnect(mutateAsync = vi.fn().mockResolvedValue({ account: 'Ama' })) {
  vi.spyOn(hooks, 'useConnectAmazonGames').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectAmazonGames>> as ReturnType<
    typeof hooks.useConnectAmazonGames
  >);
  return mutateAsync;
}

const landing = 'https://www.amazon.com/?openid.oa2.authorization_code=AN1';

describe('AmazonGamesConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubStart();
    stubConnect();
  });

  it('starts a sign-in, links to Amazon, and finishes with the pasted address', async () => {
    const user = userEvent.setup();
    const start = stubStart();
    const connect = stubConnect();
    render(<AmazonGamesConnectionCard {...cardProps()} />);

    expect(screen.queryByLabelText('Address after signing in')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Sign in with Amazon' }));
    expect(start).toHaveBeenCalledTimes(1);

    const link = await screen.findByRole('link', { name: /Open the Amazon sign-in page/ });
    expect(link).toHaveAttribute('href', 'https://amazon.com/ap/signin?x=1');
    expect(link).toHaveAttribute('target', '_blank');

    await user.type(screen.getByLabelText('Address after signing in'), landing);
    await user.click(await screen.findByRole('button', { name: 'Connect Amazon Games' }));

    await waitFor(() => {
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', redirectUrl: landing });
    });
    // A finished sign-in goes back to the start step.
    expect(await screen.findByRole('button', { name: 'Sign in with Amazon' })).toBeInTheDocument();
  });

  it('requires an address before finishing', async () => {
    const user = userEvent.setup();
    const connect = stubConnect();
    render(<AmazonGamesConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with Amazon' }));
    await user.click(await screen.findByRole('button', { name: 'Connect Amazon Games' }));

    expect(await screen.findByText('Paste the address Amazon took you to')).toBeInTheDocument();
    expect(screen.getByLabelText('Address after signing in')).toHaveAttribute(
      'aria-invalid',
      'true',
    );
    expect(screen.getByLabelText('Address after signing in')).toHaveAccessibleDescription(
      'Paste the address Amazon took you to',
    );
    expect(connect).not.toHaveBeenCalled();
  });

  it('shows a connect error under the address field and keeps what was pasted', async () => {
    const user = userEvent.setup();
    stubConnect(vi.fn().mockRejectedValue(new Error('this Amazon sign-in has expired')));
    render(<AmazonGamesConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with Amazon' }));
    await user.type(await screen.findByLabelText('Address after signing in'), landing);
    await user.click(await screen.findByRole('button', { name: 'Connect Amazon Games' }));

    expect(await screen.findByText('this Amazon sign-in has expired')).toBeInTheDocument();
    expect(screen.getByLabelText('Address after signing in')).toHaveValue(landing);
  });

  it('starts a new sign-in from the paste step, replacing the old link', async () => {
    const user = userEvent.setup();
    const start = stubStart(
      vi
        .fn()
        .mockResolvedValueOnce({ attemptId: 'att-1', loginUrl: 'https://amazon.com/ap/signin?x=1' })
        .mockResolvedValueOnce({
          attemptId: 'att-2',
          loginUrl: 'https://amazon.com/ap/signin?x=2',
        }),
    );
    const connect = stubConnect();
    render(<AmazonGamesConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with Amazon' }));
    await user.click(await screen.findByRole('button', { name: 'Start a new sign-in' }));

    await waitFor(() => {
      expect(screen.getByRole('link', { name: /Open the Amazon sign-in page/ })).toHaveAttribute(
        'href',
        'https://amazon.com/ap/signin?x=2',
      );
    });
    expect(start).toHaveBeenCalledTimes(2);
    await user.type(screen.getByLabelText('Address after signing in'), landing);
    await user.click(await screen.findByRole('button', { name: 'Connect Amazon Games' }));
    await waitFor(() => {
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-2', redirectUrl: landing });
    });
  });

  it('shows the account and a disconnect button when connected', () => {
    render(<AmazonGamesConnectionCard {...cardProps({ connected: true, account: 'Ama' })} />);
    expect(screen.getByText('Connected as Ama')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sign in with Amazon' })).not.toBeInTheDocument();
  });

  // The flag comes from the sync config (the prop), not the connection query.
  it('asks to sign in again when the stored sign-in was rejected', () => {
    render(
      <AmazonGamesConnectionCard {...cardProps({ connected: true, credentialsError: true })} />,
    );
    expect(screen.getByText('Amazon sign-in is no longer valid')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in to Amazon again' })).toBeInTheDocument();
    // The rejected sign-in is still stored, so it can still be removed.
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
  });

  // Without nile nothing can sign in, but a sign-in stored earlier must still
  // be removable from the page.
  it('keeps Disconnect for a stored sign-in when the server has no nile', async () => {
    render(<AmazonGamesConnectionCard {...cardProps({ connected: true, disabled: true })} />);
    expect(
      await screen.findByText(/Amazon Games sync is disabled on this server/),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
  });

  it('explains when the server has no nile', async () => {
    render(<AmazonGamesConnectionCard {...cardProps({ disabled: true })} />);
    expect(
      await screen.findByText(/Amazon Games sync is disabled on this server/),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sign in with Amazon' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Disconnect/ })).not.toBeInTheDocument();
  });
});

describe('AmazonGamesConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  const getSignIn = { name: 'Get sign-in from this browser' };

  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => helper.restore());

  it('starts a sign-in, then asks the helper for it, before an attempt exists', async () => {
    const start = stubStart();
    const connect = stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['amazon-games'] });
    render(<AmazonGamesConnectionCard {...cardProps()} />);
    expect(screen.getByRole('button', { name: 'Sign in with Amazon' })).toBeInTheDocument();

    await userEvent.click(await screen.findByRole('button', getSignIn));

    expect(start).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(helper.lastSent('handoff')).toMatchObject({
        storefront: 'amazon-games',
        signInUrl: 'https://amazon.com/ap/signin?x=1',
      }),
    );

    helper.value(landing);

    await waitFor(() =>
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', redirectUrl: landing }),
    );
  });

  it('asks the helper for the sign-in of an attempt started by hand', async () => {
    const start = stubStart();
    const connect = stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['amazon-games'] });
    render(<AmazonGamesConnectionCard {...cardProps()} />);
    await userEvent.click(screen.getByRole('button', { name: 'Sign in with Amazon' }));
    await screen.findByLabelText('Address after signing in');

    await userEvent.click(screen.getByRole('button', getSignIn));

    expect(start).toHaveBeenCalledTimes(1);
    expect(helper.lastSent('handoff')).toMatchObject({
      signInUrl: 'https://amazon.com/ap/signin?x=1',
    });

    helper.value(landing);

    await waitFor(() =>
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', redirectUrl: landing }),
    );
  });

  it('tells how to get the helper beside Sign in with Amazon while none has announced itself', async () => {
    stubStart();
    stubConnect();
    helper = fakeBrowserHelper();
    render(<AmazonGamesConnectionCard {...cardProps()} />);

    expect(await screen.findByRole('link', { name: /Firefox/ })).toHaveAttribute(
      'href',
      'https://addons.mozilla.org/firefox/addon/nexorious-browser-helper/',
    );
    expect(screen.getByRole('link', { name: /Chrome/ })).toHaveAttribute(
      'href',
      'https://chromewebstore.google.com/detail/hpnmjelgjhlbkndcpiickgloidjmpfno',
    );
  });

  it('drops the install line once a helper has announced itself', async () => {
    stubStart();
    stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['amazon-games'] });
    render(<AmazonGamesConnectionCard {...cardProps()} />);

    await screen.findByRole('button', getSignIn);
    expect(screen.queryByRole('link', { name: /Firefox/ })).not.toBeInTheDocument();
  });
});
