import { describe, it, expect, beforeEach, vi } from 'vitest';
import { setGameReturn, getGameReturn, navigateToGameReturn, setReturnToGame } from './game-return';

describe('game-return referrer helper', () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it('round-trips a full referrer (to, params, search, label)', () => {
    setGameReturn({
      to: '/pools/$id',
      params: { id: 'pool-1' },
      search: { q: 'rpg' },
      label: 'pool',
    });

    expect(getGameReturn()).toEqual({
      to: '/pools/$id',
      params: { id: 'pool-1' },
      search: { q: 'rpg' },
      label: 'pool',
    });
  });

  it('defaults to { to: /games, label: games } when nothing is stored', () => {
    expect(getGameReturn()).toEqual({ to: '/games', label: 'games' });
  });

  it('falls back to the default when the stored value is unparseable', () => {
    sessionStorage.setItem('game_return', 'not json{');
    expect(getGameReturn()).toEqual({ to: '/games', label: 'games' });
  });

  it('falls back to the default when the stored label is not a known key', () => {
    // A referrer stored before labels became keys held display text.
    sessionStorage.setItem('game_return', JSON.stringify({ to: '/pools', label: 'Pool' }));
    expect(getGameReturn()).toEqual({ to: '/games', label: 'games' });
  });

  it('falls back to the default when the stored value lacks required fields', () => {
    sessionStorage.setItem('game_return', JSON.stringify({ search: { q: 'x' } }));
    expect(getGameReturn()).toEqual({ to: '/games', label: 'games' });
  });

  it('navigateToGameReturn replays only the present keys', () => {
    const navigate = vi.fn();
    setGameReturn({ to: '/library-health', label: 'libraryHealth' });

    navigateToGameReturn(navigate);

    expect(navigate).toHaveBeenCalledWith({ to: '/library-health' });
  });

  it('navigateToGameReturn includes params and search when stored', () => {
    const navigate = vi.fn();
    setGameReturn({ to: '/pools/$id', params: { id: 'p1' }, search: { q: 'z' }, label: 'pool' });

    navigateToGameReturn(navigate);

    expect(navigate).toHaveBeenCalledWith({
      to: '/pools/$id',
      params: { id: 'p1' },
      search: { q: 'z' },
    });
  });

  it('navigateToGameReturn falls back to bare /games when nothing is stored', () => {
    const navigate = vi.fn();
    navigateToGameReturn(navigate);
    expect(navigate).toHaveBeenCalledWith({ to: '/games' });
  });

  describe('returning to a game (#2017)', () => {
    const library = { to: '/games', search: { status: 'completed' }, label: 'games' as const };

    it('returns to the game, then to where the game was opened from', () => {
      const navigate = vi.fn();
      setGameReturn(library);
      setReturnToGame('ug-bl4', 'Borderlands 4');

      expect(getGameReturn()).toMatchObject({
        to: '/games/$id',
        params: { id: 'ug-bl4' },
        label: 'game',
        title: 'Borderlands 4',
      });
      navigateToGameReturn(navigate);
      expect(navigate).toHaveBeenCalledWith({ to: '/games/$id', params: { id: 'ug-bl4' } });

      // Back on Borderlands 4, its back button leads to the library again.
      expect(getGameReturn('ug-bl4')).toEqual(library);
      navigateToGameReturn(navigate, 'ug-bl4');
      expect(navigate).toHaveBeenLastCalledWith({ to: '/games', search: { status: 'completed' } });
    });

    it('never offers a way back to the page itself', () => {
      // The browser's back button left the DLC without using the stored return.
      setGameReturn(library);
      setReturnToGame('ug-bl4', 'Borderlands 4');
      expect(getGameReturn('ug-bl4')).toEqual(library);
    });

    it('drops a stored game without its title', () => {
      sessionStorage.setItem(
        'game_return',
        JSON.stringify({ to: '/games/$id', params: { id: 'x' }, label: 'game' }),
      );
      expect(getGameReturn()).toEqual({ to: '/games', label: 'games' });
    });
  });
});
