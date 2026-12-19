import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { NintendoEShopConnectionCard } from './nintendo-eshop-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';

const loginUrl = 'https://accounts.nintendo.com/connect/1.0.0/authorize?client_id=x&c=c1';
const signInLink = 'npf5c38e31cd085304b://auth#session_token_code=the-code';

function stubStart(mutateAsync = vi.fn().mockResolvedValue({ attemptId: 'att-1', loginUrl })) {
  vi.spyOn(hooks, 'useStartNintendoEShopLogin').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useStartNintendoEShopLogin>> as ReturnType<
    typeof hooks.useStartNintendoEShopLogin
  >);
  return mutateAsync;
}

function stubConnect(mutateAsync = vi.fn().mockResolvedValue({ account: '' })) {
  vi.spyOn(hooks, 'useConnectNintendoEShop').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectNintendoEShop>> as ReturnType<
    typeof hooks.useConnectNintendoEShop
  >);
  return mutateAsync;
}

describe('NintendoEShopConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubStart();
    stubConnect();
  });

  it('says the connection is unofficial before it is made', () => {
    render(<NintendoEShopConnectionCard {...cardProps()} />);

    expect(screen.getByText(/unofficial/i)).toBeInTheDocument();
  });

  it('starts a sign-in, links to Nintendo, and finishes with the pasted link', async () => {
    const user = userEvent.setup();
    const start = stubStart();
    const connect = stubConnect();
    render(<NintendoEShopConnectionCard {...cardProps()} />);

    expect(screen.queryByLabelText('Link of “Select this person”')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Sign in with Nintendo' }));
    expect(start).toHaveBeenCalledTimes(1);

    const link = await screen.findByRole('link', { name: /Open Nintendo/ });
    expect(link).toHaveAttribute('href', loginUrl);
    expect(link).toHaveAttribute('target', '_blank');

    await user.type(screen.getByLabelText('Link of “Select this person”'), signInLink);
    await user.click(screen.getByRole('button', { name: /^Connect / }));

    await waitFor(() => {
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', link: signInLink });
    });
    expect(
      await screen.findByRole('button', { name: 'Sign in with Nintendo' }),
    ).toBeInTheDocument();
  });

  it('requires a link before finishing', async () => {
    const user = userEvent.setup();
    const connect = stubConnect();
    render(<NintendoEShopConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with Nintendo' }));
    await user.click(await screen.findByRole('button', { name: /^Connect / }));

    expect(
      await screen.findByText('Paste the link of the “Select this person” button'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Link of “Select this person”')).toHaveAttribute(
      'aria-invalid',
      'true',
    );
    expect(connect).not.toHaveBeenCalled();
  });

  it('shows a connect error under the link field and keeps what was pasted', async () => {
    const user = userEvent.setup();
    stubConnect(vi.fn().mockRejectedValue(new Error('Nintendo did not accept that link')));
    render(<NintendoEShopConnectionCard {...cardProps()} />);
    await user.click(screen.getByRole('button', { name: 'Sign in with Nintendo' }));
    await user.type(await screen.findByLabelText('Link of “Select this person”'), signInLink);
    await user.click(screen.getByRole('button', { name: /^Connect / }));

    expect(await screen.findByText('Nintendo did not accept that link')).toBeInTheDocument();
    expect(screen.getByLabelText('Link of “Select this person”')).toHaveValue(signInLink);
  });

  it('shows the connection and a disconnect button when connected', () => {
    render(<NintendoEShopConnectionCard {...cardProps({ connected: true })} />);
    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sign in with Nintendo' })).not.toBeInTheDocument();
  });

  it('asks to sign in again when Nintendo refused the stored sign-in', () => {
    render(
      <NintendoEShopConnectionCard {...cardProps({ connected: true, credentialsError: true })} />,
    );
    expect(screen.getByText('Nintendo no longer accepts this connection')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in to Nintendo again' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Disconnect/ })).toBeInTheDocument();
  });
});

describe('NintendoEShopConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  const getSignIn = { name: 'Get sign-in from this browser' };

  beforeEach(() => {
    vi.clearAllMocks();
  });
  afterEach(() => helper.restore());

  it('starts a sign-in, asks the helper for its link, and connects with it', async () => {
    const start = stubStart();
    const connect = stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['nintendo-eshop'] });
    render(<NintendoEShopConnectionCard {...cardProps()} />);

    await userEvent.click(await screen.findByRole('button', getSignIn));

    expect(start).toHaveBeenCalledTimes(1);
    await waitFor(() =>
      expect(helper.lastSent('handoff')).toMatchObject({
        storefront: 'nintendo-eshop',
        signInUrl: loginUrl,
      }),
    );

    helper.value(signInLink);

    await waitFor(() =>
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', link: signInLink }),
    );
  });

  it('names the Handoff button in the help on copying the link', async () => {
    stubStart();
    stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['nintendo-eshop'] });
    render(<NintendoEShopConnectionCard {...cardProps()} />);
    await userEvent.click(screen.getByRole('button', { name: 'Sign in with Nintendo' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Why copy a link?' }));

    expect(
      await screen.findByText(/With the Browser helper, choose/, { selector: 'p' }),
    ).toHaveTextContent('choose Get sign-in from this browser instead');
  });

  it('asks the helper for the link of an attempt started by hand', async () => {
    const start = stubStart();
    const connect = stubConnect();
    helper = fakeBrowserHelper({ storefronts: ['nintendo-eshop'] });
    render(<NintendoEShopConnectionCard {...cardProps()} />);
    await userEvent.click(screen.getByRole('button', { name: 'Sign in with Nintendo' }));
    await screen.findByLabelText('Link of “Select this person”');

    await userEvent.click(screen.getByRole('button', getSignIn));

    expect(start).toHaveBeenCalledTimes(1);
    expect(helper.lastSent('handoff')).toMatchObject({ signInUrl: loginUrl });

    helper.value(signInLink);

    await waitFor(() =>
      expect(connect).toHaveBeenCalledWith({ attemptId: 'att-1', link: signInLink }),
    );
  });
});
