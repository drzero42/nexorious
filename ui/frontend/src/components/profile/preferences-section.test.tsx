import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen, within } from '@/test/test-utils';
import { DEAL_REGIONS } from '@/lib/deal-regions';
import { PreferencesSection } from './preferences-section';

const mockMutate = vi.fn();
let mockSettings: Record<string, unknown> | undefined;

vi.mock('@/hooks', () => ({
  useSettings: () => ({ data: mockSettings }),
  useUpdateSettings: () => ({ mutate: mockMutate }),
  useThemePreference: () => ({ pref: 'system', setPref: vi.fn() }),
}));

function settings(language: string) {
  return {
    dealRegion: 'us',
    dateFormat: 'auto',
    theme: 'system',
    language,
    hiddenDashboardSections: [],
  };
}

function languageSelect() {
  return screen.getByRole('combobox', { name: 'Language' });
}

describe('PreferencesSection language select', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockSettings = undefined;
  });

  it('shows Browser default for auto', () => {
    mockSettings = settings('auto');
    render(<PreferencesSection />);
    expect(languageSelect()).toHaveTextContent('Browser default');
  });

  it('shows a saved complete language under its own name', () => {
    mockSettings = settings('en');
    render(<PreferencesSection />);
    expect(languageSelect()).toHaveTextContent('English');
  });

  it('shows a regional code as its language', () => {
    mockSettings = settings('en-GB');
    render(<PreferencesSection />);
    expect(languageSelect()).toHaveTextContent('English');
  });

  it('shows Browser default for a saved code with no complete catalog', () => {
    mockSettings = settings('xx');
    render(<PreferencesSection />);
    expect(languageSelect()).toHaveTextContent('Browser default');
  });

  it('offers Browser default and each complete language, and saves the choice', async () => {
    const user = userEvent.setup();
    mockSettings = settings('auto');
    render(<PreferencesSection />);

    await user.click(languageSelect());
    const listbox = await screen.findByRole('listbox');
    const options = within(listbox)
      .getAllByRole('option')
      .map((o) => o.textContent);
    expect(options).toEqual(['Browser default', 'English', 'Español']);

    await user.click(within(listbox).getByRole('option', { name: 'Español' }));
    expect(mockMutate).toHaveBeenCalledWith({ language: 'es' });
  });

  it('stores auto when Browser default is chosen', async () => {
    const user = userEvent.setup();
    mockSettings = settings('en');
    render(<PreferencesSection />);

    await user.click(languageSelect());
    await user.click(await screen.findByRole('option', { name: 'Browser default' }));
    expect(mockMutate).toHaveBeenCalledWith({ language: 'auto' });
  });
});

describe('PreferencesSection deal region select', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockSettings = settings('en');
  });

  async function regionOptions() {
    await userEvent.setup().click(screen.getByRole('combobox', { name: 'Deal region' }));
    const listbox = await screen.findByRole('listbox');
    return within(listbox)
      .getAllByRole('option')
      .map((o) => o.textContent ?? '');
  }

  function sorted(names: string[]) {
    return [...names].sort(new Intl.Collator('en').compare);
  }

  it('offers every region in alphabetical order of its name', async () => {
    render(<PreferencesSection />);
    const options = await regionOptions();
    expect(options).toHaveLength(DEAL_REGIONS.length);
    expect(options).toEqual(sorted(options));
    expect(options.slice(0, 3)).toEqual(['Argentina', 'Australia', 'Austria']);
  });

  it('saves a region added for #2000', async () => {
    const user = userEvent.setup();
    render(<PreferencesSection />);
    await user.click(screen.getByRole('combobox', { name: 'Deal region' }));
    await user.click(await screen.findByRole('option', { name: 'Austria' }));
    expect(mockMutate).toHaveBeenCalledWith({ dealRegion: 'at' });
  });
});
