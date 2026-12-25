import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import { configure, render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { Route as DashboardRoute } from './dashboard';

// The real router: the shared Link mock drops the search params, and where
// "Show all" leads is part of what these tests check.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));

// A shelf shows after three requests in a row, which can pass the default
// second on a busy machine.
configure({ asyncUtilTimeout: 4000 });

const API_URL = '/api';

const LIBRARY_STATUSES = [
  'not_started',
  'in_progress',
  'completed',
  'mastered',
  'dominated',
  'shelved',
  'dropped',
  'replay',
];

function userGame(id: string, title: string) {
  return {
    id,
    game: { id: 1, title },
    play_status: 'completed',
    is_loved: false,
    is_wishlisted: false,
    platforms: [],
  };
}

type Shelf = 'active' | 'almostThere' | 'complete' | 'loved';

function shelfOf(q: URLSearchParams): Shelf {
  if (q.get('is_loved') === 'true') return 'loved';
  if (q.get('achievements_missing_max') === '0') return 'complete';
  if (q.get('achievements_missing_max') === '5') return 'almostThere';
  return 'active';
}

interface SectionState {
  section: string;
  hidden: boolean;
}

const settingsBody = (sections: SectionState[]) => ({
  deal_region: 'us',
  date_format: 'auto',
  theme: 'system',
  language: 'en',
  dashboard_sections: sections,
});

const shown = (...ids: string[]) => ids.map((section) => ({ section, hidden: false }));
const hide = (...ids: string[]) => ids.map((section) => ({ section, hidden: true }));

/**
 * Serves the dashboard's requests. requests holds each shelf's query as sent,
 * patches each saved list of sections.
 */
function serveDashboard({
  sections = [],
  totals = {},
}: { sections?: SectionState[]; totals?: Partial<Record<Shelf, number>> } = {}) {
  const requests: Partial<Record<Shelf, URLSearchParams>> = {};
  const patches: SectionState[][] = [];
  server.use(
    http.get(`${API_URL}/user-games/stats`, () =>
      HttpResponse.json({
        total_games: 40,
        completion_stats: {},
        ownership_stats: {},
        platform_stats: {},
        genre_stats: { RPG: 3 },
        pile_of_shame: 0,
        completion_rate: 0,
        average_rating: null,
        total_hours_played: 0,
      }),
    ),
    http.get(`${API_URL}/settings`, () => HttpResponse.json(settingsBody(sections))),
    http.patch(`${API_URL}/settings`, async ({ request }) => {
      const body = (await request.json()) as { dashboard_sections: SectionState[] };
      patches.push(body.dashboard_sections);
      return HttpResponse.json(settingsBody(body.dashboard_sections));
    }),
    http.get(`${API_URL}/user-games`, ({ request }) => {
      const q = new URL(request.url).searchParams;
      const shelf = shelfOf(q);
      requests[shelf] = q;
      const total = totals[shelf] ?? 1;
      return HttpResponse.json({
        user_games: total > 0 ? [userGame(shelf, `Game in ${shelf}`)] : [],
        total,
        page: 1,
        per_page: 20,
        pages: 1,
      });
    }),
  );
  return { requests, patches };
}

function renderDashboard() {
  const root = createRootRoute();
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/dashboard',
        component: DashboardRoute.options.component,
      }),
      createRoute({ getParentRoute: () => root, path: '/games', component: () => 'library' }),
    ]),
    history: createMemoryHistory({ initialEntries: ['/dashboard'] }),
  });
  render(<RouterProvider router={router as never} />);
  return router;
}

const shelfHeading = (name: string) => screen.findByRole('heading', { level: 2, name });

