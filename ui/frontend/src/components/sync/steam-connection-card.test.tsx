import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import { act, render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { SteamConnectionCard } from './steam-connection-card';
import { cardProps } from '@/test/connection-card-props';
import { ApiErrorException } from '@/api/client';
import { toast } from 'sonner';

// Mock hooks
const mockVerifyMutateAsync = vi.fn();
const mockAddStoreSignIn = vi.fn();
const mockRemoveStoreSignIn = vi.fn();

vi.mock('@/hooks', () => ({
  useConnectSteam: vi.fn(() => ({
    mutateAsync: mockVerifyMutateAsync,
    isPending: false,
  })),
  useAddSteamStoreSignIn: vi.fn(() => ({ mutateAsync: mockAddStoreSignIn, isPending: false })),
  useRemoveSteamStoreSignIn: vi.fn(() => ({
    mutateAsync: mockRemoveStoreSignIn,
    isPending: false,
  })),
  useDisconnect: vi.fn(() => ({ mutateAsync: vi.fn(), isPending: false })),
  useStorefront: vi.fn(() => ({ data: { display_name: 'Steam' } })),
}));

describe('SteamConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('not configured state', () => {
    it('shows connection form with profile address and API Key inputs', () => {
      render(<SteamConnectionCard {...cardProps()} />);

      expect(screen.getByLabelText('Steam profile address')).toBeInTheDocument();
      expect(screen.getByLabelText('Steam Web API Key')).toBeInTheDocument();
    });

    it('shows "Verify & Connect" button', () => {
      render(<SteamConnectionCard {...cardProps()} />);

      expect(screen.getByRole('button', { name: 'Verify & Connect' })).toBeInTheDocument();
    });

    it('says nothing about an unofficial connection: Steam has an official API', () => {
      render(<SteamConnectionCard {...cardProps()} />);

      expect(screen.queryByText(/unofficial/i)).not.toBeInTheDocument();
    });
  });

  describe('configured state', () => {
    it('shows "Connected as {username}" message', () => {
      render(<SteamConnectionCard {...cardProps({ connected: true, account: 'TestUser' })} />);

      expect(screen.getByText('Connected as TestUser')).toBeInTheDocument();
    });

    it('shows disconnect button', () => {
      render(<SteamConnectionCard {...cardProps({ connected: true, account: 'TestUser' })} />);

      expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
    });

    it('does not show connection form when configured', () => {
      render(<SteamConnectionCard {...cardProps({ connected: true, account: 'TestUser' })} />);

      expect(screen.queryByLabelText('Steam profile address')).not.toBeInTheDocument();
      expect(screen.queryByLabelText('Steam Web API Key')).not.toBeInTheDocument();
    });
  });

  describe('form validation', () => {
    it('asks for the profile address when it is left empty', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard {...cardProps()} />);

      await user.type(
        screen.getByLabelText('Steam Web API Key'),
        'ABCD1234ABCD1234ABCD1234ABCD1234',
      );
      await user.click(screen.getByRole('button', { name: 'Verify & Connect' }));

      await waitFor(() => {
        expect(screen.getByText('Enter your Steam profile address')).toBeInTheDocument();
      });
      expect(mockVerifyMutateAsync).not.toHaveBeenCalled();
    });

    // The server resolves every form; the card passes each through unchanged.
    it.each([
      'https://steamcommunity.com/id/ana_b/',
      'steamcommunity.com/profiles/76561198012345678',
      'ana_b',
      '76561198012345678',
    ])('submits the profile address %s as typed', async (profile) => {
      const user = userEvent.setup({ delay: null });
      mockVerifyMutateAsync.mockResolvedValue({
        connected: true,
        credentialsError: false,
        account: 'TestUser',
        disabled: false,
      });

      render(<SteamConnectionCard {...cardProps()} />);

      await user.type(screen.getByLabelText('Steam profile address'), profile);
      await user.type(
        screen.getByLabelText('Steam Web API Key'),
        'ABCD1234ABCD1234ABCD1234ABCD1234',
      );
      await user.click(screen.getByRole('button', { name: 'Verify & Connect' }));

      await waitFor(() => {
        expect(mockVerifyMutateAsync).toHaveBeenCalledWith({
          steamId: profile,
          webApiKey: 'ABCD1234ABCD1234ABCD1234ABCD1234',
        });
      });
    });

    it('validates API key format - shows error for too short key', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard {...cardProps()} />);

      const steamIdInput = screen.getByLabelText('Steam profile address');
      await user.type(steamIdInput, '76561198012345678');

      const apiKeyInput = screen.getByLabelText('Steam Web API Key');
      await user.type(apiKeyInput, 'ABCD1234');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('API key must be 32 characters')).toBeInTheDocument();
      });
    });

    it('validates API key format - shows error for invalid hex characters', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard {...cardProps()} />);

      const steamIdInput = screen.getByLabelText('Steam profile address');
      await user.type(steamIdInput, '76561198012345678');

      const apiKeyInput = screen.getByLabelText('Steam Web API Key');
      // Contains invalid characters (G, H, etc. are not hex)
      await user.type(apiKeyInput, 'GHIJ1234GHIJ1234GHIJ1234GHIJ1234');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('Invalid API key format')).toBeInTheDocument();
      });
    });

    // The uppercase-hex happy path is covered by 'verifies credentials and signals
    // connection change on success'; this retains the distinct lowercase-hex input.
    it('accepts a valid lowercase-hex API key format', async () => {
      const user = userEvent.setup({ delay: null });
      mockVerifyMutateAsync.mockResolvedValue({
        connected: true,
        credentialsError: false,
        account: 'TestUser',
        disabled: false,
      });

      render(<SteamConnectionCard {...cardProps()} />);

      const steamIdInput = screen.getByLabelText('Steam profile address');
      await user.type(steamIdInput, '76561198012345678');

      const apiKeyInput = screen.getByLabelText('Steam Web API Key');
      await user.type(apiKeyInput, 'abcdef1234567890abcdef1234567890');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(mockVerifyMutateAsync).toHaveBeenCalledWith({
          steamId: '76561198012345678',
          webApiKey: 'abcdef1234567890abcdef1234567890',
        });
      });
    });
  });

  describe('form submission', () => {
    it('connects with the entered profile address and API key', async () => {
      const user = userEvent.setup({ delay: null });
      mockVerifyMutateAsync.mockResolvedValue({
        connected: true,
        credentialsError: false,
        account: 'TestUser',
        disabled: false,
      });

      render(<SteamConnectionCard {...cardProps()} />);

      const steamIdInput = screen.getByLabelText('Steam profile address');
      await user.type(steamIdInput, '76561198012345678');

      const apiKeyInput = screen.getByLabelText('Steam Web API Key');
      await user.type(apiKeyInput, 'ABCD1234ABCD1234ABCD1234ABCD1234');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(mockVerifyMutateAsync).toHaveBeenCalledWith({
          steamId: '76561198012345678',
          webApiKey: 'ABCD1234ABCD1234ABCD1234ABCD1234',
        });
      });
    });

    // A refused sign-in is an API error and always a toast; its code marks the
    // field that was wrong, and any other refusal marks none.
    it.each([
      [
        'invalid_steam_id',
        'Steam profile address',
        'Steam profile not found. Please check the profile address.',
      ],
      [
        'invalid_steam_api_key',
        'Steam Web API Key',
        'Steam did not accept that API key. Please check and try again.',
      ],
      [
        'steam_rate_limited',
        null,
        'Steam API rate limit reached. Please try again in a few minutes.',
      ],
    ])('shows a %s refusal on the field it names', async (code, field, text) => {
      const user = userEvent.setup({ delay: null });
      mockVerifyMutateAsync.mockRejectedValue(
        new ApiErrorException('server-written sentence', 400, undefined, code),
      );

      render(<SteamConnectionCard {...cardProps()} />);

      await user.type(screen.getByLabelText('Steam profile address'), '76561198012345678');
      await user.type(
        screen.getByLabelText('Steam Web API Key'),
        'ABCD1234ABCD1234ABCD1234ABCD1234',
      );
      await user.click(screen.getByRole('button', { name: 'Verify & Connect' }));

      await waitFor(() => expect(toast.error).toHaveBeenCalledWith(text));
      if (field) {
        expect(screen.getByLabelText(field).closest('.space-y-2')).toHaveTextContent(text);
      } else {
        expect(screen.queryByText(text)).not.toBeInTheDocument();
      }
      expect(screen.getByLabelText('Steam profile address')).toHaveValue('76561198012345678');
    });
  });

  describe('help accordions', () => {
    it('tells the user to paste their profile address, with no lookup site', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard {...cardProps()} />);

      await user.click(screen.getByText('How do I find my profile address?'));

      await waitFor(() => {
        expect(screen.getByText(/the link to your Steam profile page/)).toBeInTheDocument();
      });
      expect(screen.queryByText(/steamid\.io/)).not.toBeInTheDocument();
      expect(screen.getByText(/Copy the address/)).toBeInTheDocument();
    });

    it('expands API key help accordion when clicked', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard {...cardProps()} />);

      const apiKeyHelp = screen.getByText('How do I get an API key?');
      await user.click(apiKeyHelp);

      await waitFor(() => {
        expect(
          screen.getByText(/A Steam Web API key allows Nexorious to read your game library/),
        ).toBeInTheDocument();
      });
    });
  });
});

