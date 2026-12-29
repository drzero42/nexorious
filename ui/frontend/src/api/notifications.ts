import { api } from './client';

export interface NotificationChannel {
  id: string;
  name: string;
  created_at: string;
}

// A browser where push is on. Its subscription is never returned.
export interface PushChannel {
  id: string;
  name: string;
  created_at: string;
}

// A browser's push subscription, as PushSubscription.toJSON() gives it.
export interface PushSubscriptionBody {
  endpoint: string;
  keys: { p256dh: string; auth: string };
}

export interface EventTypeMeta {
  type: string;
  scope: 'user' | 'admin';
  category_id: string;
  category: string;
  label: string;
  default_on: boolean;
}

export const notificationsApi = {
  listChannels: () => api.get<NotificationChannel[]>('/notifications/channels'),
  createChannel: (data: { name: string; url: string }) =>
    api.post<NotificationChannel>('/notifications/channels', data),
  updateChannel: (id: string, data: { name?: string; url?: string }) =>
    api.patch<NotificationChannel>(`/notifications/channels/${id}`, data),
  deleteChannel: (id: string) => api.delete<void>(`/notifications/channels/${id}`),
  // lang is the interface language; the test notification is sent in it.
  testChannel: (id: string, lang: string) =>
    api.post<void>(`/notifications/channels/${id}/test`, undefined, { params: { lang } }),
  testUrl: (url: string, lang: string) =>
    api.post<void>('/notifications/test', { url }, { params: { lang } }),
  getPushKey: () => api.get<{ public_key: string }>('/notifications/push/key'),
  listPushChannels: () => api.get<PushChannel[]>('/notifications/push/channels'),
  subscribePush: (sub: PushSubscriptionBody) =>
    api.post<PushChannel>('/notifications/push/channels', sub),
  renamePushChannel: (id: string, name: string) =>
    api.patch<PushChannel>(`/notifications/push/channels/${id}`, { name }),
  deletePushChannel: (id: string) => api.delete<void>(`/notifications/push/channels/${id}`),
  testPushChannel: (id: string, lang: string) =>
    api.post<void>(`/notifications/push/channels/${id}/test`, undefined, { params: { lang } }),
  listEventTypes: () => api.get<EventTypeMeta[]>('/notifications/event-types'),
  listSubscriptions: () => api.get<{ event_types: string[] }>('/notifications/subscriptions'),
  putSubscriptions: (eventTypes: string[]) =>
    api.put<{ event_types: string[] }>('/notifications/subscriptions', {
      event_types: eventTypes,
    }),
  resetSubscriptions: () =>
    api.post<{ event_types: string[] }>('/notifications/subscriptions/reset'),
};