describe('dashboard shelves', () => {
  let user: ReturnType<typeof userEvent.setup>;
  beforeEach(() => {
    user = userEvent.setup();
  });

  it.each([
    {
      title: 'Almost there',
      shelf: 'almostThere' as const,
      query: {
        achievements_missing_min: '1',
        achievements_missing_max: '5',
        sort_by: 'achievement_pct',
      },
      library: {
        achievementsMissingMin: '1',
        achievementsMissingMax: '5',
        sort: 'achievement_pct',
        order: 'desc',
      },
    },
    {
      title: '100% achievements',
      shelf: 'complete' as const,
      query: { achievements_missing_max: '0', sort_by: 'hours_played' },
      library: { achievementsMissingMax: '0', sort: 'hours_played', order: 'desc' },
    },
    {
      title: 'Loved',
      shelf: 'loved' as const,
      query: { is_loved: 'true', sort_by: 'hours_played' },
      library: { loved: 'true', sort: 'hours_played', order: 'desc' },
    },
  ])(
    '$title asks for the first 20 as the Library lists them and links to all of them',
    async ({ title, shelf, query, library }) => {
      const { requests } = serveDashboard({ totals: { [shelf]: 34 } });
      const router = renderDashboard();

      const section = (await shelfHeading(title)).closest('section')!;
      expect(within(section).getByRole('link', { name: `Game in ${shelf}` })).toBeInTheDocument();

      const { play_status: status, ...sent } = Object.fromEntries(requests[shelf]!);
      expect(status).toBeDefined();
      expect(requests[shelf]!.getAll('play_status').sort()).toEqual([...LIBRARY_STATUSES].sort());
      expect(sent).toEqual({ ...query, sort_order: 'desc', kind: 'game', per_page: '20' });

      await user.click(within(section).getByRole('link', { name: /^Show all \(34\)/ }));
      await waitFor(() => expect(router.state.location.pathname).toBe('/games'));
      expect(router.state.location.search).toEqual(library);
    },
  );

  it('shows no shelf without games', async () => {
    serveDashboard({ totals: { loved: 0 } });
    renderDashboard();

    await shelfHeading('Almost there');
    await shelfHeading('100% achievements');
    expect(screen.queryByRole('heading', { name: 'Loved' })).not.toBeInTheDocument();
  });
});

// The dashboard's sections, top to bottom. The figures have no heading.
const shownSections = () =>
  Array.from(document.querySelectorAll(':is(h2, dl):not([role=dialog] *)'), (el) =>
    el.tagName === 'H2'
      ? el.textContent
      : el.textContent?.includes('Total Games')
        ? 'Figures'
        : null,
  ).filter((name) => name !== null);

const DEFAULT_ORDER = [
  'Currently Playing',
  'Figures',
  'Progress Breakdown',
  'Almost there',
  '100% achievements',
  'Loved',
  'Top Genres',
  'Personal Stats',
];

describe('dashboard sections', () => {
  it('shows every section in the default order until the user changes it', async () => {
    serveDashboard();
    renderDashboard();
    await waitFor(() => expect(shownSections()).toEqual(DEFAULT_ORDER));
  });

  it('shows the sections in the saved order, without the hidden ones', async () => {
    const { requests } = serveDashboard({
      sections: [
        ...shown('personal_stats', 'loved', 'figures'),
        ...hide('currently_playing', 'almost_there', 'top_genres'),
        ...shown('achievements_complete', 'status_breakdown'),
      ],
    });
    renderDashboard();

    await waitFor(() =>
      expect(shownSections()).toEqual([
        'Personal Stats',
        'Loved',
        'Figures',
        '100% achievements',
        'Progress Breakdown',
      ]),
    );
    expect(Object.keys(requests).sort()).toEqual(['complete', 'loved']);
  });

  it('shows a section the saved list lacks after the one it follows by default', async () => {
    serveDashboard({
      sections: [
        ...shown('personal_stats', 'top_genres', 'almost_there', 'status_breakdown', 'figures'),
        ...shown('achievements_complete'),
        // As saved by a newer version.
        ...shown('from_the_future'),
      ],
    });
    renderDashboard();

    await waitFor(() =>
      expect(shownSections()).toEqual([
        'Currently Playing',
        'Personal Stats',
        'Top Genres',
        'Almost there',
        'Progress Breakdown',
        'Figures',
        '100% achievements',
        'Loved',
      ]),
    );
  });

  it('shows and fetches no section until it knows which ones are hidden', async () => {
    const { requests } = serveDashboard();
    const settings = heldResponse();
    let asked = false;
    server.use(
      http.get(`${API_URL}/settings`, async () => {
        asked = true;
        await settings.released;
        return HttpResponse.json(settingsBody(hide('loved', 'figures')));
      }),
    );
    renderDashboard();

    await waitFor(() => expect(asked).toBe(true));
    await new Promise((r) => setTimeout(r, 50));
    expect(shownSections()).toEqual([]);
    expect(requests).toEqual({});

    settings.release();
    await screen.findByRole('heading', { name: '100% achievements' });
    expect(shownSections()).not.toContain('Figures');
    expect(requests.loved).toBeUndefined();
  });

  it('shows the default sections when the settings cannot be loaded', async () => {
    serveDashboard();
    server.use(
      http.get(`${API_URL}/settings`, () => HttpResponse.json({ message: 'x' }, { status: 500 })),
    );
    renderDashboard();
    await waitFor(() => expect(shownSections()).toEqual(DEFAULT_ORDER));
  });

  it('says so when every section is hidden', async () => {
    serveDashboard({
      sections: hide(
        'currently_playing',
        'figures',
        'status_breakdown',
        'almost_there',
        'achievements_complete',
        'loved',
        'top_genres',
        'personal_stats',
      ),
    });
    renderDashboard();
    expect(await screen.findByText('Every section is hidden.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Customize' })).toBeEnabled();
  });
});

