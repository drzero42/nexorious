import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { configure, screen, waitFor, within } from '@/test/test-utils';
import { API, renderApp, serve, userGame } from '@/test/collection-app';

// The real app: which item is highlighted on a game's pages is what these tests check.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));
vi.mock('@/providers', () => {
  const Children = ({ children }: { children: ReactNode }) => <>{children}</>;
  return {
    useAuth: () => ({
      user: { username: 'abo', isAdmin: false },
      isAuthenticated: true,
      isLoading: false,
    }),
    // The test's own query client is around the router.
    QueryProvider: Children,
    AuthProvider: Children,
  };
});

configure({ asyncUtilTimeout: 4000 });

beforeEach(() => {
  sessionStorage.clear();
  vi.mocked(window.matchMedia).mockImplementation(
    (query: string) =>
      ({
        matches: false,
        media: query,
        addEventListener() {},
        removeEventListener() {},
        addListener() {},
        removeListener() {},
      }) as never,
  );
});

/** The items marked as the current page, in the sidebar or the open drawer. */
function current(menu: HTMLElement) {
  return within(menu)
    .queryAllByRole('link', { current: 'page' })
    .map((link) => link.textContent);
}

const sidebar = () => screen.getByRole('complementary');

async function openMobileMenu() {
  // jsdom ignores CSS, so the icon rail's button for the same drawer is there too.
  const buttons = await screen.findAllByRole('button', { name: /open menu/i });
  await userEvent.click(buttons[buttons.length - 1]);
  return screen.findByRole('dialog');
}

describe('the highlighted menu item on a game page', () => {
  it.each(['/games/g1', '/games/g1/edit'])(
    'is Wishlist for a wishlisted game on %s',
    async (at) => {
      serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
      renderApp(at);

      await waitFor(() => expect(current(sidebar())).toEqual(['Wishlist']));
      expect(current(await openMobileMenu())).toEqual(['Wishlist']);
    },
  );

  it('is Library for any other game', async () => {
    serve([userGame('g1', 'Hades')]);
    renderApp('/games/g1');

    await waitFor(() => expect(current(sidebar())).toEqual(['Library']));
    expect(current(await openMobileMenu())).toEqual(['Library']);
  });

  it('is the only thing on the page marked as current', async () => {
    serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
    renderApp('/games/g1');

    await waitFor(() => expect(current(document.body)).toEqual(['Wishlist']));
  });

  // Mounting something that asks for a failed game loads it again, and the page
  // goes back to its skeleton.
  it('is none for a game that fails to load, and opening the menu does not load it again', async () => {
    serve([]);
    let requests = 0;
    server.use(
      http.get(`${API}/user-games/g1`, () => {
        requests++;
        return HttpResponse.json({ message: 'not found' }, { status: 404 });
      }),
    );
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Game not found' });
    const before = requests;

    expect(current(sidebar())).toEqual([]);
    expect(current(await openMobileMenu())).toEqual([]);
    expect(requests).toBe(before);
  });
});
