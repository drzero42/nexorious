import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { WhatsNew } from './whats-new';

const mockUseChangelogContent = vi.fn();
const { mockSearch, mockNavigate } = vi.hoisted(() => ({
  mockSearch: vi.fn(() => ({})),
  mockNavigate: vi.fn(),
}));
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useSearch: () => mockSearch(),
  useNavigate: () => mockNavigate,
}));
vi.mock('@/hooks', () => ({
  useChangelogContent: () => mockUseChangelogContent(),
  changelogKeys: { unseen: () => ['changelog', 'unseen'] },
}));

describe('WhatsNew', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseChangelogContent.mockReturnValue({ data: undefined, isLoading: false });
    mockSearch.mockReturnValue({});
  });

  it('opens when the URL links to the changelog, and drops the link on close', async () => {
    mockSearch.mockReturnValue({ changelog: 1 });
    render(<WhatsNew hasUnseen={false} />);

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    await userEvent.keyboard('{Escape}');
    expect(mockNavigate).toHaveBeenCalledWith({ to: '/dashboard', search: {}, replace: true });
  });

  it('stays closed without the link', () => {
    render(<WhatsNew hasUnseen={false} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('shows the dot when there are unseen entries', () => {
    render(<WhatsNew hasUnseen />);
    expect(screen.getByLabelText('new changelog entries')).toBeInTheDocument();
  });

  it('does not show the dot without unseen entries', () => {
    render(<WhatsNew hasUnseen={false} />);
    expect(screen.queryByLabelText('new changelog entries')).not.toBeInTheDocument();
  });
});
