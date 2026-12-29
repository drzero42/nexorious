import { act, renderHook, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { useRouterState } from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import type { ReactNode } from 'react';
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { gameKeys } from '@/hooks/use-games';
import { API, userGame } from '@/test/collection-app';
import { heldResponse } from '@/test/held-response';
import { server } from '@/test/mocks/server';
import { createTestQueryClient } from '@/test/test-utils';
import type { UserGame } from '@/types';
import { useActiveNavHref } from './use-active-nav-href';

const NAV_HREFS = ['/dashboard', '/games', '/wishlist', '/games/add', '/admin', '/admin/users'];

function atPath(pathname: string) {
  vi.mocked(useRouterState).mockImplementation(((opts?: { select?: (s: unknown) => unknown }) => {
    const state = { location: { pathname, search: '', hash: '' } };
    return opts?.select ? opts.select(state) : state;
  }) as typeof useRouterState);
}

function renderActiveNavHref() {
  const queryClient = createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(() => useActiveNavHref(NAV_HREFS), { wrapper });
  return { result, queryClient };
}

/** The user games asked for, by id. */
let requested: string[];

function serveGame(answer: () => Response | Promise<Response>) {
  server.use(
    http.get(`${API}/user-games/:id`, ({ params }) => {
      requested.push(params.id as string);
      return answer();
    }),
  );
}

const game = (is_wishlisted: boolean) =>
  HttpResponse.json(userGame('g1', 'Hades', { is_wishlisted }));

beforeEach(() => {
  requested = [];
});

describe('useActiveNavHref', () => {
  it.each([
    ['/games', '/games'],
    ['/games/add', '/games/add'],
    ['/games/add/confirm', '/games/add'],
    ['/gamesx', undefined],
    ['/wishlist', '/wishlist'],
    ['/admin', '/admin'],
    ['/admin/users', '/admin/users'],
    ['/admin/users/42', '/admin/users'],
    ['/profile', undefined],
  ])('on %s is %s, without asking for a game', async (pathname, href) => {
    serveGame(() => game(true));
    atPath(pathname);
    const { result, queryClient } = renderActiveNavHref();

    expect(result.current).toBe(href);
    expect(queryClient.isFetching()).toBe(0);
    expect(requested).toEqual([]);
  });

  describe.each(['/games/g1', '/games/g1/edit'])('on %s', (pathname) => {
    beforeEach(() => atPath(pathname));

    it.each([
      ['a wishlisted game', true, '/wishlist'],
      ['any other game', false, '/games'],
    ])('for %s is the page that lists it', async (_, wishlisted, href) => {
      serveGame(() => game(wishlisted));
      const { result } = renderActiveNavHref();

      await waitFor(() => expect(result.current).toBe(href));
      expect(requested).toEqual(['g1']);
    });

    it('is nothing while the game loads', async () => {
      const { released, release } = heldResponse();
      serveGame(async () => {
        await released;
        return game(false);
      });
      const { result } = renderActiveNavHref();

      await waitFor(() => expect(requested).toEqual(['g1']));
      expect(result.current).toBeUndefined();

      release();
      await waitFor(() => expect(result.current).toBe('/games'));
    });

    it('is nothing when the game fails to load, even if it had loaded before', async () => {
      serveGame(() => game(true));
      const { result, queryClient } = renderActiveNavHref();
      await waitFor(() => expect(result.current).toBe('/wishlist'));

      serveGame(() => HttpResponse.json({ message: 'not found' }, { status: 404 }));
      await act(() => queryClient.invalidateQueries({ queryKey: gameKeys.detail('g1') }));

      await waitFor(() => expect(result.current).toBeUndefined());
    });

    it('follows a change to the game', async () => {
      serveGame(() => game(true));
      const { result, queryClient } = renderActiveNavHref();
      await waitFor(() => expect(result.current).toBe('/wishlist'));

      act(() => {
        queryClient.setQueryData<UserGame>(
          gameKeys.detail('g1'),
          (g) => g && { ...g, is_wishlisted: false },
        );
      });

      await waitFor(() => expect(result.current).toBe('/games'));
    });
  });
});