describe('SteamConnectionCard store sign-in', () => {
  const connected = { ...cardProps({ connected: true, account: 'Ana' }) };
  const field = () => screen.getByLabelText('Store sign-in');

  beforeEach(() => {
    vi.clearAllMocks();
    mockAddStoreSignIn.mockResolvedValue(undefined);
    mockRemoveStoreSignIn.mockResolvedValue(undefined);
  });

  it('is offered only once Steam is connected', () => {
    render(<SteamConnectionCard {...cardProps()} />);
    expect(screen.queryByLabelText('Store sign-in')).not.toBeInTheDocument();
  });

  it('warns what the sign-in gives access to, and adds the one pasted', async () => {
    const user = userEvent.setup({ delay: null });
    render(<SteamConnectionCard {...connected} />);

    expect(screen.getByText(/close to full access to your Steam account/)).toBeInTheDocument();
    await user.type(field(), '  steamRefresh_steam=abc  ');
    await user.click(screen.getByRole('button', { name: 'Add store sign-in' }));

    await waitFor(() => expect(mockAddStoreSignIn).toHaveBeenCalledWith('steamRefresh_steam=abc'));
    expect(toast.success).toHaveBeenCalledWith(
      'Store sign-in added. The next sync brings in your DLC.',
    );
  });

  it('shows a refusal on the field', async () => {
    const user = userEvent.setup({ delay: null });
    mockAddStoreSignIn.mockRejectedValue(
      new ApiErrorException('server text', 400, undefined, 'steam_store_sign_in_other_account'),
    );
    render(<SteamConnectionCard {...connected} />);

    await user.type(field(), 'abc');
    await user.click(screen.getByRole('button', { name: 'Add store sign-in' }));

    expect(
      await screen.findByText(/belongs to another Steam account than the one connected/),
    ).toBeInTheDocument();
  });

  it('replaces a stored one', async () => {
    const user = userEvent.setup({ delay: null });
    render(<SteamConnectionCard {...connected} storeSignIn="stored" />);

    expect(screen.queryByLabelText('Store sign-in')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Replace' }));
    await user.type(field(), 'new');
    await user.click(screen.getByRole('button', { name: 'Replace store sign-in' }));

    await waitFor(() => expect(mockAddStoreSignIn).toHaveBeenCalledWith('new'));
    await waitFor(() => expect(screen.queryByLabelText('Store sign-in')).not.toBeInTheDocument());
  });

  it('removes a stored one after asking', async () => {
    const user = userEvent.setup({ delay: null });
    render(<SteamConnectionCard {...connected} storeSignIn="stored" />);

    await user.click(screen.getByRole('button', { name: 'Remove' }));
    expect(mockRemoveStoreSignIn).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'Remove store sign-in' }));

    await waitFor(() => expect(mockRemoveStoreSignIn).toHaveBeenCalled());
  });

  it('asks for the store sign-in again, not the key, when Steam refused it', () => {
    render(
      <SteamConnectionCard
        {...cardProps({ connected: true, credentialsError: true, account: 'Ana' })}
        storeSignIn="refused"
      />,
    );

    expect(screen.getByText('Steam no longer accepts your store sign-in')).toBeInTheDocument();
    expect(field()).toBeInTheDocument();
    expect(screen.getByText('Connected as Ana')).toBeInTheDocument();
    expect(screen.queryByLabelText('Steam Web API Key')).not.toBeInTheDocument();
  });

  it('asks for the key when the key was refused', () => {
    render(
      <SteamConnectionCard
        {...cardProps({ connected: true, credentialsError: true, account: 'Ana' })}
        storeSignIn="stored"
      />,
    );

    expect(screen.getByLabelText('Steam Web API Key')).toBeInTheDocument();
    expect(screen.queryByText(/no longer accepts your store sign-in/)).not.toBeInTheDocument();
  });
});

describe('SteamConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  afterEach(() => helper.restore());

  it('offers no Handoff for the Web API key, even when the helper supports Steam', async () => {
    helper = fakeBrowserHelper({ storefronts: ['steam'] });
    render(<SteamConnectionCard {...cardProps()} />);

    await act(() => new Promise((r) => setTimeout(r)));
    expect(
      screen.queryByRole('button', { name: 'Get sign-in from this browser' }),
    ).not.toBeInTheDocument();
  });

  it('adds the store sign-in the helper hands over', async () => {
    mockAddStoreSignIn.mockResolvedValue(undefined);
    const user = userEvent.setup({ delay: null });
    helper = fakeBrowserHelper({ storefronts: ['steam'] });
    render(<SteamConnectionCard {...cardProps({ connected: true, account: 'Ana' })} />);

    const start = await screen.findByRole('button', { name: 'Get sign-in from this browser' });
    // Without it Steam sets no cookie, and the Handoff would wait for ever.
    expect(screen.getByText(/If you are already signed in without it, sign out/)).toBeVisible();
    await user.click(start);
    helper.value('handed-over');

    await waitFor(() => expect(mockAddStoreSignIn).toHaveBeenCalledWith('handed-over'));
  });
});
