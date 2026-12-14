import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import type { User } from '@/types';
import { AdminLayout } from './route';

const h = vi.hoisted(() => ({
  navigate: vi.fn(),
  user: null as Partial<User> | null,
}));

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => () => ({}),
  Outlet: () => <div data-testid="admin-page" />,
  useNavigate: () => h.navigate,
}));
vi.mock('@/providers', () => ({ useAuth: () => ({ user: h.user }) }));

// Every /admin/... page renders under this layout, so it alone keeps
// non-admins out.
describe('AdminLayout', () => {
  beforeEach(() => {
    h.navigate.mockClear();
  });

  it('redirects a non-admin to the dashboard and renders no admin page', () => {
    h.user = { id: 'u1', username: 'player', isAdmin: false };

    render(<AdminLayout />);

    expect(h.navigate).toHaveBeenCalledWith({ to: '/dashboard', replace: true });
    expect(screen.queryByTestId('admin-page')).not.toBeInTheDocument();
  });

  it('renders the admin page for an admin', () => {
    h.user = { id: 'u1', username: 'admin', isAdmin: true };

    render(<AdminLayout />);

    expect(screen.getByTestId('admin-page')).toBeInTheDocument();
    expect(h.navigate).not.toHaveBeenCalled();
  });

  it('renders nothing and does not redirect until the user is known', () => {
    h.user = null;

    render(<AdminLayout />);

    expect(screen.queryByTestId('admin-page')).not.toBeInTheDocument();
    expect(h.navigate).not.toHaveBeenCalled();
  });
});
