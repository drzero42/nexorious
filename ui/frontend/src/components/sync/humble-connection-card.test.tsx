import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { act, render, screen, waitFor } from '@/test/test-utils';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import { toast } from 'sonner';
import { i18n } from '@/i18n';
import { ApiErrorException } from '@/api/client';
import { HumbleConnectionCard } from './humble-connection-card';
import * as hooks from '@/hooks';
import { cardProps } from '@/test/connection-card-props';

function stubConnectHumble(mutateAsync = vi.fn().mockResolvedValue(undefined)) {
  vi.spyOn(hooks, 'useConnectHumble').mockReturnValue({
    mutateAsync,
    isPending: false,
  } as Partial<ReturnType<typeof hooks.useConnectHumble>> as ReturnType<
    typeof hooks.useConnectHumble
  >);
  return mutateAsync;
}

describe('HumbleConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    stubConnectHumble();
  });

  it('renders not-configured state with session cookie form', async () => {
    render(<HumbleConnectionCard {...cardProps()} />);

    expect(await screen.findByText('Humble Bundle Connection')).toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connect Humble Bundle' })).toBeInTheDocument();
  });

  it('renders humblebundle.com as an external link opening in a new tab', async () => {
    render(<HumbleConnectionCard {...cardProps()} />);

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

    render(<HumbleConnectionCard {...cardProps()} />);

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

    render(<HumbleConnectionCard {...cardProps()} />);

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
    render(<HumbleConnectionCard {...cardProps({ connected: true })} />);

    expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
  });
});

