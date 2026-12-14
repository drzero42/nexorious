import { useEffect } from 'react';
import { createFileRoute, Outlet, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';

export const Route = createFileRoute('/_authenticated/admin')({
  component: AdminLayout,
});

/**
 * The layout of every /admin/... page: it sends a non-admin to the dashboard
 * and renders the page only for an admin.
 */
export function AdminLayout() {
  const navigate = useNavigate();
  const { user } = useAuth();

  useEffect(() => {
    if (user && !user.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [user, navigate]);

  if (!user?.isAdmin) {
    return null;
  }

  return <Outlet />;
}
