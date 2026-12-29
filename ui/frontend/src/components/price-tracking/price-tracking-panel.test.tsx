import { beforeEach, describe, expect, it, vi } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { PriceTrackingPanel } from './price-tracking-panel';

const GAME = '/api/user-games/ug-1/price-tracking';

const listing = {
  id: 'l1',
  product_id: '1',
  title: 'Hades II',
  url: 'https://store.example/1',
  state: 'priced',
  price: { current: 1450, regular: 2900, currency: 'EUR' },
  discount: 50,
  on_target: true,
  checked_at: '2026-12-27T10:00:00Z',
  max_price: null,
  max_price_currency: '',
  max_price_ignored: false,
};

const steam = {
  seller: 'steam',
  seller_name: 'Steam',
  storefront: 'steam',
  outcome: 'found',
  never_asked: false,
  listings: [listing],
};
const gog = {
  seller: 'gog',
  seller_name: 'GOG',
  storefront: 'gog',
  outcome: 'not_found',
  never_asked: false,
  listings: [],
};
const steamKeys = {
  ...steam,
  seller: 'humble-bundle-steam',
  seller_name: 'Humble Bundle (Steam key)',
  listings: [{ ...listing, id: 'l3', title: 'Hades II key' }],
};

const untracked = {
  platforms: ['pc-windows'],
  platforms_chosen: false,
  storefronts: ['steam', 'gog'],
  storefronts_chosen: false,
  tracked: false,
  min_discount: 0,
  sellers: [],
};
const tracked = { ...untracked, tracked: true, min_discount: 50, sellers: [steam, gog] };

const overview = (confirmed: boolean, enabled = true) => ({
  enabled,
  storefronts: ['steam', 'gog'],
  tracks_any: true,
  defaults: {
    storefronts: ['steam', 'gog'],
    platforms: ['pc-windows'],
    min_discount: 50,
    frequency: 'daily',
    confirmed,
  },
});

const platform = (name: string, display_name: string, enabled = true) => ({
  name,
  display_name,
  enabled,
  storefronts: [],
});

/** The requests that change something, as "METHOD path body". */
let sent: string[];

/** Answers for a game whose price tracking is `game`; a change answers `after`. */
function serve(game: object, { confirmed = true, enabled = true, after = game } = {}) {
  let current = game;
  const change = async ({ request }: { request: Request }) => {
    sent.push(`${request.method} ${new URL(request.url).pathname} ${await request.text()}`.trim());
    current = after;
    return HttpResponse.json(after);
  };
  server.use(
    http.get('/api/price-tracking', () => HttpResponse.json(overview(confirmed, enabled))),
    http.get(GAME, () => HttpResponse.json(current)),
    http.post(GAME, change),
    http.patch(GAME, change),
    http.delete(GAME, change),
    http.put(`${GAME}/platforms`, change),
    http.delete(`${GAME}/platforms`, change),
    http.put(`${GAME}/storefronts`, change),
    http.delete(`${GAME}/storefronts`, change),
    http.post(`${GAME}/sellers/:seller/listings`, change),
    http.patch(`${GAME}/listings/:id`, change),
    http.delete(`${GAME}/listings/:id`, change),
    http.get('/api/settings', () => HttpResponse.json({ deal_region: 'us', date_format: 'auto' })),
    http.get('/api/platforms', () =>
      HttpResponse.json({
        platforms: [
          platform('pc-windows', 'PC (Windows)'),
          platform('nintendo-switch', 'Nintendo Switch'),
          platform('atari-st', 'Atari ST', false),
        ],
      }),
    ),
    http.get('/api/platforms/storefronts', () =>
      HttpResponse.json({
        storefronts: [
          { name: 'steam', display_name: 'Steam' },
          { name: 'gog', display_name: 'GOG' },
        ],
      }),
    ),
  );
}

const show = () => render(<PriceTrackingPanel userGameId="ug-1" title="Hades II" />);
const button = (name: string | RegExp) => screen.findByRole('button', { name });

