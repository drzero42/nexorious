import { describe, it, expect } from 'vitest';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { server } from '@/test/mocks/server';
import { settingsKey, useUpdateSettings } from './use-settings';

const API_URL = '/api';

const saved = { deal_region: 'DK', date_format: 'auto', theme: 'dark', language: 'en' };

function setup() {
  const queryClient = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  queryClient.setQueryData(settingsKey, {
    dealRegion: 'US',
    dateFormat: 'auto',
    theme: 'light',
    language: 'en',
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(() => useUpdateSettings(), { wrapper });
  return { queryClient, result };
}

describe('useUpdateSettings', () => {
  it('puts the saved settings in the cache', async () => {
    server.use(http.patch(`${API_URL}/settings`, () => HttpResponse.json(saved)));
    const { queryClient, result } = setup();

    result.current.mutate({ theme: 'dark' });

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(queryClient.getQueryData(settingsKey)).toMatchObject({ theme: 'dark' });
  });

  it('does not put the settings back when the cache was cleared during the save', async () => {
    let respond!: () => void;
    const responded = new Promise<void>((resolve) => (respond = resolve));
    server.use(
      http.patch(`${API_URL}/settings`, async () => {
        await responded;
        return HttpResponse.json(saved);
      }),
    );
    const { queryClient, result } = setup();

    result.current.mutate({ theme: 'dark' });
    await waitFor(() => expect(result.current.isPending).toBe(true));
    // Sign-out clears the cache while the save is still in flight.
    queryClient.clear();
    respond();

    await waitFor(() => expect(result.current.isPending).toBe(false));
    expect(queryClient.getQueryData(settingsKey)).toBeUndefined();
  });

  it("does not overwrite the next user's settings", async () => {
    let respond!: () => void;
    const responded = new Promise<void>((resolve) => (respond = resolve));
    server.use(
      http.patch(`${API_URL}/settings`, async () => {
        await responded;
        return HttpResponse.json(saved);
      }),
    );
    const { queryClient, result } = setup();

    result.current.mutate({ theme: 'dark' });
    await waitFor(() => expect(result.current.isPending).toBe(true));
    queryClient.clear();
    const nextUsers = { dealRegion: 'SE', dateFormat: 'auto', theme: 'system', language: 'sv' };
    queryClient.setQueryData(settingsKey, nextUsers);
    respond();

    await waitFor(() => expect(result.current.isPending).toBe(false));
    expect(queryClient.getQueryData(settingsKey)).toEqual(nextUsers);
  });
});
