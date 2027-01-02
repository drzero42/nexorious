import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { SyncServiceCard } from './sync-service-card';
import { SyncStorefront, SyncFrequency } from '@/types';
import type { SyncConfig, SyncStatus } from '@/types';

// The card derives its name/icon from the storefronts catalog via useStorefront.
// Mock it to deterministic catalog display names so render tests don't depend on
// the network.
vi.mock('@/hooks', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/hooks')>();
  return {
    ...actual,
    useStorefront: (name: string) => ({
      data: {
        name,
        display_name:
          (
            {
              steam: 'Steam',
              gog: 'GOG',
              'epic-games-store': 'Epic Games Store',
              'playstation-store': 'PlayStation Store',
              'humble-bundle': 'Humble Bundle',
            } as Record<string, string>
          )[name] ?? name,
        icon_url: null,
      },
    }),
  };
});

const createMockConfig = (overrides: Partial<SyncConfig> = {}): SyncConfig => ({
  id: 'config-1',
  userId: 'user-1',
  storefront: SyncStorefront.STEAM,
  frequency: SyncFrequency.DAILY,
  lastSyncedAt: '2024-01-01T12:00:00Z',
  createdAt: '2024-01-01T00:00:00Z',
  updatedAt: '2024-01-01T00:00:00Z',
  connected: true,
  credentialsError: false,
  ...overrides,
});

const createMockStatus = (overrides: Partial<SyncStatus> = {}): SyncStatus => ({
  storefront: SyncStorefront.STEAM,
  isSyncing: false,
  lastSyncedAt: '2024-01-01T12:00:00Z',
  activeJobId: null,
  externalGameCount: 0,
  ...overrides,
});

