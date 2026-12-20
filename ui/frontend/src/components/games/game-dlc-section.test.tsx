import { describe, it, expect, vi } from 'vitest';
import { render, screen, within } from '@/test/test-utils';
import { GameDlcSection, ParentGameLink } from './game-dlc-section';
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

const info: GameDlcInfo = {
  parent: null,
  igdb_listed: true,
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
    },
    {
      igdb_id: 240693,
      title: 'The Timeloop',
      cover_art_url: null,
      release_date: null,
      game_type: 1,
      library: null,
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
    },
  ],
};

describe('GameDlcSection', () => {
  it('links a DLC in the library to its page and shows its play status', () => {
    render(<GameDlcSection info={info} />);
    const card = screen.getByRole('listitem', { name: /Live & Spooky/ });
    expect(within(card).getByRole('link', { name: /Live & Spooky/ })).toHaveAttribute(
      'href',
      '/games/ug-spooky',
    );
    expect(within(card).getByText('In Progress')).toBeInTheDocument();
  });

  it('offers to add a DLC that is not in the library', () => {
    render(<GameDlcSection info={info} />);
    const card = screen.getByRole('listitem', { name: /The Timeloop/ });
    expect(within(card).getByRole('link', { name: /add/i })).toHaveAttribute(
      'href',
      '/games/add/confirm?igdb_id=240693',
    );
  });

  it('shows a wishlisted DLC as wishlisted, not by its play status', () => {
    render(<GameDlcSection info={info} />);
    const card = screen.getByRole('listitem', { name: /Bits of Your Life/ });
    expect(within(card).getByText(/wishlist/i)).toBeInTheDocument();
    expect(within(card).queryByText('Not Started')).not.toBeInTheDocument();
  });

  it('renders nothing when the game has no DLC', () => {
    const { container } = render(
      <GameDlcSection info={{ parent: null, dlc: [], igdb_listed: true }} />,
    );
    expect(container).toBeEmptyDOMElement();
  });

  it('says the list is only the library when IGDB did not list it', () => {
    render(<GameDlcSection info={{ ...info, igdb_listed: false }} />);
    expect(screen.getByText(/only the DLC in your library/i)).toBeInTheDocument();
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
      />,
    );
    expect(screen.getByRole('link', { name: /Not for Broadcast/ })).toHaveAttribute(
      'href',
      '/games/ug-nfb',
    );
  });

  it('links a parent not in the library to adding it', () => {
    render(<ParentGameLink parent={{ igdb_id: 122133, title: null, library: null }} />);
    expect(screen.getByRole('link')).toHaveAttribute('href', '/games/add/confirm?igdb_id=122133');
  });
});
