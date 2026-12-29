import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act } from 'react';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { i18n } from '@/i18n';
import type { PushBlocker } from '@/lib/push';
import { NotificationsSection } from './notifications-section';

// Hoist the mocks so they can be referenced inside the vi.mock factories.
const { putMock, enableMock, testPushMock, blocker } = vi.hoisted(() => ({
  putMock: vi.fn().mockResolvedValue(undefined),
  enableMock: vi.fn().mockResolvedValue(undefined),
  testPushMock: vi.fn().mockResolvedValue(undefined),
  blocker: { current: null as PushBlocker | null },
}));

vi.mock('@/lib/push', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/push')>()),
  pushBlocker: () => blocker.current,
}));

vi.mock('@/hooks/use-notifications', () => ({
  notificationKeys: {
    all: ['notifications'] as const,
    channels: () => ['notifications', 'channels'] as const,
    eventTypes: () => ['notifications', 'event-types'] as const,
    subscriptions: () => ['notifications', 'subscriptions'] as const,
  },

  // Query hooks
  useChannels: () => ({
    data: [{ id: 'c1', name: 'Phone', created_at: '2026-01-01T00:00:00Z' }],
    isLoading: false,
    isPending: false,
    isError: false,
  }),
  usePushChannels: () => ({
    data: [{ id: 'p1', name: 'Firefox on Linux', created_at: '2026-01-02T00:00:00Z' }],
    isLoading: false,
  }),
  useEnablePush: () => ({ mutateAsync: enableMock, isPending: false }),
  useTestPushChannel: () => ({ mutateAsync: testPushMock, isPending: false }),
  useDeletePushChannel: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useRenamePushChannel: () => ({ mutateAsync: vi.fn(), isPending: false }),
  useEventTypes: () => ({
    data: [
      {
        type: 'sync.failed',
        scope: 'user',
        category_id: 'sync',
        category: 'Sync',
        label: 'Sync failed',
        default_on: true,
      },
    ],
    isLoading: false,
    isPending: false,
    isError: false,
  }),
  useSubscriptions: () => ({
    data: { event_types: [] },
    isLoading: false,
    isPending: false,
    isError: false,
  }),

  // Mutation hooks
  useCreateChannel: () => ({
    mutateAsync: vi.fn().mockResolvedValue(undefined),
    mutate: vi.fn(),
    isPending: false,
  }),
  useUpdateChannel: () => ({
    mutateAsync: vi.fn().mockResolvedValue(undefined),
    mutate: vi.fn(),
    isPending: false,
  }),
  useDeleteChannel: () => ({
    mutateAsync: vi.fn().mockResolvedValue(undefined),
    mutate: vi.fn(),
    isPending: false,
  }),
  useTestChannel: () => ({
    mutateAsync: vi.fn().mockResolvedValue(undefined),
    mutate: vi.fn(),
    isPending: false,
  }),
  usePutSubscriptions: () => ({
    mutateAsync: putMock,
    mutate: vi.fn(),
    isPending: false,
  }),
  useResetSubscriptions: () => ({
    mutateAsync: vi.fn().mockResolvedValue(undefined),
    mutate: vi.fn(),
    isPending: false,
  }),
}));

describe('NotificationsSection', () => {
  beforeEach(() => {
    blocker.current = null;
    vi.clearAllMocks();
  });

  it('renders channels and event-type toggles', () => {
    render(<NotificationsSection />);

    expect(screen.getByText('Phone')).toBeInTheDocument();
    expect(screen.getByText('Sync failed')).toBeInTheDocument();
  });

  it('toggling an event type calls putSubscriptions', async () => {
    const user = userEvent.setup();
    putMock.mockClear();

    render(<NotificationsSection />);

    const toggle = screen.getByRole('switch', { name: 'Sync failed' });
    await user.click(toggle);

    expect(putMock).toHaveBeenCalledOnce();
    expect(putMock).toHaveBeenCalledWith(expect.arrayContaining(['sync.failed']));
  });

  it('lists Shoutrrr and push channels together', () => {
    render(<NotificationsSection />);

    expect(screen.getByText('Phone')).toBeInTheDocument();
    expect(screen.getByText('Firefox on Linux')).toBeInTheDocument();
    expect(screen.getByText(/^Push ·/)).toBeInTheDocument();
    expect(screen.getByText(/^Shoutrrr ·/)).toBeInTheDocument();
  });

  it('turns push on in this browser and tests a push channel', async () => {
    const user = userEvent.setup();
    render(<NotificationsSection />);

    await user.click(screen.getByRole('button', { name: 'Enable on this browser' }));
    expect(enableMock).toHaveBeenCalledOnce();

    await user.click(screen.getByRole('button', { name: 'Send a test to Firefox on Linux' }));
    expect(testPushMock).toHaveBeenCalledWith('p1');
  });

  it.each<[PushBlocker, RegExp, RegExp]>([
    ['insecure', /opened over HTTPS/, /se abra por HTTPS/],
    ['denied', /blocked for this site/, /bloqueadas para este sitio/],
    ['unsupported', /does not support push/, /no admite notificaciones push/],
    ['iosNotInstalled', /added to the Home Screen/, /pantalla de inicio/],
  ])('disables the button and says why when %s', async (reason, english, spanish) => {
    blocker.current = reason;
    render(<NotificationsSection />);

    const button = screen.getByRole('button', { name: 'Enable on this browser' });
    expect(button).toBeDisabled();
    expect(button).toHaveAccessibleDescription(english);

    try {
      await act(() => i18n.changeLanguage('es'));
      expect(screen.getByRole('button', { name: 'Activar en este navegador' })).toBeDisabled();
      expect(screen.getByText(spanish)).toBeInTheDocument();
    } finally {
      await act(() => i18n.changeLanguage('en'));
    }
  });
});
