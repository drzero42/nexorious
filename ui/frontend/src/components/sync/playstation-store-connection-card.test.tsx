import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { ApiErrorException } from '@/api/client';
import { PlaystationStoreConnectionCard } from './playstation-store-connection-card';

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

vi.mock('sonner', () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

describe('PlaystationStoreConnectionCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('not configured state', () => {
    it('shows the connection form, configure button, help accordion, and description', () => {
      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

      expect(screen.getByLabelText('NPSSO Token')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Configure PSN' })).toBeInTheDocument();
      expect(screen.getByText('How do I get my NPSSO token?')).toBeInTheDocument();
      expect(
        screen.getByText('Connect your PlayStation Store account to sync your game library'),
      ).toBeInTheDocument();
    });
  });

  describe('configured state', () => {
    it('shows account details, disconnect button, and hides the connection form', () => {
      render(
        <PlaystationStoreConnectionCard
          connected={true}
          credentialsError={false}
          account="TestPSNUser"
          disabled={false}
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
          connected={true}
          credentialsError={true}
          account="TestPSNUser"
          disabled={false}
        />,
      );

      expect(screen.getByText(/Your NPSSO token has expired/)).toBeInTheDocument();
    });

    it('shows reconfigure form when credentials error', () => {
      render(
        <PlaystationStoreConnectionCard
          connected={true}
          credentialsError={true}
          account="TestPSNUser"
          disabled={false}
        />,
      );

      expect(screen.getByLabelText('NPSSO Token')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Reconfigure' })).toBeInTheDocument();
    });
  });

  describe('form validation', () => {
    it('validates NPSSO token format - shows error for too short token', async () => {
      const user = userEvent.setup({ delay: null });

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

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

      render(
        <PlaystationStoreConnectionCard
          connected={false}
          credentialsError={false}
          disabled={false}
        />,
      );

      const tokenHelp = screen.getByText('How do I get my NPSSO token?');
      await user.click(tokenHelp);

      await waitFor(() => {
        expect(screen.getByText(/Your NPSSO token is a session cookie/)).toBeInTheDocument();
      });
      expect(screen.getByText(/expires approximately every 2 months/)).toBeInTheDocument();
    });
  });
});
