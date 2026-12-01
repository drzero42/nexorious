import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { i18n } from '@/i18n';
import { CreateApiKeyDialog } from './create-api-key-dialog';

// Mock the create mutation so no network call is made and we control the result.
const mockMutateAsync = vi.fn();
vi.mock('@/hooks', () => ({
  useCreateApiKey: () => ({ mutateAsync: mockMutateAsync, isPending: false }),
}));

describe('CreateApiKeyDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // jsdom has no clipboard by default; install a spy-able one.
    Object.assign(navigator, {
      clipboard: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('reveals the raw key exactly once and copies it, then clears on close', async () => {
    const user = userEvent.setup();
    mockMutateAsync.mockResolvedValue({
      id: 'k1',
      name: 'CI token',
      scopes: 'write',
      key: 'nxr_secret_raw_value',
      created_at: '2026-06-02T12:00:00Z',
      expires_at: null,
    });

    const onOpenChange = vi.fn();
    render(<CreateApiKeyDialog open={true} onOpenChange={onOpenChange} />);

    await user.type(screen.getByLabelText(/name/i), 'CI token');
    await user.click(screen.getByRole('button', { name: /create/i }));

    // Reveal state: the raw key is now visible.
    await waitFor(() => {
      expect(screen.getByText('nxr_secret_raw_value')).toBeInTheDocument();
    });

    // Copy button writes the raw key to the clipboard.
    await user.click(screen.getByRole('button', { name: /copy/i }));
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith('nxr_secret_raw_value');

    // Clicking Done clears the revealed key from internal state: the raw key must
    // leave the DOM and the creation form must be restored (open={true} keeps the
    // dialog mounted, so the re-render from setCreated(null) is observable).
    fireEvent.click(screen.getByRole('button', { name: /done/i }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    // The revealed key must be gone from the DOM after close, and the form restored.
    await waitFor(() => {
      expect(screen.queryByText('nxr_secret_raw_value')).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText(/name/i)).toBeInTheDocument();
  });

  it('shows the required-name message from the catalog at validation time', async () => {
    const user = userEvent.setup();
    render(<CreateApiKeyDialog open={true} onOpenChange={vi.fn()} />);

    await user.click(screen.getByRole('button', { name: /create/i }));
    expect(await screen.findByText('Name is required')).toBeInTheDocument();
    expect(mockMutateAsync).not.toHaveBeenCalled();
  });

  it('resolves the schema message when validation runs, not when the module loads', async () => {
    // Change the catalog after the schema's module has loaded: a message
    // resolved at load time would still read "Name is required".
    i18n.addResource('en', 'profile', 'apiKeys.nameRequired', 'A name is needed');
    try {
      const user = userEvent.setup();
      render(<CreateApiKeyDialog open={true} onOpenChange={vi.fn()} />);
      await user.click(screen.getByRole('button', { name: /create/i }));
      expect(await screen.findByText('A name is needed')).toBeInTheDocument();
    } finally {
      i18n.addResource('en', 'profile', 'apiKeys.nameRequired', 'Name is required');
    }
  });
});