beforeEach(() => {
  sent = [];
});

describe('PriceTrackingPanel', () => {
  it('shows nothing while price tracking is switched off', async () => {
    const asked = vi.fn();
    serve(tracked, { enabled: false });
    server.events.on('response:mocked', ({ request }) => asked(new URL(request.url).pathname));
    const { container } = show();
    await waitFor(() => expect(asked).toHaveBeenCalledWith('/api/price-tracking'));
    expect(container).toBeEmptyDOMElement();
    expect(asked).not.toHaveBeenCalledWith(GAME);
    server.events.removeAllListeners();
  });

  it('asks a first-time user only for the region and discount, then tracks', async () => {
    const user = userEvent.setup();
    serve(untracked, { confirmed: false, after: tracked });
    server.use(
      http.patch('/api/settings', async ({ request }) => {
        sent.push(`region ${await request.text()}`);
        return HttpResponse.json({ deal_region: 'dk' });
      }),
      http.put('/api/price-tracking/defaults', async ({ request }) => {
        sent.push(`defaults ${await request.text()}`);
        return HttpResponse.json(overview(true));
      }),
    );
    show();
    await user.click(await button('Track prices'));
    expect(sent).toEqual([]);

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('combobox', { name: 'Deal region' })).toHaveTextContent(
      'United States',
    );
    expect(within(dialog).queryByRole('checkbox')).not.toBeInTheDocument();
    expect(dialog).toHaveAccessibleDescription(/default platforms and storefronts .* profile/);

    await user.click(within(dialog).getByRole('combobox', { name: 'Deal region' }));
    await user.click(await screen.findByRole('option', { name: 'Denmark' }));
    const discount = within(dialog).getByRole('textbox', { name: 'Minimum discount' });
    const save = within(dialog).getByRole('button', { name: 'Save and track' });
    await user.clear(discount);
    expect(save).toBeDisabled();
    await user.type(discount, '30');
    await user.click(save);

    expect(await screen.findByRole('link', { name: /^Hades II/ })).toBeInTheDocument();
    expect(sent).toEqual([
      'region {"deal_region":"dk"}',
      'defaults {"min_discount":30,"frequency":"daily"}',
      `POST ${GAME}`,
    ]);
  });

  it('tracks at once when the defaults are confirmed', async () => {
    const user = userEvent.setup();
    serve(untracked, { after: tracked });
    show();
    await user.click(await button('Track prices'));
    expect(await screen.findByText('Not found on GOG')).toBeInTheDocument();
    expect(sent).toEqual([`POST ${GAME}`]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it("shows each storefront's products, and leaves out one that was not asked", async () => {
    serve({
      ...tracked,
      sellers: [
        {
          ...steam,
          listings: [
            listing,
            { ...listing, id: 'l2', title: 'Deluxe', state: 'gone', price: null, on_target: false },
          ],
        },
        { ...gog, outcome: '' },
      ],
      storefronts: ['steam'],
    });
    show();
    const shown = within(await screen.findByRole('region', { name: 'Steam' }));
    expect(shown.getByText('€14.50')).toBeInTheDocument();
    expect(shown.getByText('-50%')).toBeInTheDocument();
    expect(shown.getAllByText('On target')).toHaveLength(1);
    expect(shown.getByText(/^No longer sold/)).toBeInTheDocument();
    expect(screen.queryByText(/GOG/)).not.toBeInTheDocument();
  });

  it('names a key seller by its own name', async () => {
    serve({ ...tracked, sellers: [steam, steamKeys] });
    show();
    const keys = await screen.findByRole('region', { name: 'Humble Bundle (Steam key)' });
    expect(within(keys).getByText('Hades II key')).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Steam' })).toBeInTheDocument();
  });

  it('offers to search a seller the game was never looked for at', async () => {
    const user = userEvent.setup();
    const keys = { ...steamKeys, outcome: '', never_asked: true, listings: [] };
    serve({ ...tracked, sellers: [steam, keys] });
    server.use(
      http.get(`${GAME}/sellers/humble-bundle-steam/products`, () => {
        // The first look settles that it isn't there.
        const looked = { ...keys, outcome: 'not_found', never_asked: false };
        server.use(
          http.get(GAME, () => HttpResponse.json({ ...tracked, sellers: [steam, looked] })),
        );
        return HttpResponse.json({ products: [] });
      }),
    );
    show();
    expect(
      await screen.findByText('Not looked for yet on Humble Bundle (Steam key)'),
    ).toBeInTheDocument();
    await user.click(await button('Search on Humble Bundle (Steam key)'));
    expect(
      await screen.findByRole('dialog', { name: 'Find a product on Humble Bundle (Steam key)' }),
    ).toBeInTheDocument();
    expect(await screen.findByText('Not found on Humble Bundle (Steam key)')).toBeInTheDocument();
  });

  it('says so when no storefront sells for the wanted platforms', async () => {
    serve({ ...tracked, sellers: [{ ...steam, outcome: '', listings: [] }] });
    show();
    expect(await screen.findByText(/^None of your storefronts sells/)).toBeInTheDocument();
  });

  it('adds the products chosen from a search', async () => {
    const user = userEvent.setup();
    serve({ ...tracked, sellers: [{ ...steam, listings: [] }] }, { after: tracked });
    const queries: (string | null)[] = [];
    server.use(
      http.get(`${GAME}/sellers/steam/products`, ({ request }) => {
        queries.push(new URL(request.url).searchParams.get('q'));
        const product = (id: string, title: string, listed = false) => ({
          ...listing,
          id,
          title,
          listed,
          platforms: ['pc-windows'],
        });
        return HttpResponse.json({
          products: [product('1', 'Hades II'), product('2', 'Hades II Deluxe', true)],
        });
      }),
    );
    show();
    await user.click(await button('Choose a product'));
    const dialog = within(await screen.findByRole('dialog'));
    expect(await dialog.findByRole('checkbox', { name: /Deluxe/ })).toBeDisabled();

    const query = dialog.getByRole('textbox', { name: 'Search for' });
    expect(query).toHaveValue('Hades II');
    await user.clear(query);
    await user.type(query, 'hades 2{Enter}');
    await waitFor(() => expect(queries).toEqual(['Hades II', 'hades 2']));

    await user.click(await dialog.findByRole('checkbox', { name: /^Hades II(?! Deluxe)/ }));
    await user.click(dialog.getByRole('button', { name: 'Follow 1 product' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(sent).toEqual([`POST ${GAME}/sellers/steam/listings {"product_ids":["1"]}`]);
  });

  it('sets a maximum price in the currency of the price', async () => {
    const user = userEvent.setup();
    serve(tracked);
    show();
    await user.click(await button('Set a maximum price for Hades II'));
    const input = screen.getByRole('textbox', { name: 'Maximum price for Hades II in EUR' });
    await user.type(input, 'cheap{Enter}');
    expect(screen.getByText('Enter an amount, such as 9.99.')).toBeInTheDocument();
    expect(sent).toEqual([]);
    await user.clear(input);
    await user.type(input, '9,99{Enter}');
    await waitFor(() => expect(sent).toEqual([`PATCH ${GAME}/listings/l1 {"max_price":999}`]));
  });

  it('asks for a new maximum price when the old one is in another currency', async () => {
    serve({
      ...tracked,
      sellers: [
        {
          ...steam,
          listings: [
            { ...listing, max_price: 1000, max_price_currency: 'USD', max_price_ignored: true },
          ],
        },
      ],
    });
    show();
    expect(await screen.findByText(/\$10\.00 is in another currency/)).toBeInTheDocument();
  });

  it('chooses platforms for the game, and goes back to the default', async () => {
    const user = userEvent.setup();
    serve({ ...untracked, platforms_chosen: true });
    show();
    await user.click(await button('Change the platforms'));
    await user.click(await screen.findByRole('checkbox', { name: 'PC (Windows)' }));
    expect(await button('Save')).toBeDisabled();
    expect(screen.queryByRole('checkbox', { name: 'Atari ST' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: 'Nintendo Switch' }));
    await user.click(await button('Save'));
    await waitFor(() =>
      expect(sent).toEqual([`PUT ${GAME}/platforms {"platforms":["nintendo-switch"]}`]),
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

    await user.click(await button('Change the platforms'));
    await user.click(await button('Use my default'));
    await waitFor(() => expect(sent).toContain(`DELETE ${GAME}/platforms`));
  });

  /** Answers which storefronts have the game. */
  const serveOutcomes = (outcomes: Record<string, string>) =>
    server.use(
      http.get(`${GAME}/storefronts`, () =>
        HttpResponse.json({
          storefronts: Object.entries(outcomes).map(([storefront, outcome]) => ({
            storefront,
            outcome,
          })),
        }),
      ),
    );

  it('chooses a storefront outside the default that has the game', async () => {
    const user = userEvent.setup();
    serve({ ...untracked, storefronts: ['steam'] });
    serveOutcomes({ steam: 'found', gog: 'found' });
    show();
    expect(await screen.findByText('Steam')).toBeInTheDocument();
    await user.click(await button('Change the storefronts'));
    const steamBox = await screen.findByRole('checkbox', { name: 'Steam' });
    expect(steamBox).toBeChecked();
    await user.click(steamBox);
    expect(await button('Save')).toBeDisabled();
    await user.click(screen.getByRole('checkbox', { name: 'GOG' }));
    await user.click(await button('Save'));
    await waitFor(() => expect(sent).toEqual([`PUT ${GAME}/storefronts {"storefronts":["gog"]}`]));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('cannot choose a storefront without the game, and saves nothing unchanged', async () => {
    const user = userEvent.setup();
    serve(tracked);
    serveOutcomes({ steam: 'found', gog: 'not_found' });
    show();
    await user.click(await button('Change the storefronts'));
    const dialog = within(await screen.findByRole('dialog'));
    const gogBox = await dialog.findByRole('checkbox', { name: /GOG/ });
    expect(gogBox).toBeDisabled();
    expect(gogBox).not.toBeChecked();
    expect(dialog.getByText('Not found on GOG')).toBeInTheDocument();
    await user.click(dialog.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(sent).toEqual([]);
  });

  it('says what is lost before a storefront with followed products is dropped', async () => {
    const user = userEvent.setup();
    const gogToo = { ...gog, outcome: 'found', listings: [{ ...listing, id: 'l2' }] };
    serve({ ...tracked, storefronts_chosen: true, sellers: [steam, gogToo] });
    server.use(
      http.get('/api/price-tracking', () =>
        HttpResponse.json({
          ...overview(true),
          defaults: { ...overview(true).defaults, storefronts: ['steam'] },
        }),
      ),
    );
    serveOutcomes({ steam: 'found', gog: 'found' });
    show();
    await user.click(await button('Change the storefronts'));
    const dialog = within(await screen.findByRole('dialog'));
    const loss = /^You stop following the products on GOG/;
    await dialog.findByRole('checkbox', { name: 'GOG' });
    expect(dialog.queryByText(loss)).not.toBeInTheDocument();
    await user.click(dialog.getByRole('button', { name: 'Use my default' }));
    expect(dialog.getByText(loss)).toBeInTheDocument();
    expect(dialog.getByRole('checkbox', { name: 'GOG' })).not.toBeChecked();
    expect(sent).toEqual([]);
    await user.click(dialog.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(sent).toEqual([`DELETE ${GAME}/storefronts`]));
  });

  it('keeps a storefront that did not answer, and asks it again', async () => {
    const user = userEvent.setup();
    serve({ ...tracked, sellers: [steam, { ...gog, outcome: 'unanswered' }] });
    serveOutcomes({ steam: 'found', gog: 'unanswered' });
    show();
    await user.click(await button('Change the storefronts'));
    const dialog = within(await screen.findByRole('dialog'));
    expect(await dialog.findByText('GOG did not answer')).toBeInTheDocument();
    await user.click(dialog.getByRole('checkbox', { name: 'Steam' }));
    expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled();
    serveOutcomes({ steam: 'found', gog: 'found' });
    await user.click(dialog.getByRole('button', { name: 'Try again' }));
    expect(await dialog.findByRole('checkbox', { name: 'GOG' })).toBeChecked();
    await user.click(dialog.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(sent).toEqual([`PUT ${GAME}/storefronts {"storefronts":["gog"]}`]));
  });

  it('follows the game where it is found by now, with nothing else changed', async () => {
    const user = userEvent.setup();
    serve(tracked);
    serveOutcomes({ steam: 'found', gog: 'found' });
    show();
    await user.click(await button('Change the storefronts'));
    const dialog = within(await screen.findByRole('dialog'));
    expect(await dialog.findByRole('checkbox', { name: 'GOG' })).toBeChecked();
    await user.click(dialog.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(sent).toEqual([`PUT ${GAME}/storefronts {"storefronts":["steam","gog"]}`]),
    );
  });

  it('offers a search where the game was not found', async () => {
    const user = userEvent.setup();
    serve(tracked);
    server.use(http.get(`${GAME}/sellers/gog/products`, () => HttpResponse.json({ products: [] })));
    show();
    expect(await screen.findByText('Not found on GOG')).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'GOG' })).not.toBeInTheDocument();
    await user.click(await button('Search on GOG'));
    expect(
      await screen.findByRole('dialog', { name: 'Find a product on GOG' }),
    ).toBeInTheDocument();
  });

  it('stops tracking only after a confirmation', async () => {
    const user = userEvent.setup();
    serve(tracked, { after: untracked });
    show();
    await user.click(await button('Stop tracking'));
    expect(sent).toEqual([]);
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Stop tracking' }));
    expect(await button('Track prices')).toBeInTheDocument();
    expect(sent).toEqual([`DELETE ${GAME}`]);
  });

  it('checks the prices now, shows them and names a storefront that did not answer', async () => {
    const user = userEvent.setup();
    serve(tracked);
    let price = 1450;
    server.use(
      http.get(GAME, () =>
        HttpResponse.json({
          ...tracked,
          sellers: [
            {
              ...steam,
              listings: [{ ...listing, price: { ...listing.price, current: price } }],
            },
          ],
        }),
      ),
      http.post('/api/price-tracking/check', () => {
        price = 725;
        return HttpResponse.json({ job_id: 'j1' });
      }),
      http.get('/api/jobs/j1', () =>
        HttpResponse.json({
          id: 'j1',
          job_type: 'price_check',
          status: 'completed',
          is_terminal: true,
          progress: { failed: 1 },
        }),
      ),
      http.get('/api/jobs/j1/items', () =>
        HttpResponse.json({
          items: [{ id: 'i1', source_title: 'GOG', status: 'failed' }],
          total: 1,
        }),
      ),
    );
    show();
    await user.click(await button('Check now'));
    expect(await screen.findByText('€7.25')).toBeInTheDocument();
    expect(await screen.findByText(/^No answer from GOG\./)).toBeInTheDocument();
  });

  it('says why a change failed', async () => {
    const user = userEvent.setup();
    serve(untracked);
    server.use(
      http.post(GAME, () =>
        HttpResponse.json({ code: 'price_tracking_off', message: 'off' }, { status: 409 }),
      ),
    );
    show();
    await user.click(await button('Track prices'));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith('Price tracking is switched off on this server.'),
    );
  });
});
