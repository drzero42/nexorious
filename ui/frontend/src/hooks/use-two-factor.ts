import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import * as authApi from '@/api/auth';
import { apiKeysKeys } from './use-api-keys';

const twoFactorKeys = {
  status: () => ['two-factor', 'status'] as const,
};

export function useTwoFactorStatus() {
  return useQuery({
    queryKey: twoFactorKeys.status(),
    queryFn: () => authApi.getTwoFactorStatus(),
  });
}

export function useConfirmTwoFactor() {
  const queryClient = useQueryClient();
  return useMutation<string[], Error, { code: string; revokeApiKeys: boolean }>({
    mutationFn: ({ code, revokeApiKeys }) => authApi.confirmTwoFactor(code, revokeApiKeys),
    onSuccess: (_codes, { revokeApiKeys }) => {
      void queryClient.invalidateQueries({ queryKey: twoFactorKeys.status() });
      if (revokeApiKeys) void queryClient.invalidateQueries({ queryKey: apiKeysKeys.all });
    },
  });
}

export function useDisableTwoFactor() {
  const queryClient = useQueryClient();
  return useMutation<void, Error, { currentPassword: string; code: string }>({
    mutationFn: ({ currentPassword, code }) => authApi.disableTwoFactor(currentPassword, code),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: twoFactorKeys.status() });
    },
  });
}