describe('HumbleConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  const getSignIn = { name: 'Get sign-in from this browser' };

  beforeEach(() => {
    vi.clearAllMocks();
    stubConnectHumble();
  });
  afterEach(() => helper.restore());

  it('offers no Handoff without a helper', async () => {
    helper = fakeBrowserHelper();
    render(<HumbleConnectionCard {...cardProps()} />);

    await waitFor(() => expect(helper.lastSent('hello')).toBeDefined());
    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
  });

  it('offers a Handoff when a paired helper supports Humble Bundle', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);

    expect(await screen.findByRole('button', getSignIn)).toBeInTheDocument();
  });

  it('offers no Handoff when the helper does not support Humble Bundle', async () => {
    helper = fakeBrowserHelper({ storefronts: ['gog'] });
    render(<HumbleConnectionCard {...cardProps()} />);

    await waitFor(() => expect(helper.sent).toHaveLength(1));
    await act(() => new Promise((r) => setTimeout(r)));
    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
  });

  it('offers a Handoff for reconnecting after a credentials error', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps({ connected: true, credentialsError: true })} />);

    expect(await screen.findByRole('button', getSignIn)).toBeInTheDocument();
  });

  it('takes the button away when the helper says this page is unpaired', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await screen.findByRole('button', getSignIn);

    helper.unpaired();

    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
  });

  it('ignores an announce from another source or in another version', async () => {
    helper = fakeBrowserHelper();
    render(<HumbleConnectionCard {...cardProps()} />);

    helper.post({ type: 'announce', storefronts: ['humble-bundle'] }, { source: 'someone-else' });
    helper.post({ type: 'announce', storefronts: ['humble-bundle'] }, { version: 2 });

    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
  });

  it('ignores a helper message from another origin or another window', async () => {
    helper = fakeBrowserHelper();
    render(<HumbleConnectionCard {...cardProps()} />);
    const announce = { type: 'announce', storefronts: ['humble-bundle'] };

    helper.post(announce, {}, { origin: 'https://elsewhere.example' });
    helper.post(announce, {}, { window: null });

    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
  });

  it('ignores a sign-in from another origin', async () => {
    const mutateAsync = stubConnectHumble();
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.post(
      { type: 'result', id: helper.lastSent('handoff')?.id, value: 'planted' },
      {},
      { origin: 'https://elsewhere.example' },
    );

    expect(
      screen.getByText("Approve the request in the Browser helper's window"),
    ).toBeInTheDocument();
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it('tells how to get the helper in the help while none has announced itself', async () => {
    helper = fakeBrowserHelper();
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(screen.getByRole('button', { name: /ory_session_ cookie\?/ }));

    expect(await screen.findByRole('link', { name: /Firefox/ })).toHaveAttribute(
      'href',
      'https://addons.mozilla.org/firefox/addon/nexorious-browser-helper/',
    );
    expect(screen.getByRole('link', { name: /Chrome/ })).toHaveAttribute(
      'href',
      'https://chromewebstore.google.com/detail/hpnmjelgjhlbkndcpiickgloidjmpfno',
    );
    expect(screen.getByRole('link', { name: 'Browser helper' })).toHaveAttribute(
      'href',
      '/help/user-guide/#browser-helper',
    );
  });

  it('drops the install line once a helper has announced itself', async () => {
    helper = fakeBrowserHelper({ storefronts: ['gog'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(screen.getByRole('button', { name: /ory_session_ cookie\?/ }));
    await screen.findByRole('link', { name: /humblebundle\.com/ });
    await act(() => new Promise((r) => setTimeout(r)));

    expect(screen.queryByRole('link', { name: /Firefox/ })).not.toBeInTheDocument();
  });

  it('shows the approval and the waiting states, with the field and connect button disabled', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    expect(helper.lastSent('handoff')).toMatchObject({
      version: 1,
      storefront: 'humble-bundle',
    });
    expect(
      screen.getByText("Approve the request in the Browser helper's window"),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'I have signed in' })).not.toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Connect Humble Bundle' })).toBeDisabled();

    helper.waiting();

    expect(screen.getByText('Sign in in the tab that opened')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'I have signed in' }));
    expect(helper.lastSent('check')).toMatchObject({ id: helper.lastSent('handoff')?.id });
  });

  it('connects at once with the sign-in the helper hands back', async () => {
    const mutateAsync = stubConnectHumble();
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.value('ory_session_x=handed');

    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('ory_session_x=handed'));
    expect(screen.queryByText('Sign in in the tab that opened')).not.toBeInTheDocument();
  });

  it('leaves the handed-back sign-in in the field when connecting fails', async () => {
    stubConnectHumble(
      vi
        .fn()
        .mockRejectedValue(
          new ApiErrorException('server-written', 400, undefined, 'invalid_session_cookie'),
        ),
    );
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.value('ory_session_x=stale');

    expect(
      await screen.findByText(
        'Humble Bundle did not accept that session cookie. Copy it again and try again.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toHaveValue(
      'ory_session_x=stale',
    );
  });

  it('ignores answers to another request', async () => {
    const mutateAsync = stubConnectHumble();
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.post({ type: 'result', id: 'someone-elses', value: 'not-mine' });
    helper.post({ type: 'progress', id: 'someone-elses', state: 'waiting' });

    expect(
      screen.getByText("Approve the request in the Browser helper's window"),
    ).toBeInTheDocument();
    expect(mutateAsync).not.toHaveBeenCalled();
  });

  it('cancels the Handoff and goes back to the card', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));
    helper.waiting();

    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));

    expect(helper.lastSent('cancel')).toMatchObject({ id: helper.lastSent('handoff')?.id });
    expect(screen.getByRole('button', getSignIn)).toBeInTheDocument();
    expect(screen.getByLabelText('Session cookie (ory_session_…)')).toBeEnabled();
  });

  it('cancels a running Handoff when the card goes away', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    const { unmount } = render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    unmount();

    expect(helper.lastSent('cancel')).toMatchObject({ id: helper.lastSent('handoff')?.id });
  });

  it('keeps the Handoff running when the language changes', async () => {
    const mutateAsync = stubConnectHumble();
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    try {
      await act(() => i18n.changeLanguage('es'));
      expect(helper.lastSent('cancel')).toBeUndefined();

      helper.value('ory_session_x=handed');

      await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith('ory_session_x=handed'));
    } finally {
      await act(() => i18n.changeLanguage('en'));
    }
  });

  it.each(['declined', 'cancelled'])('goes back to the card quietly when %s', async (error) => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.error(error);

    expect(screen.getByRole('button', getSignIn)).toBeInTheDocument();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it.each([
    ['busy', 'The Browser helper is already getting a sign-in. Finish or cancel that one first.'],
    ['failed', 'The Browser helper could not get the sign-in. Try again or paste it by hand.'],
  ])('tells the user when the helper answers %s', async (error, message) => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.error(error);

    expect(toast.error).toHaveBeenCalledWith(message);
    expect(screen.getByRole('button', getSignIn)).toBeInTheDocument();
  });

  it('takes the button away, without a toast, when the page is not paired', async () => {
    helper = fakeBrowserHelper({ storefronts: ['humble-bundle'] });
    render(<HumbleConnectionCard {...cardProps()} />);
    await userEvent.click(await screen.findByRole('button', getSignIn));

    helper.error('not-paired');

    expect(screen.queryByRole('button', getSignIn)).not.toBeInTheDocument();
    expect(toast.error).not.toHaveBeenCalled();
  });
});