describe('SyncServiceCard', () => {
  const mockOnTriggerSync = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
  });

  // Battle.net has no Connection: its tile shows no connection state, and
  // its sync starts on its own page, where the library is handed over.
  it('sends a store with no Connection to its page instead of starting a sync', () => {
    const config = createMockConfig({
      storefront: SyncStorefront.BATTLE_NET,
      connected: false,
      lastSyncedAt: null,
    });
    render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

    expect(screen.getByRole('link', { name: 'Sync from your browser' })).toHaveAttribute(
      'href',
      '/sync/battle-net',
    );
    expect(screen.queryByText('Not connected')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sync Now' })).not.toBeInTheDocument();
  });

  describe('rendering', () => {
    it('renders platform name as a link to detail page', () => {
      const config = createMockConfig();
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      const link = screen.getByRole('link', { name: 'Steam' });
      expect(link).toBeInTheDocument();
      expect(link).toHaveAttribute('href', '/sync/steam');
    });

    it('creates correct detail link for GOG platform', () => {
      const config = createMockConfig({ storefront: SyncStorefront.GOG });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      const link = screen.getByRole('link', { name: 'GOG' });
      expect(link).toHaveAttribute('href', '/sync/gog');
    });

    it('creates correct detail link for Epic platform', () => {
      const config = createMockConfig({ storefront: SyncStorefront.EPIC_GAMES_STORE });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      const link = screen.getByRole('link', { name: 'Epic Games Store' });
      expect(link).toHaveAttribute('href', '/sync/epic-games-store');
    });
  });

  describe('connection badge', () => {
    it('shows Connected badge when configured', () => {
      const config = createMockConfig({ connected: true });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText('Connected')).toBeInTheDocument();
    });

    it('shows Not connected badge when not connected', () => {
      const config = createMockConfig({ connected: false });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText('Not connected')).toBeInTheDocument();
    });

    it('shows Sign-in error badge, and still offers a sync, when the sign-in is flagged', () => {
      const config = createMockConfig({ connected: true, credentialsError: true });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText('Sign-in error')).toBeInTheDocument();
      expect(screen.getByRole('button', { name: /sync now/i })).toBeEnabled();
    });
  });

  describe('sync button', () => {
    it('calls onTriggerSync when sync button is clicked', async () => {
      const user = userEvent.setup({ delay: null });
      const config = createMockConfig();
      mockOnTriggerSync.mockResolvedValue(undefined);

      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      const syncButton = screen.getByRole('button', { name: /sync now/i });
      await user.click(syncButton);

      expect(mockOnTriggerSync).toHaveBeenCalled();
    });

    // Syncing can be driven by either the `isSyncing` prop or `status.isSyncing`;
    // both render the disabled "Syncing..." button.
    it.each([
      ['the isSyncing prop', { isSyncing: true }],
      ['status.isSyncing', { status: createMockStatus({ isSyncing: true }) }],
    ] as const)('shows a disabled "Syncing..." button when %s is set', (_desc, props) => {
      const config = createMockConfig();
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} {...props} />);

      const syncButton = screen.getByRole('button', { name: /syncing/i });
      expect(syncButton).toBeDisabled();
      expect(screen.getByText('Syncing...')).toBeInTheDocument();
    });

    it('disables sync button when not configured', () => {
      const config = createMockConfig({ connected: false });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      const syncButton = screen.getByRole('button', { name: /sync now/i });
      expect(syncButton).toBeDisabled();
    });
  });

  describe('syncing state', () => {
    it('shows Sync Now text when not syncing', () => {
      const config = createMockConfig();
      render(
        <SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} isSyncing={false} />,
      );

      expect(screen.getByText('Sync Now')).toBeInTheDocument();
    });
  });

  describe('last sync time formatting', () => {
    beforeEach(() => {
      vi.useFakeTimers();
      // Set a fixed date for consistent time-based tests
      vi.setSystemTime(new Date('2024-01-01T12:30:00Z'));
    });

    afterEach(() => {
      vi.useRealTimers();
    });

    it('formats last sync time as "Just now" for less than 1 minute', () => {
      const config = createMockConfig({
        lastSyncedAt: '2024-01-01T12:29:30Z', // 30 seconds ago
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText(/Just now/)).toBeInTheDocument();
    });

    it('formats last sync time as minutes ago', () => {
      const config = createMockConfig({
        lastSyncedAt: '2024-01-01T12:05:00Z', // 25 minutes ago
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText(/25m ago/)).toBeInTheDocument();
    });

    it('formats last sync time as hours ago', () => {
      const config = createMockConfig({
        lastSyncedAt: '2024-01-01T09:30:00Z', // 3 hours ago
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText(/3h ago/)).toBeInTheDocument();
    });

    it('formats last sync time as days ago', () => {
      const config = createMockConfig({
        lastSyncedAt: '2023-12-30T12:30:00Z', // 2 days ago
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText(/2d ago/)).toBeInTheDocument();
    });

    it('formats last sync time as date for more than 7 days', () => {
      const config = createMockConfig({
        lastSyncedAt: '2023-12-20T12:30:00Z', // 12 days ago
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      // Should show a formatted date (locale-dependent format)
      // We test that it's not showing the relative format like "Xd ago"
      const lastSyncText = screen.getByText(/Last synced:/);
      expect(lastSyncText).toBeInTheDocument();
      expect(lastSyncText.textContent).not.toContain('d ago');
      expect(lastSyncText.textContent).not.toContain('h ago');
      expect(lastSyncText.textContent).not.toContain('m ago');
    });

    it('shows "Never" when lastSyncedAt is null', () => {
      const config = createMockConfig({
        lastSyncedAt: null,
      });
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.getByText(/Never/)).toBeInTheDocument();
    });
  });

  describe('pending review badge', () => {
    it('shows pending review badge when count > 0', () => {
      const config = createMockConfig();
      render(
        <SyncServiceCard
          config={config}
          pendingReviewCount={5}
          onTriggerSync={mockOnTriggerSync}
        />,
      );

      expect(screen.getByText('5')).toBeInTheDocument();
    });

    it('does not show pending review badge when count is 0', () => {
      const config = createMockConfig();
      render(
        <SyncServiceCard
          config={config}
          pendingReviewCount={0}
          onTriggerSync={mockOnTriggerSync}
        />,
      );

      expect(screen.queryByText(/to review/)).not.toBeInTheDocument();
    });

    it('does not show pending review badge when count is undefined', () => {
      const config = createMockConfig();
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.queryByText(/to review/)).not.toBeInTheDocument();
    });
  });

  describe('external game count display', () => {
    it('shows game count when externalGameCount > 0', () => {
      const config = createMockConfig();
      render(
        <SyncServiceCard
          config={config}
          externalGameCount={42}
          onTriggerSync={mockOnTriggerSync}
        />,
      );

      expect(screen.getByText('42 games')).toBeInTheDocument();
    });

    it('hides game count when externalGameCount is 0', () => {
      const config = createMockConfig();
      render(
        <SyncServiceCard config={config} externalGameCount={0} onTriggerSync={mockOnTriggerSync} />,
      );

      expect(screen.queryByText(/games/)).not.toBeInTheDocument();
    });

    it('hides game count when externalGameCount is undefined', () => {
      const config = createMockConfig();
      render(<SyncServiceCard config={config} onTriggerSync={mockOnTriggerSync} />);

      expect(screen.queryByText(/games/)).not.toBeInTheDocument();
    });
  });
});
