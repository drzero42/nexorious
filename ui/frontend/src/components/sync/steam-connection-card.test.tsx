import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { SteamConnectionCard } from './steam-connection-card';
import { ApiErrorException } from '@/api/client';
import { toast } from 'sonner';

// Mock hooks
const mockVerifyMutateAsync = vi.fn();

vi.mock('@/hooks', () => ({
  useConnectSteam: vi.fn(() => ({
    mutateAsync: mockVerifyMutateAsync,
    isPending: false,
  })),
  useDisconnect: vi.fn(() => ({ mutateAsync: vi.fn(), isPending: false })),
  useStorefront: vi.fn(() => ({ data: { display_name: 'Steam' } })),
}));

vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

describe('SteamConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('not configured state', () => {
    it('shows connection form with Steam ID and API Key inputs', () => {
      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      expect(screen.getByLabelText('Steam ID')).toBeInTheDocument();
      expect(screen.getByLabelText('Steam Web API Key')).toBeInTheDocument();
    });

    it('shows "Verify & Connect" button', () => {
      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      expect(screen.getByRole('button', { name: 'Verify & Connect' })).toBeInTheDocument();
    });
  });

  describe('configured state', () => {
    it('shows "Connected as {username}" message', () => {
      render(
        <SteamConnectionCard
          connected={true}
          credentialsError={false}
          account="TestUser"
          disabled={false}
        />,
      );

      expect(screen.getByText('Connected as TestUser')).toBeInTheDocument();
    });

    it('shows disconnect button', () => {
      render(
        <SteamConnectionCard
          connected={true}
          credentialsError={false}
          account="TestUser"
          disabled={false}
        />,
      );

      expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
    });

    it('does not show connection form when configured', () => {
      render(
        <SteamConnectionCard
          connected={true}
          credentialsError={false}
          account="TestUser"
          disabled={false}
        />,
      );

      expect(screen.queryByLabelText('Steam ID')).not.toBeInTheDocument();
      expect(screen.queryByLabelText('Steam Web API Key')).not.toBeInTheDocument();
    });
  });

  describe('form validation', () => {
    it('validates Steam ID format - shows error for too short ID', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
      await user.type(steamIdInput, '12345');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('Steam ID must be 17 digits')).toBeInTheDocument();
      });
    });

    it('validates Steam ID format - shows error for invalid format', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
      // Valid length but doesn't start with 7656119
      await user.type(steamIdInput, '12345678901234567');

      const apiKeyInput = screen.getByLabelText('Steam Web API Key');
      await user.type(apiKeyInput, 'ABCD1234ABCD1234ABCD1234ABCD1234');

      const submitButton = screen.getByRole('button', { name: 'Verify & Connect' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('Invalid Steam ID format')).toBeInTheDocument();
      });
    });

    it('validates API key format - shows error for too short key', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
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

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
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

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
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
    it('connects with the entered Steam ID and API key', async () => {
      const user = userEvent.setup({ delay: null });
      mockVerifyMutateAsync.mockResolvedValue({
        connected: true,
        credentialsError: false,
        account: 'TestUser',
        disabled: false,
      });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdInput = screen.getByLabelText('Steam ID');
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
      ['invalid_steam_id', 'Steam ID', 'Steam ID not found. Please verify the number.'],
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

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      await user.type(screen.getByLabelText('Steam ID'), '76561198012345678');
      await user.type(
        screen.getByLabelText('Steam Web API Key'),
        'ABCD1234ABCD1234ABCD1234ABCD1234',
      );
      await user.click(screen.getByRole('button', { name: 'Verify & Connect' }));

      await waitFor(() => expect(toast.error).toHaveBeenCalledWith(text));
      if (field) {
        expect(screen.getByLabelText(field).parentElement).toHaveTextContent(text);
      } else {
        expect(screen.queryByText(text)).not.toBeInTheDocument();
      }
      expect(screen.getByLabelText('Steam ID')).toHaveValue('76561198012345678');
    });
  });

  describe('help accordions', () => {
    it('expands Steam ID help accordion when clicked', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

      const steamIdHelp = screen.getByText('How do I find my Steam ID?');
      await user.click(steamIdHelp);

      await waitFor(() => {
        expect(screen.getByText(/Your Steam ID is a 17-digit number/)).toBeInTheDocument();
      });
    });

    it('expands API key help accordion when clicked', async () => {
      const user = userEvent.setup({ delay: null });

      render(<SteamConnectionCard connected={false} credentialsError={false} disabled={false} />);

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
