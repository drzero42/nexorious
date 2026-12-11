import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import * as adminApi from '@/api/admin';
import { Route } from './new';

vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { id: 'u1', isAdmin: true } }),
}));

vi.mock('@/api/admin', () => ({
  createUser: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn() },
}));

async function fillForm(password: string) {
  const user = userEvent.setup();
  const Page = Route.options.component as React.ComponentType;
  render(<Page />);
  await user.type(screen.getByLabelText(/^Username/), 'newuser');
  await user.type(screen.getByLabelText(/^Password/), password);
  await user.type(screen.getByLabelText(/^Confirm Password/), password);
  return { user, submit: screen.getByRole('button', { name: 'Create User' }) };
}

describe('new user form password minimum', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(adminApi.createUser).mockResolvedValue(
      {} as Awaited<ReturnType<typeof adminApi.createUser>>,
    );
  });

  it('refuses a 7-character password', async () => {
    const { user, submit } = await fillForm('1234567');

    expect(submit).toBeDisabled();
    await user.click(submit);
    expect(adminApi.createUser).not.toHaveBeenCalled();
  });

  it('accepts an 8-character password', async () => {
    const { user, submit } = await fillForm('12345678');

    expect(submit).toBeEnabled();
    await user.click(submit);
    expect(adminApi.createUser).toHaveBeenCalledWith({
      username: 'newuser',
      password: '12345678',
      is_admin: false,
    });
  });
});
