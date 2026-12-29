import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { Sidebar } from './sidebar';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to }: { children: ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { username: 'abo', isAdmin: false }, logout: vi.fn() }),
}));
vi.mock('./index', () => ({
  useNavItems: () => ({ mainItems: [], adminSection: {}, navHrefs: [] }),
  NavLink: () => null,
  NavSectionCollapsible: () => null,
}));
vi.mock('@/components/theme/theme-toggle', () => ({ ThemeToggle: () => null }));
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
vi.mock('./version-footer', () => ({ VersionFooter: () => null }));
vi.mock('./nav-drawer', () => ({ NavDrawer: () => <div>nav drawer</div> }));

describe('Sidebar', () => {
  // The icon rail (md to lg) hides the version footer, so it needs the drawer
  // to reach it.
  it('has the navigation drawer for the icon rail', () => {
    render(<Sidebar />);
    expect(screen.getByText('nav drawer')).toBeInTheDocument();
  });

  it('has the support links in the user menu', async () => {
    render(<Sidebar />);
    await userEvent.click(screen.getByRole('button', { name: 'abo' }));
    expect(screen.getByRole('menuitem', { name: 'Report a problem' })).toHaveAttribute(
      'href',
      'https://example.com/report',
    );
  });
});
