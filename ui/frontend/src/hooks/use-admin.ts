import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import * as adminApi from '@/api/admin';
import type { AdminUser, CreateUserRequest, UpdateUserRequest } from '@/types';

// Query Keys
//
// The statistics depend on the users (their number, their games), so they sit
// under users(): a change to any user makes all of them stale.
export const adminKeys = {
  all: ['admin'] as const,
  users: () => [...adminKeys.all, 'users'] as const,
  userList: () => [...adminKeys.users(), 'list'] as const,
  user: (id: string) => [...adminKeys.users(), 'detail', id] as const,
  deletionImpact: (id: string) => [...adminKeys.users(), 'deletionImpact', id] as const,
  statistics: () => [...adminKeys.users(), 'statistics'] as const,
};

// Query Hooks
//
// Admin views change outside this tab (other admins, nexctl, scheduled
// backups), so each visit refetches: staleTime 0 overrides the app default.

export function useAdminStatistics() {
  return useQuery({
    queryKey: adminKeys.statistics(),
    queryFn: () => adminApi.getAdminStatistics(),
    staleTime: 0,
  });
}

export function useAdminUsers() {
  return useQuery({
    queryKey: adminKeys.userList(),
    queryFn: () => adminApi.getUsers(),
    staleTime: 0,
  });
}

export function useAdminUser(id: string) {
  return useQuery({
    queryKey: adminKeys.user(id),
    queryFn: () => adminApi.getUserById(id),
    staleTime: 0,
  });
}

/** Fetched each time the delete dialog opens. */
export function useUserDeletionImpact(id: string, enabled: boolean) {
  return useQuery({
    queryKey: adminKeys.deletionImpact(id),
    queryFn: () => adminApi.getUserDeletionImpact(id),
    staleTime: 0,
    enabled,
  });
}

// Mutation Hooks

export function useCreateAdminUser() {
  const queryClient = useQueryClient();

  return useMutation<AdminUser, Error, CreateUserRequest>({
    mutationFn: (data) => adminApi.createUser(data),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminKeys.users() });
    },
  });
}

export function useUpdateAdminUser() {
  const queryClient = useQueryClient();

  return useMutation<AdminUser, Error, { id: string; data: UpdateUserRequest }>({
    mutationFn: ({ id, data }) => adminApi.updateUser(id, data),
    onSuccess: (updated) => {
      // Show the change at once; the invalidation below then refetches.
      queryClient.setQueryData(adminKeys.user(updated.id), updated);
      queryClient.setQueryData<AdminUser[]>(adminKeys.userList(), (users) =>
        users?.map((u) => (u.id === updated.id ? updated : u)),
      );
      void queryClient.invalidateQueries({ queryKey: adminKeys.users() });
    },
  });
}

export function useResetUserPassword() {
  return useMutation<void, Error, { id: string; newPassword: string; revokeApiKeys: boolean }>({
    mutationFn: ({ id, newPassword, revokeApiKeys }) =>
      adminApi.resetUserPassword(id, newPassword, revokeApiKeys),
  });
}

export function useResetUserTwoFactor() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (id) => adminApi.resetUserTwoFactor(id),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminKeys.users() });
    },
  });
}

export function useDeleteAdminUser() {
  const queryClient = useQueryClient();

  return useMutation<void, Error, string>({
    mutationFn: (id) => adminApi.deleteUser(id),
    onSuccess: () => {
      // Only the list and the statistics: the deleted user's own page is still
      // open, and refetching it now would fail.
      void queryClient.invalidateQueries({ queryKey: adminKeys.userList() });
      void queryClient.invalidateQueries({ queryKey: adminKeys.statistics() });
    },
  });
}
