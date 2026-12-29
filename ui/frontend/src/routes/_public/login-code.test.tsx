import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import { render, screen } from '@/test/test-utils';
import { ApiErrorException } from '@/api/client';
import * as authApi from '@/api/auth';
import { AuthProvider } from '@/providers';
import { Route } from './login';

const navigate = vi.fn();
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => navigate,
}));

vi.mock('@/api/auth', () => ({ getMe: vi.fn(), login: vi.fn(), loginWithCode: vi.fn() }));

const alice = { id: 'u-1', username: 'alice', isAdmin: false };

async function enterPassword() {
  const user = userEvent.setup();
  const Page = Route.options.component as React.ComponentType;
  render(
    <AuthProvider>
      <Page />
    </AuthProvider>,
  );
  await user.type(await screen.findByLabelText('Username'), 'alice');
  await user.type(screen.getByLabelText('Password'), 'pw');
  await user.click(screen.getByRole('button', { name: 'Sign in' }));
  return user;
}

describe('login with Two-factor sign-in', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(authApi.getMe).mockRejectedValue(new ApiErrorException('unauthorized', 401));
    vi.mocked(authApi.login).mockResolvedValue({ pendingToken: 'pending-1' });
  });

  it('asks for no code when the password is enough', async () => {
    vi.mocked(authApi.login).mockResolvedValue({ user: alice });
    await enterPassword();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
    expect(screen.queryByLabelText('Authenticator code')).not.toBeInTheDocument();
  });

  it('signs in once the code is accepted, and not before', async () => {
    vi.mocked(authApi.loginWithCode).mockResolvedValue(alice);
    const user = await enterPassword();

    const code = await screen.findByLabelText('Authenticator code');
    expect(navigate).not.toHaveBeenCalled();
    await user.type(code, '123456');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));

    expect(authApi.loginWithCode).toHaveBeenCalledWith('pending-1', '123456');
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
  });

  it('keeps asking for the code after a wrong one', async () => {
    vi.mocked(authApi.loginWithCode).mockRejectedValue(
      new ApiErrorException('incorrect', 401, undefined, 'two_factor_code_incorrect'),
    );
    const user = await enterPassword();
    await user.type(await screen.findByLabelText('Authenticator code'), '000000');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));

    expect(
      await screen.findByText('The code is incorrect, or was already used.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText('Authenticator code')).toHaveValue('');
  });

  it('goes back to the password when the sign-in has expired', async () => {
    vi.mocked(authApi.loginWithCode).mockRejectedValue(
      new ApiErrorException('expired', 401, undefined, 'pending_login_expired'),
    );
    const user = await enterPassword();
    await user.type(await screen.findByLabelText('Authenticator code'), '123456');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));

    expect(await screen.findByLabelText('Password')).toHaveValue('');
    expect(
      screen.getByText('This sign-in has expired. Enter your password again.'),
    ).toBeInTheDocument();
  });
});
