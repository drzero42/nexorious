import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { useRouterState } from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import type { Platform } from '@/types/platform';
import { PlatformsSection } from './platforms-section';

const API = '/api';

let platforms: Platform[];
let saved: Record<string, boolean>[];

function platform(
  name: string,
  display_name: string,
  group: Platform['group'],
  state: Partial<Platform> = {},
): Platform {
  return { name, display_name, group, enabled: true, locked: false, ...state };
}

beforeEach(() => {
  saved = [];
  platforms = [
    platform('nintendo-64', 'Nintendo 64', 'nintendo', { enabled: false }),
    platform('nintendo-game-boy', 'Game Boy', 'nintendo', { locked: true }),
    platform('nintendo-switch', 'Nintendo Switch', 'nintendo'),
    platform('playstation-5', 'PlayStation 5', 'playstation'),
    platform('meta-quest', 'Meta Quest', 'vr', { locked: true }),
  ];
  server.use(
    http.get(`${API}/platforms`, () => HttpResponse.json({ platforms })),
    http.patch(`${API}/platforms/choices`, async ({ request }) => {
      const { platforms: choices } = (await request.json()) as {
        platforms: Record<string, boolean>;
      };
      saved.push(choices);
      platforms = platforms.map((p) =>
        p.name in choices ? { ...p, enabled: choices[p.name] } : p,
      );
      return HttpResponse.json({ platforms });
    }),
  );
});

const groupBox = (name: string) => screen.findByRole('checkbox', { name: `All of ${name}` });
const groupRow = (name: string) => screen.getByRole('button', { name: new RegExp(`^${name}`) });

describe('PlatformsSection', () => {
  it('lists the groups that have platforms, folded, with how many are on', async () => {
    render(<PlatformsSection />);
    await groupBox('PlayStation');

    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual([
      'PlayStation1 of 1',
      'Nintendo2 of 3',
      'VR1 of 1',
    ]);
    expect(await groupBox('Nintendo')).toBePartiallyChecked();
    expect(screen.queryByText('Nintendo 64')).not.toBeInTheDocument();
  });

  it('saves a platform at once', async () => {
    const user = userEvent.setup();
    render(<PlatformsSection />);
    await groupBox('Nintendo');
    await user.click(groupRow('Nintendo'));

    await user.click(screen.getByRole('checkbox', { name: 'Nintendo 64' }));

    await waitFor(() => expect(saved).toEqual([{ 'nintendo-64': true }]));
    expect(screen.getByRole('checkbox', { name: 'Nintendo 64' })).toBeChecked();
    expect(await groupBox('Nintendo')).toBeChecked();
  });

  it('locks a platform with games on it', async () => {
    const user = userEvent.setup();
    render(<PlatformsSection />);
    await groupBox('Nintendo');
    await user.click(groupRow('Nintendo'));

    const locked = screen.getByRole('checkbox', { name: 'Game Boy' });
    expect(locked).toBeChecked();
    expect(locked).toBeDisabled();
    expect(locked).toHaveAccessibleDescription('You have games on this');
    // Nothing in this group can be changed.
    expect(await groupBox('VR')).toBeDisabled();
  });

  it('changes a whole group but its locked platforms, saving only what changes', async () => {
    const user = userEvent.setup();
    render(<PlatformsSection />);
    const nintendo = await groupBox('Nintendo');

    await user.click(nintendo);
    await waitFor(() => expect(saved).toEqual([{ 'nintendo-64': true }]));
    expect(nintendo).toBeChecked();

    await user.click(nintendo);
    await waitFor(() =>
      expect(saved[1]).toEqual({ 'nintendo-64': false, 'nintendo-switch': false }),
    );
    expect(nintendo).toBePartiallyChecked();
    expect(within(groupRow('Nintendo')).getByText('1 of 3')).toBeInTheDocument();
  });

  it('keeps every one of several quick changes', async () => {
    const user = userEvent.setup();
    render(<PlatformsSection />);
    await groupBox('Nintendo');
    await user.click(groupRow('Nintendo'));

    await user.click(screen.getByRole('checkbox', { name: 'Nintendo 64' }));
    await user.click(screen.getByRole('checkbox', { name: 'Nintendo Switch' }));

    await waitFor(() => expect(saved).toHaveLength(2));
    expect(screen.getByRole('checkbox', { name: 'Nintendo 64' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Nintendo Switch' })).not.toBeChecked();
  });

  it('puts a platform back when saving fails', async () => {
    const user = userEvent.setup();
    server.use(
      http.patch(`${API}/platforms/choices`, () => HttpResponse.json({}, { status: 500 })),
    );
    render(<PlatformsSection />);
    const box = await groupBox('PlayStation');

    await user.click(box);
    await waitFor(() => expect(box).toBeChecked());
  });

  it('scrolls to itself once loaded when the page was opened at it', async () => {
    const scroll = vi.spyOn(Element.prototype, 'scrollIntoView');
    vi.mocked(useRouterState).mockImplementation(((opts: { select: (s: unknown) => unknown }) =>
      opts.select({ location: { hash: 'platforms' } })) as never);
    render(<PlatformsSection />);
    await groupBox('Nintendo');
    expect((scroll.mock.contexts[0] as Element).id).toBe('platforms');
  });
});
