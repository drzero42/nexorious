import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { IGDBGameCandidate } from '@/types';
import { IGDBSearch } from './igdb-search';

const mockUseSearchIGDB = vi.fn();
vi.mock('@/hooks/use-games', () => ({
  useSearchIGDB: (...args: unknown[]) => mockUseSearchIGDB(...args),
}));

function candidate(overrides: Partial<IGDBGameCandidate> = {}): IGDBGameCandidate {
  return {
    igdb_id: 90101 as IGDBGameCandidate['igdb_id'],
    title: 'Owned Game',
    platforms: [],
    ...overrides,
  };
}

function mockResults(results: IGDBGameCandidate[]) {
  mockUseSearchIGDB.mockReturnValue({
    data: results,
    isLoading: false,
    isFetching: false,
    error: null,
  });
}

describe('IGDBSearch library status (#856)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('marks a regular library entry with "In library" and "Click to view"', () => {
    mockResults([candidate({ user_game_id: 'ug-1', user_game_is_wishlisted: false })]);
    render(<IGDBSearch onSelect={vi.fn()} showLibraryStatus />);

    expect(screen.getByText('In library')).toBeInTheDocument();
    expect(screen.getByText(/click to view/i)).toBeInTheDocument();
  });

  it('marks a wishlisted entry with "In wishlist" and "Click to view"', () => {
    mockResults([candidate({ user_game_id: 'ug-1', user_game_is_wishlisted: true })]);
    render(<IGDBSearch onSelect={vi.fn()} showLibraryStatus />);

    expect(screen.getByText('In wishlist')).toBeInTheDocument();
    expect(screen.getByText(/click to view/i)).toBeInTheDocument();
    expect(screen.queryByText('In library')).not.toBeInTheDocument();
  });

  it('does not mark library results when showLibraryStatus is not set', () => {
    mockResults([candidate({ user_game_id: 'ug-1' })]);
    render(<IGDBSearch onSelect={vi.fn()} />);

    expect(screen.queryByText('In library')).not.toBeInTheDocument();
    expect(screen.queryByText('In wishlist')).not.toBeInTheDocument();
  });

  it('does not mark a result that is not in the library', () => {
    mockResults([candidate({ user_game_id: undefined })]);
    render(<IGDBSearch onSelect={vi.fn()} showLibraryStatus />);

    expect(screen.queryByText('In library')).not.toBeInTheDocument();
    expect(screen.queryByText('In wishlist')).not.toBeInTheDocument();
  });
});

describe('IGDBSearch Games · DLC · All choice (#2097)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  function lastShow(): unknown {
    const calls = mockUseSearchIGDB.mock.calls;
    return (calls[calls.length - 1][1] as { show?: string }).show;
  }

  it('starts on the choice it is given and searches with it', () => {
    mockResults([candidate()]);
    render(<IGDBSearch onSelect={vi.fn()} initialShow="dlc" />);

    expect(screen.getByRole('radio', { name: 'DLC' })).toBeChecked();
    expect(lastShow()).toBe('dlc');
  });

  it('re-runs the search with the new choice and reports it', async () => {
    const user = userEvent.setup();
    const onShowChange = vi.fn();
    mockResults([candidate()]);
    render(<IGDBSearch onSelect={vi.fn()} initialShow="games" onShowChange={onShowChange} />);

    expect(screen.getByRole('radio', { name: 'Games' })).toBeChecked();
    await user.click(screen.getByRole('radio', { name: 'All' }));

    expect(screen.getByRole('radio', { name: 'All' })).toBeChecked();
    expect(lastShow()).toBe('all');
    expect(onShowChange).toHaveBeenCalledWith('all');
  });

  it('offers to show all results when a filtered search finds nothing', async () => {
    const user = userEvent.setup();
    const onShowChange = vi.fn();
    mockResults([]);
    render(
      <IGDBSearch
        onSelect={vi.fn()}
        initialQuery="Halo"
        initialShow="games"
        onShowChange={onShowChange}
      />,
    );

    await user.click(await screen.findByRole('button', { name: 'Show all results' }));

    expect(screen.getByRole('radio', { name: 'All' })).toBeChecked();
    expect(lastShow()).toBe('all');
    expect(onShowChange).toHaveBeenCalledWith('all');
  });

  it('does not offer to show all results when All found nothing', async () => {
    mockResults([]);
    render(<IGDBSearch onSelect={vi.fn()} initialQuery="Halo" initialShow="all" />);

    expect(await screen.findByText(/No games found/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show all results' })).not.toBeInTheDocument();
  });
});
