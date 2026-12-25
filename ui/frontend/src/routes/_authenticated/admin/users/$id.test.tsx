import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import * as adminApi from '@/api/admin';
import { ApiErrorException } from '@/api/client';
import type { AdminUser } from '@/types';
import { Route } from './$id';

const target: AdminUser = {
  id: 'user-2',
  username: 'alice',
  isAdmin: false,
  isActive: true,
  twoFactorEnabled: false,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
};

let shown = target;

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
}));

vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { id: 'admin-1' } }),
}));

vi.mock('@/hooks', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/hooks')>()),
  useAdminUser: () => ({ data: shown, isLoading: false, error: null }),
  useDateFormat: () => ({ formatDateTime: () => '-' }),
}));

vi.mock('@/api/admin', () => ({
  resetUserPassword: vi.fn(),
  resetUserTwoFactor: vi.fn(),
  updateUser: vi.fn(),
  deleteUser: vi.fn(),
  getUserDeletionImpact: vi.fn(),
}));

async function enterNewPassword(password: string) {
  const user = userEvent.setup();
  const Page = Route.options.component as React.ComponentType;
  render(<Page />);
  await user.click(screen.getByRole('button', { name: 'Reset Password' }));
  await user.type(screen.getByLabelText('New Password'), password);
  return { user, submit: screen.getByRole('button', { name: 'Reset Password' }) };
}

describe('admin reset password form', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(Route, 'useParams').mockReturnValue({ id: target.id });
    vi.mocked(adminApi.resetUserPassword).mockResolvedValue(undefined);
  });

  it('sends the password exactly as typed, spaces included', async () => {
    const { user, submit } = await enterNewPassword('  spaced pass  ');

    await user.click(submit);

    expect(adminApi.resetUserPassword).toHaveBeenCalledWith(target.id, '  spaced pass  ', false);
  });

  it('refuses a 7-character password before sending it', async () => {
    const { user, submit } = await enterNewPassword('1234567');

    await user.click(submit);

    expect(adminApi.resetUserPassword).not.toHaveBeenCalled();
    expect(screen.getByText('Password must be at least 8 characters long')).toBeInTheDocument();
  });

  it('sends an 8-character password', async () => {
    const { user, submit } = await enterNewPassword('12345678');

    await user.click(submit);

    expect(adminApi.resetUserPassword).toHaveBeenCalledWith(target.id, '12345678', false);
  });

  it("shows the server's translated error", async () => {
    vi.mocked(adminApi.resetUserPassword).mockRejectedValue(
      new ApiErrorException('new password too long', 400, undefined, 'password_too_long', {
        max: 72,
      }),
    );
    const { user, submit } = await enterNewPassword('a long enough password');

    await user.click(submit);

    expect(
      await screen.findByText(
        'The password must be at most 72 bytes; accented and non-Latin characters count as more than one.',
      ),
    ).toBeInTheDocument();
  });
});

describe('admin two-factor reset', () => {
  const button = { name: 'Turn off' };

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(adminApi.resetUserTwoFactor).mockResolvedValue(undefined);
  });

  function renderFor(user: AdminUser) {
    shown = user;
    vi.spyOn(Route, 'useParams').mockReturnValue({ id: user.id });
    const Page = Route.options.component as React.ComponentType;
    render(<Page />);
  }

  it('turns it off for another user, after a confirmation', async () => {
    const user = userEvent.setup();
    renderFor({ ...target, twoFactorEnabled: true });

    await user.click(screen.getByRole('button', button));
    expect(adminApi.resetUserTwoFactor).not.toHaveBeenCalled();
    await user.click(await screen.findByRole('button', button));

    expect(adminApi.resetUserTwoFactor).toHaveBeenCalledWith(target.id);
  });

  it('is not offered when it is off, nor for your own account', () => {
    renderFor(target);
    expect(screen.queryByRole('button', button)).not.toBeInTheDocument();
    expect(screen.getByText('Off. Only the user can turn it on.')).toBeInTheDocument();

    renderFor({ ...target, id: 'admin-1', twoFactorEnabled: true });
    expect(screen.queryByRole('button', button)).not.toBeInTheDocument();
    expect(screen.getByText('On. Turn it off in your profile.')).toBeInTheDocument();
  });
});
