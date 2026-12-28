import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { Menu } from 'lucide-react';
import { NavDrawer } from './nav-drawer';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to }: { children: ReactNode; to: string }) => <a href={to}>{children}</a>,
}));

vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { username: 'abo', isAdmin: false }, logout: vi.fn() }),
}));

const mockUseFooterNews = vi.fn();
vi.mock('./use-footer-news', () => ({ useFooterNews: () => mockUseFooterNews() }));

vi.mock('./nav-items', () => ({
  useNavItems: () => ({ mainItems: [], adminSection: {}, navHrefs: [] }),
}));
vi.mock('./nav-link', () => ({ NavLink: () => null }));
vi.mock('./nav-section', () => ({ NavSectionCollapsible: () => null }));
vi.mock('./use-active-nav-href', () => ({ useActiveNavHref: () => undefined }));
vi.mock('./use-support-links', () => ({
  useSupportLinks: () => [
    {
      label: 'Report a problem',
      icon: () => null,
      external: true,
      anchor: { href: 'https://example.com/report', target: '_blank', rel: 'noopener' },
    },
  ],
}));
vi.mock('./version-footer', () => ({
  VersionFooter: () => <div>version footer</div>,
}));

describe('NavDrawer', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseFooterNews.mockReturnValue({ showWhatsNew: false, unseenChanges: false });
  });

  // The drawer is the only place a phone or the icon rail shows the version,
  // What's new and the update notice.
  it('shows the version footer when opened', async () => {
    render(<NavDrawer icon={Menu} />);
    expect(screen.queryByText('version footer')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Open menu' }));

    expect(screen.getByRole('dialog')).toHaveTextContent('version footer');
  });

  // Phones have no user menu, so the drawer is their only way to these.
  it('has the support links', async () => {
    render(<NavDrawer icon={Menu} />);
    await userEvent.click(screen.getByRole('button', { name: 'Open menu' }));
    expect(screen.getByRole('link', { name: 'Report a problem' })).toHaveAttribute(
      'href',
      'https://example.com/report',
    );
  });

  it('has no dot when the footer has no news', () => {
    render(<NavDrawer icon={Menu} />);
    expect(screen.getByRole('button')).toHaveAccessibleName('Open menu');
  });

  it('marks the button when a newer version is available', () => {
    mockUseFooterNews.mockReturnValue({
      version: '0.9.0',
      showWhatsNew: true,
      unseenChanges: false,
      updateUrl: 'https://github.com/drzero42/nexorious/releases/tag/v0.10.0',
    });
    render(<NavDrawer icon={Menu} />);
    expect(screen.getByRole('button')).toHaveAccessibleName(
      'Open menu A newer version is available',
    );
  });

  it('marks the button when there are unseen changelog entries', () => {
    mockUseFooterNews.mockReturnValue({
      version: '0.9.0',
      showWhatsNew: true,
      unseenChanges: true,
    });
    render(<NavDrawer icon={Menu} />);
    expect(screen.getByRole('button')).toHaveAccessibleName('Open menu new changelog entries');
  });
});
