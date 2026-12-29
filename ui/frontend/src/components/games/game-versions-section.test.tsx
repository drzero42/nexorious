import { describe, it, expect, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { render, screen, within } from '@/test/test-utils';
import { GameVersionsSection, RemakeOfLink } from './game-versions-section';
import { PlayStatus } from '@/types';
import type { GameVersionEntry, GameVersionsInfo, UserGameId } from '@/types';

// Render router links as plain anchors with their params filled in.
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    Link: ({
      children,
      to,
      params,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      params?: Record<string, string>;
      [key: string]: unknown;
    }) => {
      const path = Object.entries(params ?? {}).reduce((p, [k, v]) => p.replace(`$${k}`, v), to);
      return (
        <a href={path} {...(props as React.AnchorHTMLAttributes<HTMLAnchorElement>)}>
          {children}
        </a>
      );
    },
  };
});

const batman = { userGameId: 'ug-batman', title: 'Batman: Arkham Asylum' };

function entry(id: string, title: string, extra: Partial<GameVersionEntry> = {}): GameVersionEntry {
  return {
    user_game_id: id as UserGameId,
    igdb_id: 1,
    title,
    cover_art_url: null,
    release_date: null,
    game_type: 0,
    play_status: PlayStatus.NOT_STARTED,
    platforms: [],
    ...extra,
  };
}

const none: GameVersionsInfo = { other_versions: [], remakes: [], remake_of: null };

describe('GameVersionsSection', () => {
  it("lists the user's other versions with where they have them and their status", async () => {
    server.use(
      http.get('/api/platforms', () =>
        HttpResponse.json({
          platforms: [{ name: 'playstation-3', display_name: 'PlayStation 3' }],
          total: 1,
          page: 1,
          per_page: 100,
          pages: 1,
        }),
      ),
      http.get('/api/platforms/storefronts', () =>
        HttpResponse.json({
          storefronts: [{ name: 'playstation-store', display_name: 'PlayStation Store' }],
          total: 1,
          page: 1,
          per_page: 100,
          pages: 1,
        }),
      ),
    );
    const info: GameVersionsInfo = {
      ...none,
      other_versions: [
        entry('ug-goty', 'Batman: Arkham Asylum GOTY', {
          platforms: [{ platform: 'playstation-3', storefront: 'playstation-store' }],
        }),
      ],
    };
    render(<GameVersionsSection info={info} from={batman} />);

    const section = screen.getByRole('region', { name: 'Other versions you own' });
    const goty = within(section).getByRole('listitem', { name: 'Batman: Arkham Asylum GOTY' });
    expect(within(goty).getByRole('link', { name: /Batman: Arkham Asylum GOTY/ })).toHaveAttribute(
      'href',
      '/games/ug-goty',
    );
    expect(within(goty).getByText('Not Started')).toBeInTheDocument();
    expect(await within(goty).findByText('PlayStation 3 / PlayStation Store')).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Remakes & remasters' })).not.toBeInTheDocument();
  });

  it('lists remakes and remasters apart from the versions', () => {
    const info: GameVersionsInfo = {
      ...none,
      remakes: [entry('ug-return', 'Return to Arkham', { game_type: 9 })],
    };
    render(<GameVersionsSection info={info} from={batman} />);

    const section = screen.getByRole('region', { name: 'Remakes & remasters' });
    expect(within(section).getByRole('link', { name: /Return to Arkham/ })).toHaveAttribute(
      'href',
      '/games/ug-return',
    );
    expect(
      screen.queryByRole('region', { name: 'Other versions you own' }),
    ).not.toBeInTheDocument();
  });

  it('renders nothing without other versions or remakes', () => {
    const { container } = render(<GameVersionsSection info={none} from={batman} />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe('RemakeOfLink', () => {
  const ret = { userGameId: 'ug-return', title: 'Return to Arkham' };

  it("links a remaster to the user's versions of its original", () => {
    render(
      <RemakeOfLink
        remakeOf={{
          game_type: 9,
          versions: [
            entry('ug-batman', 'Batman: Arkham Asylum'),
            entry('ug-goty', 'Batman: Arkham Asylum GOTY'),
          ],
          title: null,
          igdb_slug: null,
        }}
        from={ret}
      />,
    );
    expect(screen.getByText(/Remaster of/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Batman: Arkham Asylum' })).toHaveAttribute(
      'href',
      '/games/ug-batman',
    );
    expect(screen.getByRole('link', { name: 'Batman: Arkham Asylum GOTY' })).toHaveAttribute(
      'href',
      '/games/ug-goty',
    );
  });

  it('links a remake of a game the user does not own to its IGDB page', () => {
    render(
      <RemakeOfLink
        remakeOf={{
          game_type: 8,
          versions: [],
          title: 'Final Fantasy VII',
          igdb_slug: 'final-fantasy-vii--12',
        }}
        from={ret}
      />,
    );
    expect(screen.getByText(/Remake of/)).toBeInTheDocument();
    const link = screen.getByRole('link', { name: /Final Fantasy VII/ });
    expect(link).toHaveAttribute('href', 'https://www.igdb.com/games/final-fantasy-vii--12');
    expect(link).toHaveAttribute('target', '_blank');
  });

  it('names the original without a link when it has no IGDB page stored', () => {
    render(
      <RemakeOfLink
        remakeOf={{ game_type: 8, versions: [], title: 'Final Fantasy VII', igdb_slug: null }}
        from={ret}
      />,
    );
    expect(screen.getByText('Final Fantasy VII')).toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it('renders nothing when nothing names the original', () => {
    const { container } = render(
      <RemakeOfLink
        remakeOf={{ game_type: 8, versions: [], title: null, igdb_slug: null }}
        from={ret}
      />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});
