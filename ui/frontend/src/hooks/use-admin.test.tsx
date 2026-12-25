import { describe, it, expect, vi } from 'vitest';
import type { ReactNode } from 'react';
import { renderHook, act } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import type { AdminUser } from '@/types';
import { adminKeys, useDeleteAdminUser, useUpdateAdminUser } from './use-admin';

const API_URL = '/api';

const alice: AdminUser = {
  id: 'u1',
  username: 'alice',
  isAdmin: false,
  isActive: true,
  twoFactorEnabled: false,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

// The cache is seeded without observers, so entries must outlive gcTime 0.
function setup() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
  queryClient.setQueryData(adminKeys.userList(), [alice]);
  queryClient.setQueryData(adminKeys.user('u1'), alice);
  queryClient.setQueryData(adminKeys.statistics(), { totalUsers: 1 });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
}

describe('use-admin hooks', () => {
  it('useUpdateAdminUser shows the updated user in the list and detail at once', async () => {
    server.use(
      http.put(`${API_URL}/auth/admin/users/u1`, () =>
        HttpResponse.json({
          id: 'u1',
          username: 'alice',
          is_admin: false,
          is_active: false,
          created_at: alice.createdAt,
          updated_at: '2026-02-01T00:00:00Z',
        }),
      ),
      http.get(`${API_URL}/auth/admin/users*`, () => new HttpResponse(null, { status: 500 })),
    );
    const { queryClient, wrapper } = setup();

    const { result } = renderHook(() => useUpdateAdminUser(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ id: 'u1', data: { is_active: false } });
    });

    expect(queryClient.getQueryData<AdminUser>(adminKeys.user('u1'))?.isActive).toBe(false);
    expect(queryClient.getQueryData<AdminUser[]>(adminKeys.userList())?.[0].isActive).toBe(false);
    expect(queryClient.getQueryState(adminKeys.statistics())?.isInvalidated).toBe(true);
  });

  it('useDeleteAdminUser marks the list and statistics stale but leaves the open user page alone', async () => {
    const detailFetch = vi.fn();
    server.use(
      http.delete(`${API_URL}/auth/admin/users/u1`, () => new HttpResponse(null, { status: 204 })),
      http.get(`${API_URL}/auth/admin/users/u1`, () => {
        detailFetch();
        return HttpResponse.json({ detail: 'User not found' }, { status: 404 });
      }),
    );
    const { queryClient, wrapper } = setup();

    const { result } = renderHook(() => useDeleteAdminUser(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync('u1');
    });

    expect(queryClient.getQueryState(adminKeys.userList())?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(adminKeys.statistics())?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(adminKeys.user('u1'))?.isInvalidated).toBe(false);
    expect(detailFetch).not.toHaveBeenCalled();
  });
});
