import { describe, it, expect } from 'vitest';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { endSession } from '@/lib/session';
import { settingsKey, useUpdateSettings } from './use-settings';

const API_URL = '/api';

const saved = { deal_region: 'DK', date_format: 'auto', theme: 'dark', language: 'en' };

// Its own client rather than createTestQueryClient: under gcTime 0 the settings
// the test seeds would be collected, having no observer, before it reads them.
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

  it('does not write into the cache once the session ended during the save', async () => {
    const response = heldResponse();
    server.use(
      http.patch(`${API_URL}/settings`, async () => {
        await response.released;
        return HttpResponse.json(saved);
      }),
    );
    const { queryClient, result } = setup();

    result.current.mutate({ theme: 'dark' });
    await waitFor(() => expect(result.current.isPending).toBe(true));
    // Sign-out while the save is in flight, then the next user's settings load.
    endSession();
    queryClient.clear();
    const nextUsers = { dealRegion: 'SE', dateFormat: 'auto', theme: 'system', language: 'sv' };
    queryClient.setQueryData(settingsKey, nextUsers);
    response.release();

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(queryClient.getQueryData(settingsKey)).toEqual(nextUsers);
  });
});
