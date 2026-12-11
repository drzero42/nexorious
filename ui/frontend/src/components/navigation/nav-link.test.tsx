import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi } from 'vitest';
import { NavLink } from './nav-link';
import { Library } from 'lucide-react';
import { useRouterState } from '@tanstack/react-router';

// Mock @tanstack/react-router - override useRouterState to return '/games' as pathname
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useNavigate: () => vi.fn(),
    useRouterState: vi.fn((opts?: { select?: (s: unknown) => unknown }) => {
      const state = { location: { pathname: '/games', search: '', hash: '' } };
      return opts?.select ? opts.select(state) : state;
    }),
    Link: ({
      children,
      to,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      [key: string]: unknown;
    }) => (
      <a href={to} {...(props as React.HTMLAttributes<HTMLAnchorElement>)}>
        {children}
      </a>
    ),
  };
});

const NAV_HREFS = ['/dashboard', '/games', '/wishlist', '/games/add', '/admin', '/admin/users'];

function atPath(pathname: string) {
  vi.mocked(useRouterState).mockImplementation(((opts?: { select?: (s: unknown) => unknown }) => {
    const state = { location: { pathname, search: '', hash: '' } };
    return opts?.select ? opts.select(state) : state;
  }) as typeof useRouterState);
}

describe('NavLink', () => {
  const defaultProps = {
    href: '/games',
    label: 'Library',
    icon: <Library className="h-4 w-4" data-testid="icon" />,
    navHrefs: NAV_HREFS,
  };

  describe('active state: exactly one item, the longest matching href', () => {
    const cases: [string, string, boolean][] = [
      ['/games/add', '/games/add', true],
      ['/games/add', '/games', false],
      ['/games', '/games', true],
      ['/games', '/games/add', false],
      ['/games/abc-123', '/games', true],
      ['/games/abc-123/edit', '/games', true],
      ['/games/abc-123', '/games/add', false],
      ['/gamesx', '/games', false],
      ['/admin', '/admin', true],
      ['/admin/users', '/admin', false],
      ['/admin/users/42', '/admin/users', true],
    ];
    it.each(cases)('on %s, %s active=%s', (pathname, href, active) => {
      atPath(pathname);
      render(<NavLink {...defaultProps} href={href} />);
      const link = screen.getByRole('link');
      if (active) expect(link).toHaveAttribute('aria-current', 'page');
      else expect(link).not.toHaveAttribute('aria-current');
    });
  });

  it('shows badge when count > 0', () => {
    render(<NavLink {...defaultProps} badge={5} />);
    expect(screen.getByText('5')).toBeInTheDocument();
  });

  it('hides badge when count is 0', () => {
    render(<NavLink {...defaultProps} badge={0} />);
    expect(screen.queryByText('0')).not.toBeInTheDocument();
  });

  it('applies active styles when pathname matches href', () => {
    atPath('/games');
    render(<NavLink {...defaultProps} />);
    const link = screen.getByRole('link');
    expect(link).toHaveAttribute('aria-current', 'page');
    expect(link).toHaveClass('bg-sidebar-accent');
  });

  it('calls onNavigate when clicked', async () => {
    const user = userEvent.setup();
    const onNavigate = vi.fn();
    render(<NavLink {...defaultProps} onNavigate={onNavigate} />);

    await user.click(screen.getByRole('link'));
    expect(onNavigate).toHaveBeenCalled();
  });
});
