import { api } from './client';
import type { User } from '@/types';
interface UserApiResponse {
  id: string;
  username: string;
  is_admin: boolean;
}

interface UsernameAvailabilityResponse {
  available: boolean;
  username: string;
}

function transformUser(apiUser: UserApiResponse): User {
  return {
    id: apiUser.id,
    username: apiUser.username,
    isAdmin: apiUser.is_admin,
  };
}

/**
 * What the password gives: the signed-in user or, with Two-factor sign-in on,
 * the pending login that loginWithCode finishes.
 */
export type LoginResult = { user: User } | { pendingToken: string };

export async function login(username: string, password: string): Promise<LoginResult> {
  const response = await api.post<
    UserApiResponse | { two_factor_required: true; pending_token: string }
  >('/auth/login', { username, password });
  if ('two_factor_required' in response) return { pendingToken: response.pending_token };
  return { user: transformUser(response) };
}

/** Finish a pending login with an Authenticator code or a Recovery code. */
export async function loginWithCode(pendingToken: string, code: string): Promise<User> {
  const response = await api.post<UserApiResponse>('/auth/login/code', {
    pending_token: pendingToken,
    code,
  });
  return transformUser(response);
}

// pushEndpoint is this browser's push subscription endpoint, when push was on
// here: the server deletes its push channel.
export async function logout(pushEndpoint?: string | null): Promise<void> {
  await api.post('/auth/logout', pushEndpoint ? { push_endpoint: pushEndpoint } : undefined);
}

export async function getMe(): Promise<User> {
  const response = await api.get<UserApiResponse>('/auth/me');
  return transformUser(response);
}

export async function changeUsername(newUsername: string): Promise<User> {
  const response = await api.put<UserApiResponse>('/auth/username', {
    new_username: newUsername,
  });
  return transformUser(response);
}

/** Change the signed-in user's password; revokeApiKeys also revokes all their API keys. */
export async function changePassword(
  currentPassword: string,
  newPassword: string,
  revokeApiKeys = false,
): Promise<void> {
  await api.put('/auth/change-password', {
    current_password: currentPassword,
    new_password: newPassword,
    revoke_api_keys: revokeApiKeys,
  });
}

export async function checkUsernameAvailability(
  username: string,
): Promise<UsernameAvailabilityResponse> {
  return api.get<UsernameAvailabilityResponse>(
    `/auth/username/check/${encodeURIComponent(username)}`,
  );
}

export interface TwoFactorStatus {
  enabled: boolean;
}

export function getTwoFactorStatus(): Promise<TwoFactorStatus> {
  return api.get<TwoFactorStatus>('/auth/two-factor');
}

// What an authenticator app needs: the secret, and the URI the QR code holds.
export interface TwoFactorSetup {
  secret: string;
  uri: string;
}

/** Start turning Two-factor sign-in on. Nothing is on until confirmTwoFactor. */
export function startTwoFactorSetup(currentPassword: string): Promise<TwoFactorSetup> {
  return api.post<TwoFactorSetup>('/auth/two-factor/setup', { current_password: currentPassword });
}

// The Recovery codes are in this response only.
interface RecoveryCodesResponse {
  recovery_codes: string[];
}

/** Turn Two-factor sign-in on; signs out the user's other sessions. */
export async function confirmTwoFactor(code: string, revokeApiKeys: boolean): Promise<string[]> {
  const response = await api.post<RecoveryCodesResponse>('/auth/two-factor/confirm', {
    code,
    revoke_api_keys: revokeApiKeys,
  });
  return response.recovery_codes;
}

export async function disableTwoFactor(currentPassword: string, code: string): Promise<void> {
  await api.post('/auth/two-factor/disable', { current_password: currentPassword, code });
}

/** Replace the user's Recovery codes; the old ones stop working. */
export async function createRecoveryCodes(
  currentPassword: string,
  code: string,
): Promise<string[]> {
  const response = await api.post<RecoveryCodesResponse>('/auth/two-factor/recovery-codes', {
    current_password: currentPassword,
    code,
  });
  return response.recovery_codes;
}

export interface ApiKey {
  id: string;
  name: string;
  scopes: 'read' | 'write';
  last_used_at: string | null;
  created_at: string;
  expires_at: string | null;
}

// The create response returns the raw key exactly once. It omits last_used_at
// (always null for a brand-new key), so it is not part of this shape.
export interface CreatedApiKey {
  id: string;
  name: string;
  scopes: 'read' | 'write';
  key: string;
  created_at: string;
  expires_at: string | null;
}

export function listApiKeys(): Promise<ApiKey[]> {
  return api.get<ApiKey[]>('/auth/api-keys');
}

export function createApiKey(body: {
  name: string;
  scopes: 'read' | 'write';
  expires_at: string | null;
}): Promise<CreatedApiKey> {
  return api.post<CreatedApiKey>('/auth/api-keys', body);
}

export function revokeApiKey(id: string): Promise<void> {
  return api.delete(`/auth/api-keys/${encodeURIComponent(id)}`);
}
