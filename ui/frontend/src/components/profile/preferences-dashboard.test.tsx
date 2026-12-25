import { describe, it, expect, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { render, screen, waitFor } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { PreferencesSection } from './preferences-section';

const API_URL = '/api';

const settings = (hidden: string[]) => ({
  deal_region: 'us',
  date_format: 'auto',
  theme: 'system',
  language: 'en',
  hidden_dashboard_sections: hidden,
});

/** Serves the settings; patches holds each PATCH body, in order. */
function serveSettings(hidden: string[]) {
  const patches: unknown[] = [];
  server.use(
    http.get(`${API_URL}/settings`, () => HttpResponse.json(settings(hidden))),
    http.patch(`${API_URL}/settings`, async ({ request }) => {
      const body = (await request.json()) as { hidden_dashboard_sections: string[] };
      patches.push(body);
      return HttpResponse.json(settings(body.hidden_dashboard_sections));
    }),
  );
  return patches;
}

const shelf = (name: string) => screen.getByRole('checkbox', { name });
const loaded = () => waitFor(() => expect(shelf('Loved')).toBeEnabled());

describe('PreferencesSection dashboard shelves', () => {
  let user: ReturnType<typeof userEvent.setup>;
  beforeEach(() => {
    user = userEvent.setup();
  });

  it('checks the shelves that are shown', async () => {
    serveSettings(['loved']);
    render(<PreferencesSection />);
    await loaded();

    expect(shelf('Almost there')).toBeChecked();
    expect(shelf('100% achievements')).toBeChecked();
    expect(shelf('Loved')).not.toBeChecked();
  });

  it('hides a shelf when it is unchecked and shows it when it is checked', async () => {
    const patches = serveSettings(['loved']);
    render(<PreferencesSection />);
    await loaded();

    await user.click(shelf('Almost there'));
    await waitFor(() =>
      expect(patches).toEqual([{ hidden_dashboard_sections: ['almost_there', 'loved'] }]),
    );
    await waitFor(() => expect(shelf('Almost there')).not.toBeChecked());

    await user.click(shelf('Loved'));
    await waitFor(() =>
      expect(patches[1]).toEqual({ hidden_dashboard_sections: ['almost_there'] }),
    );
  });

  it('keeps both changes when a second box is clicked before the first is saved', async () => {
    const patches = serveSettings([]);
    const saving = heldResponse();
    server.use(
      http.patch(`${API_URL}/settings`, async ({ request }) => {
        const body = (await request.json()) as { hidden_dashboard_sections: string[] };
        patches.push(body);
        await saving.released;
        return HttpResponse.json(settings(body.hidden_dashboard_sections));
      }),
    );
    render(<PreferencesSection />);
    await loaded();

    await user.click(shelf('Almost there'));
    await user.click(shelf('Loved'));
    saving.release();

    await waitFor(() =>
      expect(patches.at(-1)).toEqual({ hidden_dashboard_sections: ['almost_there', 'loved'] }),
    );
    await waitFor(() => expect(shelf('Loved')).not.toBeChecked());
    expect(shelf('Almost there')).not.toBeChecked();
  });

  it('puts the box back when saving fails', async () => {
    serveSettings([]);
    const saving = heldResponse();
    server.use(
      http.patch(`${API_URL}/settings`, async () => {
        await saving.released;
        return HttpResponse.json({ message: 'x' }, { status: 500 });
      }),
    );
    render(<PreferencesSection />);
    await loaded();

    await user.click(shelf('Loved'));
    await waitFor(() => expect(shelf('Loved')).not.toBeChecked());
    saving.release();
    await waitFor(() => expect(shelf('Loved')).toBeChecked());
  });
});