describe('customizing the dashboard', () => {
  let user: ReturnType<typeof userEvent.setup>;
  beforeEach(() => {
    user = userEvent.setup();
  });
  afterEach(() => vi.restoreAllMocks());

  async function openCustomize() {
    await user.click(await screen.findByRole('button', { name: 'Customize' }));
    return within(await screen.findByRole('dialog'));
  }

  it('hides a section when it is unchecked and shows it when it is checked', async () => {
    const { patches } = serveDashboard({ sections: hide('loved') });
    renderDashboard();
    const dialog = await openCustomize();
    expect(dialog.getByRole('checkbox', { name: 'Loved' })).not.toBeChecked();

    await user.click(dialog.getByRole('checkbox', { name: 'Figures' }));
    await user.click(dialog.getByRole('checkbox', { name: 'Loved' }));

    // Two quick clicks: the second save keeps the first change.
    await waitFor(() => expect(patches).toHaveLength(2));
    const hiddenIn = (list: SectionState[]) => list.filter((s) => s.hidden).map((s) => s.section);
    expect(patches[1]).toHaveLength(8);
    expect(hiddenIn(patches[0])).toEqual(['figures', 'loved']);
    expect(hiddenIn(patches[1])).toEqual(['figures']);
    await waitFor(() => expect(shownSections()).toContain('Loved'));
    expect(shownSections()).not.toContain('Figures');
  });

  it('moves a section with the keyboard', async () => {
    // jsdom has no layout: give each row its place in the list.
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: Element,
    ) {
      const row = this.closest('li');
      const i = row?.parentElement ? Array.from(row.parentElement.children).indexOf(row) : 0;
      return new DOMRect(0, i * 40, 300, 40);
    });
    const { patches } = serveDashboard();
    renderDashboard();
    const dialog = await openCustomize();

    const settle = () => new Promise((r) => setTimeout(r, 50));
    dialog.getByRole('button', { name: 'Move Figures' }).focus();
    await user.keyboard(' ');
    await settle();
    await user.keyboard('{ArrowDown}');
    await settle();
    await user.keyboard(' ');

    await waitFor(() => expect(patches).toHaveLength(1));
    expect(patches[0].map((s) => s.section).slice(0, 3)).toEqual([
      'currently_playing',
      'status_breakdown',
      'figures',
    ]);
  });

  it('resets to the default', async () => {
    const { patches } = serveDashboard({ sections: [...shown('loved'), ...hide('figures')] });
    renderDashboard();
    const dialog = await openCustomize();

    await user.click(dialog.getByRole('button', { name: 'Reset to default' }));
    await waitFor(() => expect(patches).toEqual([[]]));
    await waitFor(() => expect(shownSections()).toEqual(DEFAULT_ORDER));
    expect(dialog.getByRole('button', { name: 'Reset to default' })).toBeDisabled();
  });

  it('puts the section back when saving fails', async () => {
    serveDashboard();
    const saving = heldResponse();
    server.use(
      http.patch(`${API_URL}/settings`, async () => {
        await saving.released;
        return HttpResponse.json({ message: 'x' }, { status: 500 });
      }),
    );
    renderDashboard();
    const dialog = await openCustomize();
    const loved = dialog.getByRole('checkbox', { name: 'Loved' });

    await user.click(loved);
    await waitFor(() => expect(loved).not.toBeChecked());
    saving.release();
    await waitFor(() => expect(loved).toBeChecked());
  });
});
