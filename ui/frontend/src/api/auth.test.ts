import { describe, it, expect, vi, beforeEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import {
  login,
  loginWithCode,
  getTwoFactorStatus,
  startTwoFactorSetup,
  confirmTwoFactor,
  disableTwoFactor,
  createRecoveryCodes,
  logout,
  getMe,
  changeUsername,
  changePassword,
  checkUsernameAvailability,
} from './auth';

const API_URL = '/api';

describe('auth.ts', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('login', () => {
    it('successfully logs in and returns user data', async () => {
      server.use(
        http.post(`${API_URL}/auth/login`, async ({ request }) => {
          const body = (await request.json()) as { username: string; password: string };
          expect(body.username).toBe('testuser');
          expect(body.password).toBe('password123');
          return HttpResponse.json({
            id: 'user-123',
            username: 'testuser',
            is_admin: false,
          });
        }),
      );

      const result = await login('testuser', 'password123');

      expect(result).toEqual({
        user: { id: 'user-123', username: 'testuser', isAdmin: false },
      });
    });

    it('returns the pending login of a user with Two-factor sign-in, and finishes it', async () => {
      server.use(
        http.post(`${API_URL}/auth/login`, () =>
          HttpResponse.json({ two_factor_required: true, pending_token: 'pending-1' }),
        ),
        http.post(`${API_URL}/auth/login/code`, async ({ request }) => {
          expect(await request.json()).toEqual({ pending_token: 'pending-1', code: '123456' });
          return HttpResponse.json({ id: 'user-123', username: 'testuser', is_admin: false });
        }),
      );

      expect(await login('testuser', 'password123')).toEqual({ pendingToken: 'pending-1' });
      expect(await loginWithCode('pending-1', '123456')).toEqual({
        id: 'user-123',
        username: 'testuser',
        isAdmin: false,
      });
    });

    it('calls the Two-factor sign-in routes', async () => {
      const calls: [string, unknown][] = [];
      server.use(
        http.get(`${API_URL}/auth/two-factor`, () => HttpResponse.json({ enabled: true })),
        http.post(`${API_URL}/auth/two-factor/:op`, async ({ request, params }) => {
          calls.push([params.op as string, await request.json()]);
          if (params.op === 'disable') return new HttpResponse(null, { status: 204 });
          return HttpResponse.json({ secret: 'S', uri: 'otpauth://x', recovery_codes: ['A'] });
        }),
      );

      expect(await getTwoFactorStatus()).toEqual({ enabled: true });
      expect((await startTwoFactorSetup('pw')).secret).toBe('S');
      expect(await confirmTwoFactor('1', true)).toEqual(['A']);
      expect(await createRecoveryCodes('pw', '2')).toEqual(['A']);
      await disableTwoFactor('pw', '3');
      expect(calls).toEqual([
        ['setup', { current_password: 'pw' }],
        ['confirm', { code: '1', revoke_api_keys: true }],
        ['recovery-codes', { current_password: 'pw', code: '2' }],
        ['disable', { current_password: 'pw', code: '3' }],
      ]);
    });

    it('throws error on invalid credentials', async () => {
      server.use(
        http.post(`${API_URL}/auth/login`, () => {
          return HttpResponse.json({ detail: 'Invalid credentials' }, { status: 401 });
        }),
      );

      await expect(login('baduser', 'badpass')).rejects.toMatchObject({
        message: 'Invalid credentials',
        status: 401,
      });
    });
  });

  describe('logout', () => {
    it('logs out successfully', async () => {
      server.use(
        http.post(`${API_URL}/auth/logout`, () => {
          return HttpResponse.json({ message: 'Logged out successfully' });
        }),
      );

      await expect(logout()).resolves.toBeUndefined();
    });
  });

  describe('getMe', () => {
    it('returns transformed user data', async () => {
      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({
            id: 'user-123',
            username: 'testuser',
            is_admin: true,
          });
        }),
      );

      const result = await getMe();

      expect(result).toEqual({
        id: 'user-123',
        username: 'testuser',
        isAdmin: true,
      });
    });
  });

  describe('changeUsername', () => {
    it('changes username and returns transformed user', async () => {
      server.use(
        http.put(`${API_URL}/auth/username`, async ({ request }) => {
          const body = (await request.json()) as { new_username: string };
          expect(body.new_username).toBe('newusername');
          return HttpResponse.json({
            id: 'user-123',
            username: 'newusername',
            is_admin: false,
          });
        }),
      );

      const result = await changeUsername('newusername');

      expect(result).toEqual({
        id: 'user-123',
        username: 'newusername',
        isAdmin: false,
      });
    });

    it('throws error when username is taken', async () => {
      server.use(
        http.put(`${API_URL}/auth/username`, () => {
          return HttpResponse.json({ detail: 'Username already taken' }, { status: 409 });
        }),
      );

      await expect(changeUsername('takenname')).rejects.toMatchObject({
        message: 'Username already taken',
        status: 409,
      });
    });
  });

  describe('changePassword', () => {
    it('changes password successfully', async () => {
      server.use(
        http.put(`${API_URL}/auth/change-password`, async ({ request }) => {
          const body = (await request.json()) as {
            current_password: string;
            new_password: string;
          };
          expect(body.current_password).toBe('oldpass');
          expect(body.new_password).toBe('newpass');
          return HttpResponse.json({ message: 'Password changed successfully' });
        }),
      );

      // Should not throw
      await expect(changePassword('oldpass', 'newpass')).resolves.toBeUndefined();
    });

    it('sends revoke_api_keys: false by default and true when asked', async () => {
      const sent: unknown[] = [];
      server.use(
        http.put(`${API_URL}/auth/change-password`, async ({ request }) => {
          sent.push(((await request.json()) as { revoke_api_keys?: unknown }).revoke_api_keys);
          return HttpResponse.json({ message: 'Password changed successfully' });
        }),
      );

      await changePassword('oldpass', 'newpass');
      await changePassword('oldpass', 'newpass', true);
      expect(sent).toEqual([false, true]);
    });

    it('throws error on incorrect current password', async () => {
      server.use(
        http.put(`${API_URL}/auth/change-password`, () => {
          return HttpResponse.json({ detail: 'Current password is incorrect' }, { status: 400 });
        }),
      );

      await expect(changePassword('wrongpass', 'newpass')).rejects.toMatchObject({
        message: 'Current password is incorrect',
        status: 400,
      });
    });
  });

  describe('checkUsernameAvailability', () => {
    it('returns availability status for available username', async () => {
      server.use(
        http.get(`${API_URL}/auth/username/check/newuser`, () => {
          return HttpResponse.json({ available: true, username: 'newuser' });
        }),
      );

      const result = await checkUsernameAvailability('newuser');

      expect(result).toEqual({ available: true, username: 'newuser' });
    });

    it('returns availability status for taken username', async () => {
      server.use(
        http.get(`${API_URL}/auth/username/check/takenuser`, () => {
          return HttpResponse.json({ available: false, username: 'takenuser' });
        }),
      );

      const result = await checkUsernameAvailability('takenuser');

      expect(result).toEqual({ available: false, username: 'takenuser' });
    });

    it('encodes special characters in username', async () => {
      server.use(
        http.get(`${API_URL}/auth/username/check/user%40name`, () => {
          return HttpResponse.json({ available: true, username: 'user@name' });
        }),
      );

      const result = await checkUsernameAvailability('user@name');

      expect(result.available).toBe(true);
    });
  });
});
