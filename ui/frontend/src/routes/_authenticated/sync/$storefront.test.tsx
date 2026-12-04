import { describe, it, expect, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { ConnectionToggle, Route } from './$storefront';

const routeParams = vi.hoisted(() => ({ storefront: 'steam' }));

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => (options: object) => ({ ...options, useParams: () => routeParams }),
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
  useRouterState: ({ select }: { select: (s: { location: { hash: string } }) => unknown }) =>
    select({ location: { hash: '' } }),
}));

const API_URL = '/api';

describe('ConnectionToggle', () => {
  // The label is the only way to reach a store's connection card (and its
  // Disconnect), so it must be a real button a keyboard can reach and press,
  // saying whether the card is open.
  it.each([
    ['Connected', { credentialsError: false, isConfigured: true }],
    ['Not Configured', { credentialsError: false, isConfigured: false }],
    ['Credentials Error', { credentialsError: true, isConfigured: true }],
  ])('is a keyboard-operable button reading %s', async (label, props) => {
    const onToggle = vi.fn();
    const { rerender } = render(<ConnectionToggle {...props} open={false} onToggle={onToggle} />);
    const button = screen.getByRole('button', { name: label });
    expect(button).toHaveAttribute('aria-expanded', 'false');

    await userEvent.tab();
    expect(button).toHaveFocus();
    await userEvent.keyboard('{Enter}');
    expect(onToggle).toHaveBeenCalledTimes(1);

    rerender(<ConnectionToggle {...props} open onToggle={onToggle} />);
    expect(screen.getByRole('button', { name: label })).toHaveAttribute('aria-expanded', 'true');
  });
});

// The page reads the credentials error from the config alone, so its header,
// connection section and card cannot disagree when a connection query is stale
// (here it says the opposite), and it asks only its own store's connection.
describe('SyncDetailPage credentials error', () => {
  it.each([
    ['steam', 'Steam credentials are invalid or could not be decrypted'],
    ['gog', 'GOG credentials are invalid or could not be decrypted'],
  ])('shows %s flagged from its config', async (storefront, banner) => {
    routeParams.storefront = storefront;
    const connectionRequests: string[] = [];
    server.use(
      http.get(`${API_URL}/sync/config/:storefront`, ({ params }) =>
        HttpResponse.json({
          id: 'c1',
          user_id: 'u1',
          storefront: params.storefront,
          frequency: 'manual',
          last_synced_at: null,
          created_at: '2025-01-01T00:00:00Z',
          updated_at: '2025-01-01T00:00:00Z',
          is_configured: true,
          credentials_error: true,
        }),
      ),
      http.get(`${API_URL}/sync/:storefront/status`, ({ params }) =>
        HttpResponse.json({
          storefront: params.storefront,
          is_syncing: false,
          last_synced_at: null,
          active_job_id: null,
          external_game_count: 0,
        }),
      ),
      http.get(`${API_URL}/sync/:storefront/connection`, ({ params }) => {
        connectionRequests.push(String(params.storefront));
        return HttpResponse.json({ connected: true, credentials_error: false, username: 'ana' });
      }),
      http.get(`${API_URL}/platforms/storefronts/:name`, ({ params }) =>
        HttpResponse.json({ name: params.name, display_name: String(params.name), icon_url: null }),
      ),
      http.get(`${API_URL}/settings`, () => HttpResponse.json({})),
    );
    const Page = (Route as unknown as { component: React.ComponentType }).component;
    render(<Page />);

    expect(await screen.findByRole('button', { name: 'Credentials Error' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(await screen.findByText(banner)).toBeInTheDocument();
    expect(new Set(connectionRequests)).toEqual(new Set([storefront]));
  });
});
