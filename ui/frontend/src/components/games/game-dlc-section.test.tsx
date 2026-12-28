import { describe, it, expect, vi } from 'vitest';
import userEvent from '@testing-library/user-event';
import { QueryClient } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { render, screen, within } from '@/test/test-utils';
import { markLibraryChanged } from '@/hooks/stale-views';
import { AddDlcButton, GameDlcSection, ParentGameLink } from './game-dlc-section';
import { getGameReturn } from '@/lib/game-return';
import { PlayStatus } from '@/types';
import type { GameDlcInfo, UserGameId } from '@/types';

// Render router links as plain anchors with their params and search filled in.
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    Link: ({
      children,
      to,
      params,
      search,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      params?: Record<string, string>;
      search?: Record<string, string>;
      [key: string]: unknown;
    }) => {
      const path = Object.entries(params ?? {}).reduce((p, [k, v]) => p.replace(`$${k}`, v), to);
      const query = search ? `?${new URLSearchParams(search).toString()}` : '';
      return (
        <a href={path + query} {...(props as React.AnchorHTMLAttributes<HTMLAnchorElement>)}>
          {children}
        </a>
      );
    },
  };
});

const ugId = (id: string) => id as UserGameId;
const nfb = { userGameId: 'ug-nfb', title: 'Not for Broadcast' };
const spooky = { userGameId: 'ug-spooky', title: 'Live & Spooky' };

const info: GameDlcInfo = {
  parent: null,
  has_dlc: true,
  igdb_configured: true,
  dlc: [
    {
      igdb_id: 235574,
      title: 'Live & Spooky',
      cover_art_url: null,
      release_date: '2023-10-26',
      game_type: 1,
      library: {
        user_game_id: ugId('ug-spooky'),
        play_status: PlayStatus.IN_PROGRESS,
        is_wishlisted: false,
      },
      platforms: ['pc-windows', 'playstation-5'],
    },
    {
      igdb_id: 240678,
      title: 'Bits of Your Life',
      cover_art_url: null,
      release_date: null,
      game_type: 1,
      library: {
        user_game_id: ugId('ug-bits'),
        play_status: PlayStatus.NOT_STARTED,
        is_wishlisted: true,
      },
      platforms: [],
    },
  ],
};

