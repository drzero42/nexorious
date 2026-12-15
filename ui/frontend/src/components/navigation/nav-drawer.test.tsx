import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { NavDrawer, NavDrawerDot } from './nav-drawer';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to }: { children: ReactNode; to: string }) => <a href={to}>{children}</a>,
}));

vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { username: 'abo', isAdmin: false }, logout: vi.fn() }),
}));

const mockUseVersion = vi.fn();
const mockUseChangelogUnseen = vi.fn();
vi.mock('@/hooks', () => ({
  useVersion: () => mockUseVersion(),
  useChangelogUnseen: () => mockUseChangelogUnseen(),
}));

vi.mock('./nav-items', () => ({
  useNavItems: () => ({ mainItems: [], adminSection: {}, navHrefs: [] }),
}));
vi.mock('./nav-link', () => ({ NavLink: () => null }));
vi.mock('./nav-section', () => ({ NavSectionCollapsible: () => null }));
vi.mock('./version-footer', () => ({
  VersionFooter: () => <div>version footer</div>,
}));

describe('NavDrawer', () => {
  // The drawer is the only place a phone or the icon rail shows the version,
  // What's new and the update notice.
  it('shows the version footer when opened', async () => {
    render(
      <NavDrawer>
        <button>open</button>
      </NavDrawer>,
    );
    expect(screen.queryByText('version footer')).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'open' }));

    expect(screen.getByRole('dialog')).toHaveTextContent('version footer');
  });
});

describe('NavDrawerDot', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseVersion.mockReturnValue({ data: { version: '0.9.0', update_available: false } });
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: false } });
  });

  it('renders nothing when the footer has no news', () => {
    const { container } = render(<NavDrawerDot />);
    expect(container).toBeEmptyDOMElement();
  });

  it('flags a newer version', () => {
    mockUseVersion.mockReturnValue({
      data: {
        version: '0.9.0',
        update_available: true,
        release_url: 'https://github.com/drzero42/nexorious/releases/tag/v0.10.0',
      },
    });
    render(<NavDrawerDot />);
    expect(screen.getByText('A newer version is available')).toBeInTheDocument();
  });

  it('flags unseen changelog entries', () => {
    mockUseChangelogUnseen.mockReturnValue({ data: { has_unseen: true } });
    render(<NavDrawerDot />);
    expect(screen.getByText('new changelog entries')).toBeInTheDocument();
  });
});
