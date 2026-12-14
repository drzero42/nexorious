import { describe, it, expect, vi } from 'vitest';
import type { ReactNode } from 'react';
import { renderHook, waitFor, act } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { QueryWrapper, createTestQueryClient } from '@/test/test-utils';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  gameKeys,
  useUserGames,
  useUserGame,
  useSearchIGDB,
  useActiveGames,
  useUpdateUserGame,
  useDeleteUserGame,
} from './use-games';

const API_URL = '/api';

const emptyList = { user_games: [], total: 0, page: 1, per_page: 20, pages: 0 };

const mockUserGame = {
  id: 'ug-1',
  game: { id: 1, title: 'Test Game', rating_count: 0 },
  is_loved: false,
  play_status: 'completed',
  is_wishlisted: false,
  hours_played: 0,
  platforms: [],
  created_at: '2024-01-01T00:00:00Z',
  updated_at: '2024-01-01T00:00:00Z',
};

// Mutation tests seed the cache without an observer, so entries must outlive gcTime 0.
function cacheKeepingQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
}

function wrapperFor(queryClient: QueryClient) {
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

describe('use-games hooks', () => {
  describe('enabled guards', () => {
    it('useUserGame does not fetch when the ID is undefined', () => {
      const fetchSpy = vi.fn();
      server.use(
        http.get(`${API_URL}/user-games/*`, () => {
          fetchSpy();
          return HttpResponse.json(mockUserGame);
        }),
      );

      const { result } = renderHook(() => useUserGame(undefined), { wrapper: QueryWrapper });

      expect(result.current.isPending).toBe(true);
      expect(result.current.fetchStatus).toBe('idle');
      expect(fetchSpy).not.toHaveBeenCalled();
    });

    it('useSearchIGDB does not search below 3 characters', () => {
      const fetchSpy = vi.fn();
      server.use(
        http.post(`${API_URL}/games/search/igdb`, () => {
          fetchSpy();
          return HttpResponse.json({ games: [], total: 0 });
        }),
      );

      const { result } = renderHook(() => useSearchIGDB('ze'), { wrapper: QueryWrapper });

      expect(result.current.isPending).toBe(true);
      expect(result.current.fetchStatus).toBe('idle');
      expect(fetchSpy).not.toHaveBeenCalled();
    });

    it('useSearchIGDB searches a short purely-numeric query (an IGDB id)', async () => {
      let capturedQuery: string | null = null;
      server.use(
        http.post(`${API_URL}/games/search/igdb`, async ({ request }) => {
          capturedQuery = ((await request.json()) as { query: string }).query;
          return HttpResponse.json({ games: [], total: 0 });
        }),
      );

      const { result } = renderHook(() => useSearchIGDB('12'), { wrapper: QueryWrapper });

      await waitFor(() => expect(result.current.isSuccess).toBe(true));
      expect(capturedQuery).toBe('12');
    });
  });

  describe('caching', () => {
    it('useSearchIGDB caches each externalGameId separately', async () => {
      let calls = 0;
      server.use(
        http.post(`${API_URL}/games/search/igdb`, () => {
          calls++;
          return HttpResponse.json({ games: [], total: 0 });
        }),
      );
      const wrapper = wrapperFor(createTestQueryClient());

      renderHook(() => useSearchIGDB('zelda', { externalGameId: 'eg-a' }), { wrapper });
      renderHook(() => useSearchIGDB('zelda', { externalGameId: 'eg-b' }), { wrapper });

      await waitFor(() => expect(calls).toBe(2));
    });

    it('useUserGames fetches separately for different params', async () => {
      let fetchCount = 0;
      server.use(
        http.get(`${API_URL}/user-games`, () => {
          fetchCount++;
          return HttpResponse.json(emptyList);
        }),
      );
      const wrapper = wrapperFor(createTestQueryClient());

      const first = renderHook(() => useUserGames({ status: ['completed'] }), { wrapper });
      await waitFor(() => expect(first.result.current.isSuccess).toBe(true));
      const second = renderHook(() => useUserGames({ status: ['in_progress'] }), { wrapper });
      await waitFor(() => expect(second.result.current.isSuccess).toBe(true));

      expect(fetchCount).toBe(2);
    });
  });

  describe('useActiveGames', () => {
    it('fetches in-progress and replay games in a single call of up to 100', async () => {
      let requestCount = 0;
      let query: URLSearchParams | undefined;
      server.use(
        http.get(`${API_URL}/user-games`, ({ request }) => {
          requestCount++;
          query = new URL(request.url).searchParams;
          return HttpResponse.json(emptyList);
        }),
      );

      const { result } = renderHook(() => useActiveGames(), { wrapper: QueryWrapper });

      await waitFor(() => expect(result.current.isSuccess).toBe(true));
      expect(requestCount).toBe(1);
      expect(query?.getAll('play_status')).toEqual(['in_progress', 'replay']);
      expect(query?.get('per_page')).toBe('100');
    });
  });

  describe('mutations', () => {
    it('useUpdateUserGame stores the updated game and marks game lists stale', async () => {
      const updated = { ...mockUserGame, is_loved: true };
      server.use(http.put(`${API_URL}/user-games/ug-1`, () => HttpResponse.json(updated)));
      const queryClient = cacheKeepingQueryClient();
      queryClient.setQueryData(gameKeys.list({}), { items: [] });

      const { result } = renderHook(() => useUpdateUserGame(), {
        wrapper: wrapperFor(queryClient),
      });
      await act(async () => {
        await result.current.mutateAsync({ id: 'ug-1', data: { isLoved: true } });
      });

      expect(queryClient.getQueryData(gameKeys.detail('ug-1'))).toEqual(updated);
      expect(queryClient.getQueryState(gameKeys.list({}))?.isInvalidated).toBe(true);
    });

    it('useDeleteUserGame drops the deleted game instead of refetching it', async () => {
      const detailFetch = vi.fn();
      server.use(
        http.delete(`${API_URL}/user-games/ug-1`, () => new HttpResponse(null, { status: 204 })),
        http.get(`${API_URL}/user-games/ug-1`, () => {
          detailFetch();
          return HttpResponse.json(mockUserGame);
        }),
      );
      const queryClient = cacheKeepingQueryClient();
      queryClient.setQueryData(gameKeys.detail('ug-1'), mockUserGame);
      queryClient.setQueryData(gameKeys.list({}), { items: [] });

      const { result } = renderHook(() => useDeleteUserGame(), {
        wrapper: wrapperFor(queryClient),
      });
      await act(async () => {
        await result.current.mutateAsync('ug-1');
      });

      expect(queryClient.getQueryData(gameKeys.detail('ug-1'))).toBeUndefined();
      expect(queryClient.getQueryState(gameKeys.list({}))?.isInvalidated).toBe(true);
      expect(detailFetch).not.toHaveBeenCalled();
    });
  });
});
