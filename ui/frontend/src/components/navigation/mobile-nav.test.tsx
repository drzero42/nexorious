import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MobileNav } from './mobile-nav';

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children, to }: { children: ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { username: 'abo', isAdmin: false } }),
}));
vi.mock('@/components/theme/theme-toggle', () => ({ ThemeToggle: () => null }));
vi.mock('./nav-drawer', () => ({ NavDrawer: () => <div>nav drawer</div> }));

describe('MobileNav', () => {
  // Below md the drawer is the only navigation, and the only place with the
  // version footer.
  it('opens the navigation drawer', () => {
    render(<MobileNav />);
    expect(screen.getByText('nav drawer')).toBeInTheDocument();
  });
});
