import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { Route } from './profile';

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
}));

vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { id: 'user-1', username: 'alice' }, logout: vi.fn() }),
}));

vi.mock('@/hooks', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/hooks')>()),
  useCollectionStats: () => ({ data: undefined }),
}));

vi.mock('@/components/notifications/notifications-section', () => ({
  NotificationsSection: () => null,
}));
vi.mock('@/components/api-keys/api-keys-section', () => ({ ApiKeysSection: () => null }));
vi.mock('@/components/profile/two-factor-section', () => ({ TwoFactorSection: () => null }));
vi.mock('@/components/profile/platforms-section', () => ({ PlatformsSection: () => null }));
vi.mock('@/components/profile/preferences-section', () => ({ PreferencesSection: () => null }));

describe('change password form', () => {
  // Without these a password manager fills the current password into all three.
  it('tells a password manager which password each field takes', () => {
    const Page = Route.options.component as React.ComponentType;
    render(<Page />);

    const autocomplete = (label: string) =>
      screen.getByLabelText(label).getAttribute('autocomplete');
    expect(autocomplete('Current Password')).toBe('current-password');
    expect(autocomplete('New Password')).toBe('new-password');
    expect(autocomplete('Confirm New Password')).toBe('new-password');
  });
});
