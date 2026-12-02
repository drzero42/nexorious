import { describe, it, expect, vi, beforeEach } from 'vitest';
import { notificationsApi } from './notifications';
import { api } from './client';

vi.mock('./client', () => ({
  api: { post: vi.fn().mockResolvedValue(undefined) },
}));

describe('notificationsApi test sends', () => {
  beforeEach(() => vi.clearAllMocks());

  it('testChannel sends the interface language as lang', async () => {
    await notificationsApi.testChannel('ch-1', 'es');
    expect(api.post).toHaveBeenCalledWith('/notifications/channels/ch-1/test', undefined, {
      params: { lang: 'es' },
    });
  });

  it('testUrl sends the URL in the body and the interface language as lang', async () => {
    await notificationsApi.testUrl('ntfy://x', 'es');
    expect(api.post).toHaveBeenCalledWith(
      '/notifications/test',
      { url: 'ntfy://x' },
      { params: { lang: 'es' } },
    );
  });
});
