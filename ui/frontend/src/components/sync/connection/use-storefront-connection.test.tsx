import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, renderHook, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { server } from '@/test/mocks/server';
import { syncKeys } from '@/hooks';
import { SyncStorefront } from '@/types';
import { useStorefrontConnection } from './use-storefront-connection';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

function setup() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  // A connection the page has loaded, so a refresh shows as its invalidation.
  queryClient.setQueryData(syncKeys.connection(SyncStorefront.PLAYSTATION_STORE), {
    connected: true,
  });
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const view = renderHook(() => useStorefrontConnection(SyncStorefront.PLAYSTATION_STORE), {
    wrapper,
  });
  const refreshed = () =>
    queryClient.getQueryState(syncKeys.connection(SyncStorefront.PLAYSTATION_STORE))?.isInvalidated;
  return { ...view, refreshed };
}

const connection = (account: string) => ({
  connected: true,
  credentialsError: false,
  account,
  disabled: false,
});

describe('useStorefrontConnection', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('names the storefront by its display name', async () => {
    const { result } = setup();
    await waitFor(() => expect(result.current.name).toBe('PlayStation Store'));
  });

  it('toasts a connect, naming the account when the answer carries one', async () => {
    const { result } = setup();
    await waitFor(() => expect(result.current.name).toBe('PlayStation Store'));
    const form = { setError: vi.fn(), fieldFor: () => 'token' as const };

    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.connect(async () => connection('psnuser'), form);
    });
    expect(ok).toBe(true);
    expect(toast.success).toHaveBeenLastCalledWith('PlayStation Store connected as psnuser');

    await act(async () => {
      await result.current.connect(async () => connection(''), form);
    });
    expect(toast.success).toHaveBeenLastCalledWith('PlayStation Store connected successfully');
    expect(form.setError).not.toHaveBeenCalled();
  });

  it('on a connect error toasts, and sets the error on the field the card names', async () => {
    const { result } = setup();
    await waitFor(() => expect(result.current.name).toBe('PlayStation Store'));
    const setError = vi.fn();

    let ok: boolean | undefined;
    await act(async () => {
      ok = await result.current.connect(() => Promise.reject(new Error('Token rejected')), {
        setError,
        fieldFor: () => 'token' as const,
      });
    });
    expect(ok).toBe(false);
    expect(toast.error).toHaveBeenCalledWith('Token rejected');
    expect(setError).toHaveBeenCalledWith('token', { message: 'Token rejected' });

    // An error the card names no field for only toasts.
    setError.mockClear();
    await act(async () => {
      await result.current.connect(() => Promise.reject(new Error('Server down')), {
        setError,
        fieldFor: () => undefined,
      });
    });
    expect(toast.error).toHaveBeenLastCalledWith('Server down');
    expect(setError).not.toHaveBeenCalled();
  });

  it('disconnects, toasts and refreshes the connection', async () => {
    server.use(
      http.delete(
        '/api/sync/:storefront/connection',
        () => new HttpResponse(null, { status: 204 }),
      ),
    );
    const { result, refreshed } = setup();
    await waitFor(() => expect(result.current.name).toBe('PlayStation Store'));

    await act(async () => {
      await result.current.disconnect();
    });
    expect(toast.success).toHaveBeenCalledWith('PlayStation Store disconnected');
    expect(refreshed()).toBe(true);
  });

  it('toasts a failed disconnect', async () => {
    server.use(
      http.delete('/api/sync/:storefront/connection', () =>
        HttpResponse.json({ detail: 'nope' }, { status: 500 }),
      ),
    );
    const { result } = setup();
    await waitFor(() => expect(result.current.name).toBe('PlayStation Store'));

    await act(async () => {
      await result.current.disconnect();
    });
    expect(toast.error).toHaveBeenCalledTimes(1);
    expect(toast.success).not.toHaveBeenCalled();
  });
});
