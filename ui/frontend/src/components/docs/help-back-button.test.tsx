import { describe, it, expect } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from '@tanstack/react-router';
import { HelpBackButton } from './help-back-button';

function renderAt(initialEntries: string[]) {
  const rootRoute = createRootRoute({ component: Outlet });
  const gamesRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/games',
    component: () => <h1>Games</h1>,
  });
  const helpRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: '/help/$slug',
    component: function Help() {
      const { slug } = helpRoute.useParams();
      return (
        <>
          <h1>Help {slug}</h1>
          <HelpBackButton />
        </>
      );
    },
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([gamesRoute, helpRoute]),
    history: createMemoryHistory({ initialEntries }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe('HelpBackButton', () => {
  it('goes back to the page the help page was opened from', async () => {
    const user = userEvent.setup();
    const router = renderAt(['/games']);
    await screen.findByRole('heading', { name: 'Games' });
    await act(() => router.navigate({ to: '/help/$slug', params: { slug: 'changelog' } }));
    await screen.findByRole('heading', { name: 'Help changelog' });

    await user.click(screen.getByRole('button', { name: /back/i }));

    expect(await screen.findByRole('heading', { name: 'Games' })).toBeInTheDocument();
  });

  it('goes to the user guide when the help page was opened directly', async () => {
    const user = userEvent.setup();
    const router = renderAt(['/help/changelog']);
    await screen.findByRole('heading', { name: 'Help changelog' });

    await user.click(screen.getByRole('button', { name: /back/i }));

    expect(await screen.findByRole('heading', { name: 'Help user-guide' })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe('/help/user-guide');
  });
});
