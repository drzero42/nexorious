import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { notificationsApi } from '@/api/notifications';
import { requestPushPermission, subscribeThisBrowser } from '@/lib/push';
import { useInterfaceLanguage } from './use-interface-language';

const notificationKeys = {
  all: ['notifications'] as const,
  channels: () => [...notificationKeys.all, 'channels'] as const,
  pushChannels: () => [...notificationKeys.all, 'push-channels'] as const,
  eventTypes: () => [...notificationKeys.all, 'event-types'] as const,
  subscriptions: () => [...notificationKeys.all, 'subscriptions'] as const,
};

export function useChannels() {
  return useQuery({
    queryKey: notificationKeys.channels(),
    queryFn: notificationsApi.listChannels,
  });
}

export function useEventTypes() {
  return useQuery({
    queryKey: notificationKeys.eventTypes(),
    queryFn: notificationsApi.listEventTypes,
  });
}

export function useSubscriptions() {
  return useQuery({
    queryKey: notificationKeys.subscriptions(),
    queryFn: notificationsApi.listSubscriptions,
  });
}

export function useCreateChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (data: { name: string; url: string }) => notificationsApi.createChannel(data),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.channels() }),
  });
}

export function useUpdateChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: { name?: string; url?: string } }) =>
      notificationsApi.updateChannel(id, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.channels() }),
  });
}

export function useDeleteChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => notificationsApi.deleteChannel(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.channels() }),
  });
}

// A test notification is sent in the interface language.
export function useTestChannel() {
  const lang = useInterfaceLanguage();
  return useMutation({ mutationFn: (id: string) => notificationsApi.testChannel(id, lang) });
}

export function useTestUrl() {
  const lang = useInterfaceLanguage();
  return useMutation({ mutationFn: (url: string) => notificationsApi.testUrl(url, lang) });
}

export function usePutSubscriptions() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (eventTypes: string[]) => notificationsApi.putSubscriptions(eventTypes),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.subscriptions() }),
  });
}

export function useResetSubscriptions() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => notificationsApi.resetSubscriptions(),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.subscriptions() }),
  });
}

export function usePushChannels() {
  return useQuery({
    queryKey: notificationKeys.pushChannels(),
    queryFn: notificationsApi.listPushChannels,
  });
}

// Turns push on in this browser: asks for permission first, while the click
// that started it still counts as the user's gesture, then subscribes with the
// server's key and stores the subscription as a push channel.
export function useEnablePush() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      await requestPushPermission();
      const { public_key } = await notificationsApi.getPushKey();
      return notificationsApi.subscribePush(await subscribeThisBrowser(public_key));
    },
    onSettled: () => qc.invalidateQueries({ queryKey: notificationKeys.pushChannels() }),
  });
}

export function useRenamePushChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) =>
      notificationsApi.renamePushChannel(id, name),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.pushChannels() }),
  });
}

export function useDeletePushChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => notificationsApi.deletePushChannel(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: notificationKeys.pushChannels() }),
  });
}

// A test push is sent in the interface language. A browser that no longer
// accepts pushes is removed by the server, so the list is refreshed either way.
export function useTestPushChannel() {
  const lang = useInterfaceLanguage();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => notificationsApi.testPushChannel(id, lang),
    onSettled: () => qc.invalidateQueries({ queryKey: notificationKeys.pushChannels() }),
  });
}
