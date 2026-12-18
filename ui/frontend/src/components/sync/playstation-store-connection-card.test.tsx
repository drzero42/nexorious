import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { fakeBrowserHelper } from '@/test/fake-browser-helper';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { ApiErrorException } from '@/api/client';
import { PlaystationStoreConnectionCard } from './playstation-store-connection-card';
import { cardProps } from '@/test/connection-card-props';

// Mock hooks
const mockConfigureMutateAsync = vi.fn();

vi.mock('@/hooks', () => ({
  useConnectPlaystationStore: vi.fn(() => ({
    mutateAsync: mockConfigureMutateAsync,
    isPending: false,
  })),
  useDisconnect: vi.fn(() => ({ mutateAsync: vi.fn(), isPending: false })),
  useStorefront: vi.fn(() => ({ data: { display_name: 'PlayStation Store' } })),
}));

describe('PlaystationStoreConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('not configured state', () => {
    it('shows the connection form, configure button, help accordion, and description', () => {
      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      expect(screen.getByLabelText('NPSSO Token')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Configure PSN' })).toBeInTheDocument();
      expect(screen.getByText('How do I get my NPSSO token?')).toBeInTheDocument();
      expect(
        screen.getByText('Connect your PlayStation Store account to sync your game library'),
      ).toBeInTheDocument();
    });

    it('says the connection is unofficial, without asking for a confirmation', () => {
      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      expect(screen.getByText(/not supported by PlayStation Store/)).toBeInTheDocument();
      expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Configure PSN' })).toBeEnabled();
    });
  });

  describe('configured state', () => {
    it('shows account details, disconnect button, and hides the connection form', () => {
      render(
        <PlaystationStoreConnectionCard
          {...cardProps({ connected: true, account: 'TestPSNUser' })}
        />,
      );

      expect(screen.getByText('Connected as TestPSNUser')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
      expect(screen.getByText('Your PlayStation Store account is connected')).toBeInTheDocument();
      expect(screen.queryByLabelText('NPSSO Token')).not.toBeInTheDocument();
    });
  });

  describe('credentials error state', () => {
    it('shows warning when credentials error', () => {
      render(
        <PlaystationStoreConnectionCard
          {...cardProps({ connected: true, credentialsError: true, account: 'TestPSNUser' })}
        />,
      );

      expect(screen.getByText(/Your NPSSO token has expired/)).toBeInTheDocument();
    });

    it('shows reconfigure form when credentials error', () => {
      render(
        <PlaystationStoreConnectionCard
          {...cardProps({ connected: true, credentialsError: true, account: 'TestPSNUser' })}
        />,
      );

      expect(screen.getByLabelText('NPSSO Token')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Reconfigure' })).toBeInTheDocument();
    });
  });

  describe('form validation', () => {
    it('validates NPSSO token format - shows error for too short token', async () => {
      const user = userEvent.setup({ delay: null });

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      await user.type(tokenInput, '12345');

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('NPSSO token must be exactly 64 characters')).toBeInTheDocument();
      });
    });

    it('validates NPSSO token format - shows error for too long token', async () => {
      const user = userEvent.setup({ delay: null });

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      await user.type(tokenInput, 'a'.repeat(70));

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(screen.getByText('NPSSO token must be exactly 64 characters')).toBeInTheDocument();
      });
    });

    it('validates NPSSO token format - shows error for invalid characters', async () => {
      const user = userEvent.setup({ delay: null });

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      // Exactly 64 characters but contains invalid characters (hyphens)
      await user.type(
        tokenInput,
        'abcd1234-fgh5678-jkl9012-nop3456-rst7890-vwx1234-zab5678-1234567',
      );

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(
          screen.getByText('NPSSO token must contain only alphanumeric characters'),
        ).toBeInTheDocument();
      });
    });

    it('accepts valid NPSSO token format (64 alphanumeric characters)', async () => {
      const user = userEvent.setup({ delay: null });
      mockConfigureMutateAsync.mockResolvedValue(undefined);

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      const validToken = 'a'.repeat(64);
      await user.type(tokenInput, validToken);

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(mockConfigureMutateAsync).toHaveBeenCalledWith(validToken);
      });
    });
  });

  describe('form submission', () => {
    it('calls configurePlaystationStore on successful form submission', async () => {
      const user = userEvent.setup({ delay: null });
      mockConfigureMutateAsync.mockResolvedValue(undefined);

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      const validToken = 'a'.repeat(64);
      await user.type(tokenInput, validToken);

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      await waitFor(() => {
        expect(mockConfigureMutateAsync).toHaveBeenCalledWith(validToken);
      });
    });

    it("shows the server's coded refusal of a token on its field, in the interface's words", async () => {
      const user = userEvent.setup({ delay: null });
      mockConfigureMutateAsync.mockRejectedValue(
        new ApiErrorException('server-written sentence', 400, undefined, 'invalid_npsso_token'),
      );

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenInput = screen.getByLabelText('NPSSO Token');
      await user.type(tokenInput, 'a'.repeat(64));

      const submitButton = screen.getByRole('button', { name: 'Configure PSN' });
      await user.click(submitButton);

      expect(
        await screen.findByText(
          'PlayStation did not accept that NPSSO token. Get a new one and try again.',
        ),
      ).toBeInTheDocument();
      expect(tokenInput).toHaveValue('a'.repeat(64));
    });
  });

  describe('help accordion', () => {
    it('expands NPSSO token help accordion revealing token guidance and the security warning', async () => {
      const user = userEvent.setup({ delay: null });

      render(<PlaystationStoreConnectionCard {...cardProps()} />);

      const tokenHelp = screen.getByText('How do I get my NPSSO token?');
      await user.click(tokenHelp);

      await waitFor(() => {
        expect(screen.getByText(/Your NPSSO token is a session cookie/)).toBeInTheDocument();
      });
      expect(screen.getByText(/expires approximately every 2 months/)).toBeInTheDocument();
    });
  });
});

describe('PlaystationStoreConnectionCard with the Browser helper', () => {
  let helper: ReturnType<typeof fakeBrowserHelper>;
  afterEach(() => helper.restore());

  it('connects with the sign-in the helper hands back', async () => {
    mockConfigureMutateAsync.mockResolvedValue({ account: 'psn' });
    helper = fakeBrowserHelper({ storefronts: ['playstation-store'] });
    render(<PlaystationStoreConnectionCard {...cardProps()} />);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Get sign-in from this browser' }),
    );
    expect(helper.lastSent('handoff')).toMatchObject({ storefront: 'playstation-store' });

    helper.value('N'.repeat(64));

    await waitFor(() => expect(mockConfigureMutateAsync).toHaveBeenCalledWith('N'.repeat(64)));
  });
});
