import { describe, it, expect, vi, beforeEach } from 'vitest';
import { fireEvent, render, screen } from '@/test/test-utils';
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
  useChangelogContent: (params: { all?: boolean }) => mockUseChangelogContent(params),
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

  describe('version dropdown', () => {
    const versions = ['0.3.0', '0.2.0', '0.1.0'];
    const pageHeight = 1000;

    beforeEach(() => {
      mockUseChangelogContent.mockReturnValue({
        isLoading: false,
        data: {
          available: true,
          current: '0.3.0',
          markdown: versions.map((v) => `## ${v}\n\n### Features\n\n- change`).join('\n\n'),
          entries: versions.map((version) => ({ version, date: '2026-01-01', groups: [] })),
        },
      });
    });

    async function openFullChangelog() {
      render(<WhatsNew hasUnseen={false} />);
      await userEvent.click(screen.getByRole('button', { name: "What's new" }));
      expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: 'View full changelog' }));
      const notes = screen.getByRole('region', { name: 'Release notes' });
      // jsdom has no layout: put each version's heading one page further down.
      for (const [i, v] of versions.entries()) {
        const heading = await screen.findByRole('heading', { level: 2, name: v });
        heading.getBoundingClientRect = () => new DOMRect(0, i * pageHeight - notes.scrollTop);
      }
      return { notes, dropdown: screen.getByRole('combobox', { name: 'Version' }) };
    }

    it('scrolls to the picked version and keeps it selected', async () => {
      const { notes, dropdown } = await openFullChangelog();
      expect(dropdown).toHaveTextContent('0.3.0');

      await userEvent.click(dropdown);
      await userEvent.click(screen.getByRole('option', { name: /0\.1\.0/ }));
      expect(notes.scrollTop).toBe(2 * pageHeight);

      // The browser stops short of a last version that is less than a page
      // long; the jump's own scroll event must not select the one before it.
      notes.scrollTop = 2 * pageHeight - 200;
      fireEvent.scroll(notes);
      expect(dropdown).toHaveTextContent('0.1.0');
    });

    it('follows the version being read', async () => {
      const { notes, dropdown } = await openFullChangelog();
      notes.scrollTop = pageHeight + 100;
      fireEvent.scroll(notes);
      expect(dropdown).toHaveTextContent('0.2.0');
    });

    it('moves the keyboard into the notes, so its keys scroll them', async () => {
      const { notes } = await openFullChangelog();
      expect(notes).toHaveFocus();
    });
  });
});
