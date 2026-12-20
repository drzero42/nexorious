import { describe, it, expect } from 'vitest';
import type { ReactNode } from 'react';
import { renderHook, act } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { server } from '@/test/mocks/server';
import { gameKeys } from './use-games';
import {
  useAddPoolGame,
  useBulkAddPoolGames,
  useDeletePool,
  useRemovePoolGame,
  useReorderPools,
  useSetQueue,
  useUpdatePool,
} from './use-pools';

const API_URL = '/api';
const libraryKey = gameKeys.list({ page: 1 });

// The library's cards show each game's pools, so every change to a pool's
// members, its Queue, or a pool's name, colour or order leaves them stale.
describe('pool mutations refresh the library lists', () => {
  const ok = () => HttpResponse.json({});
  const cases: Array<[string, () => { mutateAsync: (v: never) => Promise<unknown> }, unknown]> = [
    ['add', useAddPoolGame, { poolId: 'p1', userGameId: 'ug1' }],
    ['bulk add', useBulkAddPoolGames, { poolId: 'p1', userGameIds: ['ug1'] }],
    ['remove', useRemovePoolGame, { poolId: 'p1', userGameId: 'ug1' }],
    ['set the Queue', useSetQueue, { poolId: 'p1', ids: ['ug1'] }],
    ['update a pool', useUpdatePool, { id: 'p1', data: { name: 'New' } }],
    ['delete a pool', useDeletePool, 'p1'],
    ['reorder pools', useReorderPools, ['p1']],
  ];

  it.each(cases)('%s', async (_name, useHook, vars) => {
    server.use(
      http.post(`${API_URL}/pools/*`, ok),
      http.put(`${API_URL}/pools/*`, ok),
      http.patch(`${API_URL}/pools/*`, ok),
      http.delete(`${API_URL}/pools/*`, () => new HttpResponse(null, { status: 204 })),
    );
    const qc = new QueryClient({
      defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
    });
    qc.setQueryData(libraryKey, { items: [], total: 0, page: 1, perPage: 25, pages: 1 });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    );

    const { result } = renderHook(() => useHook(), { wrapper });
    await act(() => result.current.mutateAsync(vars as never));

    expect(qc.getQueryState(libraryKey)?.isInvalidated).toBe(true);
  });
});
