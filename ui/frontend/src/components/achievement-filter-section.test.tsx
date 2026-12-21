import { describe, it, expect } from 'vitest';
import { useState } from 'react';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { AchievementFilterSection } from './achievement-filter-section';
import type { AchievementFacets } from '@/lib/achievements';

// Holds the section's value like its parents do, and shows it for the test.
function Harness({ initial = {} }: { initial?: AchievementFacets }) {
  const [value, setValue] = useState<AchievementFacets>(initial);
  return (
    <>
      <AchievementFilterSection idPrefix="t" value={value} onChange={setValue} />
      <output data-testid="value">{JSON.stringify(value)}</output>
    </>
  );
}

const value = () =>
  JSON.parse(screen.getByTestId('value').textContent ?? '{}') as AchievementFacets;

describe('AchievementFilterSection', () => {
  it('a preset fills the inputs, replacing what was there', async () => {
    const user = userEvent.setup();
    render(<Harness initial={{ achievement_pct_min: 20 }} />);

    await user.click(screen.getByRole('button', { name: 'Almost there' }));

    expect(value()).toEqual({ achievements_missing_min: 1, achievements_missing_max: 5 });
    expect(screen.getByLabelText('Missing, at least')).toHaveValue(1);
    expect(screen.getByLabelText('Missing, at most')).toHaveValue(5);
    expect(screen.getByLabelText('Unlocked %, at least')).toHaveValue(null);
    expect(screen.getByRole('button', { name: 'Almost there' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(screen.getByRole('button', { name: '100%' })).toHaveAttribute('aria-pressed', 'false');
  });

  it('each preset sets its facets', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    await user.click(screen.getByRole('button', { name: '100%' }));
    expect(value()).toEqual({ achievements_missing_max: 0 });
    await user.click(screen.getByRole('button', { name: 'Barely started' }));
    expect(value()).toEqual({ achievement_pct_max: 10 });
  });

  it('typing a bound sets it; clearing it unsets it', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const pctMin = screen.getByLabelText('Unlocked %, at least');
    await user.type(pctMin, '12.5');
    expect(value()).toEqual({ achievement_pct_min: 12.5 });
    await user.clear(pctMin);
    expect(value()).toEqual({});
  });

  it('"Games with achievements" sets has_achievements, and is implied by a range', async () => {
    const user = userEvent.setup();
    const { unmount } = render(<Harness />);
    const has = screen.getByRole('checkbox', { name: 'Games with achievements' });
    await user.click(has);
    expect(value()).toEqual({ has_achievements: true });
    await user.click(has);
    expect(value()).toEqual({});
    unmount();

    render(<Harness initial={{ achievements_missing_max: 0 }} />);
    const implied = screen.getByRole('checkbox', { name: 'Games with achievements' });
    expect(implied).toBeChecked();
    expect(implied).toBeDisabled();
  });

  it('says so when a range is one the server would refuse', () => {
    render(<Harness initial={{ achievements_missing_min: 6, achievements_missing_max: 5 }} />);
    expect(screen.getByRole('alert')).toHaveTextContent(/at most/i);
  });
});
