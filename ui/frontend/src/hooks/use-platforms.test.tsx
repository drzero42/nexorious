import { describe, it, expect, vi } from 'vitest';
import type { ReactNode } from 'react';
import { renderHook, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { QueryWrapper, createTestQueryClient } from '@/test/test-utils';
import { useAllPlatforms, useAllStorefronts, useStorefront } from './use-platforms';

const API_URL = '/api';

function sharedClientWrapper() {
  const queryClient = createTestQueryClient();
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

describe('use-platforms hooks', () => {
  // Platforms and storefronts rarely change, so each list is fetched once and
  // every later consumer reads it from the cache.
  it.each([
    ['useAllPlatforms', useAllPlatforms, `${API_URL}/platforms`, { platforms: [] }],
    [
      'useAllStorefronts',
      useAllStorefronts,
      `${API_URL}/platforms/storefronts`,
      { storefronts: [] },
    ],
  ] as const)(
    '%s fetches its list once for every consumer',
    async (_name, hook, endpoint, body) => {
      const fetchSpy = vi.fn();
      server.use(
        http.get(endpoint, () => {
          fetchSpy();
          return HttpResponse.json(body);
        }),
      );
      const wrapper = sharedClientWrapper();

      const first = renderHook(() => hook(), { wrapper });
      await waitFor(() => expect(first.result.current.isSuccess).toBe(true));
      const second = renderHook(() => hook(), { wrapper });

      expect(second.result.current.isSuccess).toBe(true);
      expect(fetchSpy).toHaveBeenCalledTimes(1);
    },
  );

  it('useStorefront does not fetch when the name is undefined', () => {
    const fetchSpy = vi.fn();
    server.use(
      http.get(`${API_URL}/platforms/storefronts/*`, () => {
        fetchSpy();
        return HttpResponse.json({ name: 'steam', display_name: 'Steam' });
      }),
    );

    const { result } = renderHook(() => useStorefront(undefined), { wrapper: QueryWrapper });

    expect(result.current.isPending).toBe(true);
    expect(result.current.fetchStatus).toBe('idle');
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
