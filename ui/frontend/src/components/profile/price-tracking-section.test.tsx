import { describe, expect, it, vi } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { PriceTrackingSwitch } from '@/components/price-tracking/price-tracking-switch';
import { NotificationsSection } from '@/components/notifications/notifications-section';
import { PriceTrackingSection } from './price-tracking-section';

const overview = (enabled: boolean, confirmed = true) => ({
  enabled,
  humble_bundle: false,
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

const serve = (enabled: boolean) =>
  server.use(http.get('/api/price-tracking', () => HttpResponse.json(overview(enabled))));

describe('PriceTrackingSection', () => {
  it('saves what changed and the frequency, but not without a platform', async () => {
    const user = userEvent.setup();
    const saved = vi.fn();
    serve(true);
    server.use(
      http.get('/api/platforms', () =>
        HttpResponse.json({
          platforms: [
            { name: 'mac', display_name: 'Mac', storefronts: [] },
            { name: 'pc-windows', display_name: 'PC (Windows)', storefronts: [] },
          ],
        }),
      ),
      http.put('/api/price-tracking/defaults', async ({ request }) => {
        saved(await request.json());
        return HttpResponse.json(overview(true));
      }),
    );
    render(<PriceTrackingSection />);

    await user.click(await screen.findByRole('checkbox', { name: 'PC (Windows)' }));
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.click(screen.getByRole('checkbox', { name: 'Mac' }));
    await user.click(screen.getByRole('combobox', { name: 'Check prices' }));
    await user.click(await screen.findByRole('option', { name: 'Weekly' }));
    await user.click(screen.getByRole('button', { name: 'Save' }));

    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    // The storefronts are as they were, which doesn't choose them.
    expect(saved).toHaveBeenCalledWith({
      platforms: ['mac'],
      min_discount: 50,
      frequency: 'weekly',
    });
  });
});

describe('PriceTrackingSection, before the user has confirmed anything', () => {
  it('asks for the deal region before the first defaults are saved', async () => {
    const user = userEvent.setup();
    let confirmed = false;
    const saved = vi.fn();
    server.use(
      http.get('/api/settings', () =>
        HttpResponse.json({ deal_region: 'us', date_format: 'auto' }),
      ),
      http.get('/api/price-tracking', () => HttpResponse.json(overview(true, confirmed))),
      http.put('/api/price-tracking/defaults', async ({ request }) => {
        saved(await request.json());
        confirmed = true;
        return HttpResponse.json(overview(true, true));
      }),
    );
    render(<PriceTrackingSection />);

    await user.click(await screen.findByRole('button', { name: 'Set up price tracking' }));
    expect(screen.queryByRole('combobox', { name: 'Check prices' })).not.toBeInTheDocument();
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('combobox', { name: 'Deal region' })).toBeInTheDocument();
    expect(within(dialog).getByRole('group', { name: 'Platforms I want games on' })).toBeVisible();
    expect(within(dialog).getByRole('textbox', { name: 'Minimum discount' })).toHaveValue('50');
    // Off and on again is no change.
    await user.click(within(dialog).getByRole('checkbox', { name: 'steam' }));
    await user.click(within(dialog).getByRole('checkbox', { name: 'steam' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));

    expect(await screen.findByRole('combobox', { name: 'Check prices' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(saved).toHaveBeenCalledWith({ min_discount: 50, frequency: 'daily' });
  });
});

describe('the server-wide switch', () => {
  it('hides the profile card and the Wishlist notifications once switched off', async () => {
    const user = userEvent.setup();
    serve(true);
    const eventType = (type: string, category_id: string) => ({
      type,
      category_id,
      label: type,
      category: category_id,
    });
    server.use(
      http.put('/api/admin/price-tracking', async ({ request }) => {
        const { enabled } = (await request.json()) as { enabled: boolean };
        return HttpResponse.json(overview(enabled));
      }),
      http.get('/api/notifications/event-types', () =>
        HttpResponse.json([
          eventType('wishlist.target_met', 'wishlist'),
          eventType('sync.completed', 'sync'),
        ]),
      ),
      http.get('/api/notifications/subscriptions', () => HttpResponse.json({ event_types: [] })),
      http.get('/api/notifications/channels', () => HttpResponse.json([])),
      http.get('/api/notifications/push/channels', () => HttpResponse.json([])),
    );
    render(
      <>
        <PriceTrackingSwitch />
        <PriceTrackingSection />
        <NotificationsSection />
      </>,
    );
    expect(await screen.findByRole('combobox', { name: 'Check prices' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Check now' })).not.toBeInTheDocument();
    expect(await screen.findByRole('heading', { name: 'Wishlist' })).toBeInTheDocument();

    const control = screen.getByRole('switch', { name: 'Track prices on this server' });
    expect(control).toBeChecked();
    await user.click(control);

    await waitFor(() =>
      expect(screen.queryByRole('combobox', { name: 'Check prices' })).not.toBeInTheDocument(),
    );
    expect(control).not.toBeChecked();
    expect(screen.queryByRole('heading', { name: 'Wishlist' })).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Sync' })).toBeInTheDocument();
  });

  it('switches Humble Bundle on, which starts off', async () => {
    const user = userEvent.setup();
    serve(true);
    const sent = vi.fn();
    server.use(
      http.put('/api/admin/price-tracking', async ({ request }) => {
        sent(await request.json());
        return HttpResponse.json({ ...overview(true), humble_bundle: true });
      }),
    );
    render(<PriceTrackingSwitch />);
    const control = await screen.findByRole('switch', { name: 'Ask Humble Bundle for prices' });
    await waitFor(() => expect(control).toBeEnabled());
    expect(control).not.toBeChecked();
    await user.click(control);
    await waitFor(() => expect(control).toBeChecked());
    expect(sent).toHaveBeenCalledWith({ humble_bundle: true });
  });
});
