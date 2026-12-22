import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { localStorageMock } from '@/test/setup';
import { IGDBMatchDialog } from './igdb-match-dialog';

const mockUseSearchIGDB = vi.fn();
vi.mock('@/hooks/use-games', () => ({
  useSearchIGDB: (...args: unknown[]) => mockUseSearchIGDB(...args),
}));

describe('IGDBMatchDialog Games · DLC · All choice (#2097)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockUseSearchIGDB.mockReturnValue({
      data: [],
      isLoading: false,
      isFetching: false,
      error: null,
    });
  });

  it('starts on the choice it is given', () => {
    render(<IGDBMatchDialog open initialShow="dlc" onClose={vi.fn()} onSelect={vi.fn()} />);

    expect(screen.getByRole('radio', { name: 'DLC' })).toBeChecked();
  });

  it("never remembers a choice made in the dialog or changes Add Game's", async () => {
    const user = userEvent.setup();
    render(<IGDBMatchDialog open initialShow="games" onClose={vi.fn()} onSelect={vi.fn()} />);

    await user.click(screen.getByRole('radio', { name: 'All' }));

    expect(screen.getByRole('radio', { name: 'All' })).toBeChecked();
    expect(localStorageMock.setItem).not.toHaveBeenCalled();
  });
});