describe('GameDlcSection', () => {
  it('shows the platforms the user has each DLC on, as library cards do', async () => {
    server.use(
      http.get('/api/platforms', () =>
        HttpResponse.json({
          platforms: [
            { name: 'pc-windows', display_name: 'PC (Windows)', icon_url: '/logos/pc.svg' },
            { name: 'playstation-5', display_name: 'PlayStation 5', icon_url: '/logos/ps5.svg' },
          ],
          total: 2,
          page: 1,
          per_page: 100,
          pages: 1,
        }),
      ),
    );
    render(<GameDlcSection info={info} from={nfb} />);

    const spooky = screen.getByRole('listitem', { name: 'Live & Spooky' });
    expect(await within(spooky).findByRole('img', { name: 'PC (Windows)' })).toBeInTheDocument();
    expect(within(spooky).getByRole('img', { name: 'PlayStation 5' })).toBeInTheDocument();
    const bits = screen.getByRole('listitem', { name: 'Bits of Your Life' });
    expect(within(bits).queryByRole('img', { name: /PC|PlayStation/ })).not.toBeInTheDocument();
    expect(within(bits).queryByText('-')).not.toBeInTheDocument();
  });

  it('links a DLC in the library to its page and shows its play status', () => {
    render(<GameDlcSection info={info} from={nfb} />);
    const card = screen.getByRole('listitem', { name: /Live & Spooky/ });
    expect(within(card).getByRole('link', { name: /Live & Spooky/ })).toHaveAttribute(
      'href',
      '/games/ug-spooky',
    );
    expect(within(card).getByText('In Progress')).toBeInTheDocument();
  });

  it('leaves a way back to the game when a DLC is opened', async () => {
    sessionStorage.clear();
    render(<GameDlcSection info={info} from={nfb} />);
    await userEvent.click(screen.getByRole('link', { name: /Live & Spooky/ }));
    expect(getGameReturn('ug-spooky')).toMatchObject({
      to: '/games/$id',
      params: { id: 'ug-nfb' },
      title: 'Not for Broadcast',
    });
  });

  it('shows a wishlisted DLC as wishlisted, not by its play status', () => {
    render(<GameDlcSection info={info} from={nfb} />);
    const card = screen.getByRole('listitem', { name: /Bits of Your Life/ });
    expect(within(card).getByText(/wishlist/i)).toBeInTheDocument();
    expect(within(card).queryByText('Not Started')).not.toBeInTheDocument();
  });

  it('renders nothing when the user added no DLC', () => {
    const { container } = render(
      <GameDlcSection
        info={{ parent: null, dlc: [], has_dlc: false, igdb_configured: true }}
        from={nfb}
      />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});

describe('AddDlcButton', () => {
  function serveIGDBDlc() {
    let calls = 0;
    server.use(
      http.get('/api/games/igdb/122133/dlc', () => {
        calls++;
        return HttpResponse.json({
          games: [
            {
              igdb_id: 235574,
              title: 'Live & Spooky',
              release_date: '2023-10-26',
              platforms: [],
              user_game_id: 'ug-spooky',
              user_game_is_wishlisted: false,
            },
            { igdb_id: 240693, title: 'The Timeloop', platforms: [] },
          ],
          total: 2,
        });
      }),
    );
    return () => calls;
  }

  it('asks IGDB only once the dialog is opened', async () => {
    const calls = serveIGDBDlc();
    render(<AddDlcButton igdbId={122133} title="Not for Broadcast" parentUserGameId="ug-nfb" />);
    expect(calls()).toBe(0);

    await userEvent.click(screen.getByRole('button', { name: 'Add DLC' }));
    await screen.findByRole('listitem', { name: /The Timeloop/ });
    expect(calls()).toBe(1);
  });

  it('links an added DLC to its page and offers to add the rest', async () => {
    serveIGDBDlc();
    render(<AddDlcButton igdbId={122133} title="Not for Broadcast" parentUserGameId="ug-nfb" />);
    await userEvent.click(screen.getByRole('button', { name: 'Add DLC' }));

    const added = await screen.findByRole('listitem', { name: /Live & Spooky/ });
    expect(within(added).getByRole('link', { name: 'In library' })).toHaveAttribute(
      'href',
      '/games/ug-spooky',
    );
    const notAdded = screen.getByRole('listitem', { name: /The Timeloop/ });
    expect(within(notAdded).getByRole('link', { name: 'Add The Timeloop' })).toHaveAttribute(
      'href',
      '/games/add/confirm?igdb_id=240693&dlc_of=ug-nfb',
    );
  });

  it('never shows the old mark of a DLC removed since it was last opened (#2211)', async () => {
    serveIGDBDlc();
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: 5 * 60 * 1000 } },
    });
    render(<AddDlcButton igdbId={122133} title="Not for Broadcast" parentUserGameId="ug-nfb" />, {
      queryClient,
    });
    await userEvent.click(screen.getByRole('button', { name: 'Add DLC' }));
    await screen.findByRole('link', { name: 'In library' });
    await userEvent.keyboard('{Escape}');

    let answer = () => {};
    const answered = new Promise<void>((resolve) => (answer = resolve));
    server.use(
      http.get('/api/games/igdb/122133/dlc', async () => {
        await answered;
        return HttpResponse.json({
          games: [{ igdb_id: 235574, title: 'Live & Spooky', platforms: [] }],
          total: 1,
        });
      }),
    );
    markLibraryChanged(queryClient);
    await userEvent.click(screen.getByRole('button', { name: 'Add DLC' }));

    expect(screen.getByText(/looking up/i)).toBeInTheDocument();
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument();

    answer();
    expect(await screen.findByRole('link', { name: 'Add Live & Spooky' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'In library' })).not.toBeInTheDocument();
  });

  it('says so when IGDB lists no DLC', async () => {
    server.use(
      http.get('/api/games/igdb/122133/dlc', () => HttpResponse.json({ games: [], total: 0 })),
    );
    render(<AddDlcButton igdbId={122133} title="Not for Broadcast" parentUserGameId="ug-nfb" />);
    await userEvent.click(screen.getByRole('button', { name: 'Add DLC' }));
    expect(await screen.findByText(/no DLC or expansions/i)).toBeInTheDocument();
  });
});

describe('ParentGameLink', () => {
  it('links to the parent in the library', () => {
    render(
      <ParentGameLink
        parent={{
          igdb_id: 122133,
          title: 'Not for Broadcast',
          library: {
            user_game_id: ugId('ug-nfb'),
            play_status: PlayStatus.COMPLETED,
            is_wishlisted: false,
          },
        }}
        canAdd={false}
        from={spooky}
      />,
    );
    expect(screen.getByRole('link', { name: /Not for Broadcast/ })).toHaveAttribute(
      'href',
      '/games/ug-nfb',
    );
  });

  it('leaves a way back to the DLC when its game is opened', async () => {
    sessionStorage.clear();
    render(
      <ParentGameLink
        parent={{
          igdb_id: 122133,
          title: 'Not for Broadcast',
          library: {
            user_game_id: ugId('ug-nfb'),
            play_status: PlayStatus.COMPLETED,
            is_wishlisted: false,
          },
        }}
        canAdd={false}
        from={spooky}
      />,
    );
    await userEvent.click(screen.getByRole('link', { name: /Not for Broadcast/ }));
    expect(getGameReturn('ug-nfb')).toMatchObject({
      params: { id: 'ug-spooky' },
      title: 'Live & Spooky',
    });
  });

  it('links a parent not in the library to adding it', () => {
    render(
      <ParentGameLink
        parent={{ igdb_id: 122133, title: null, library: null }}
        canAdd={true}
        from={spooky}
      />,
    );
    expect(screen.getByRole('link')).toHaveAttribute('href', '/games/add/confirm?igdb_id=122133');
  });

  it('names a parent not in the library without a link when it cannot be added', () => {
    render(
      <ParentGameLink
        parent={{ igdb_id: 122133, title: 'Not for Broadcast', library: null }}
        canAdd={false}
        from={spooky}
      />,
    );
    expect(screen.getByText('Not for Broadcast')).toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});
