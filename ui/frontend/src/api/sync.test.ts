import { describe, it, expect, vi, beforeEach } from 'vitest';
import * as syncApi from './sync';
import { api } from './client';
import { SyncStorefront, SyncFrequency } from '@/types';

vi.mock('./client', () => ({
  api: {
    get: vi.fn(),
    put: vi.fn(),
    post: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('syncApi', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('getSyncConfigs', () => {
    it('should fetch and transform sync configs', async () => {
      const mockResponse = {
        configs: [
          {
            id: '1',
            user_id: 'user-1',
            storefront: 'steam',
            frequency: 'daily',
            last_synced_at: '2025-01-01T00:00:00Z',
            created_at: '2025-01-01T00:00:00Z',
            updated_at: '2025-01-01T00:00:00Z',
            connected: true,
            credentials_error: false,
            disabled: true,
          },
        ],
        total: 1,
      };

      vi.mocked(api.get).mockResolvedValueOnce(mockResponse);

      const result = await syncApi.getSyncConfigs();

      expect(api.get).toHaveBeenCalledWith('/sync/config');
      expect(result.configs[0].storefront).toBe(SyncStorefront.STEAM);
      expect(result.configs[0].frequency).toBe(SyncFrequency.DAILY);
      expect(result.configs[0].userId).toBe('user-1');
      expect(result.configs[0].connected).toBe(true);
      expect(result.configs[0].disabled).toBe(true);
    });
  });

  describe('getSyncConfig', () => {
    it('should fetch and transform single sync config', async () => {
      const mockResponse = {
        id: '1',
        user_id: 'user-1',
        storefront: 'steam',
        frequency: 'daily',
        last_synced_at: '2025-01-01T00:00:00Z',
        created_at: '2025-01-01T00:00:00Z',
        updated_at: '2025-01-01T00:00:00Z',
        connected: true,
        credentials_error: false,
        disabled: false,
      };

      vi.mocked(api.get).mockResolvedValueOnce(mockResponse);

      const result = await syncApi.getSyncConfig(SyncStorefront.STEAM);

      expect(api.get).toHaveBeenCalledWith('/sync/config/steam');
      expect(result.storefront).toBe(SyncStorefront.STEAM);
      expect(result.frequency).toBe(SyncFrequency.DAILY);
      expect(result.userId).toBe('user-1');
    });
  });

  describe('updateSyncConfig', () => {
    it('should update sync config with correct snake_case params', async () => {
      const mockResponse = {
        id: '1',
        user_id: 'user-1',
        storefront: 'steam',
        frequency: 'weekly',
        last_synced_at: null,
        created_at: '2025-01-01T00:00:00Z',
        updated_at: '2025-01-01T00:00:00Z',
        connected: true,
        credentials_error: false,
        disabled: false,
      };

      vi.mocked(api.put).mockResolvedValueOnce(mockResponse);

      const result = await syncApi.updateSyncConfig(SyncStorefront.STEAM, {
        frequency: SyncFrequency.WEEKLY,
      });

      expect(api.put).toHaveBeenCalledWith('/sync/config/steam', {
        frequency: 'weekly',
      });
      expect(result.frequency).toBe(SyncFrequency.WEEKLY);
    });
  });

  describe('triggerSync', () => {
    it('should trigger sync and return job info', async () => {
      const mockResponse = {
        message: 'Sync started',
        job_id: 'job-123',
        storefront: 'steam',
        status: 'queued',
      };

      vi.mocked(api.post).mockResolvedValueOnce(mockResponse);

      const result = await syncApi.triggerSync(SyncStorefront.STEAM);

      expect(api.post).toHaveBeenCalledWith('/sync/steam');
      expect(result.jobId).toBe('job-123');
      expect(result.storefront).toBe('steam');
    });
  });

  describe('getSyncStatus', () => {
    it('should fetch and transform sync status', async () => {
      const mockResponse = {
        storefront: 'steam',
        is_syncing: true,
        last_synced_at: '2025-01-01T00:00:00Z',
        active_job_id: 'job-123',
      };

      vi.mocked(api.get).mockResolvedValueOnce(mockResponse);

      const result = await syncApi.getSyncStatus(SyncStorefront.STEAM);

      expect(api.get).toHaveBeenCalledWith('/sync/steam/status');
      expect(result.isSyncing).toBe(true);
      expect(result.activeJobId).toBe('job-123');
    });
  });

  // Every storefront's status and successful connect answer with one shape.
  const apiConnection = {
    connected: true,
    credentials_error: false,
    account: 'Ana',
    disabled: false,
  };
  const connection = { connected: true, credentialsError: false, account: 'Ana', disabled: false };

  describe('storefront connections', () => {
    it.each(Object.values(SyncStorefront))('reads the %s connection', async (storefront) => {
      vi.mocked(api.get).mockResolvedValueOnce({ ...apiConnection, disabled: true });

      const result = await syncApi.getConnection(storefront);

      expect(api.get).toHaveBeenCalledWith(`/sync/${storefront}/connection`);
      expect(result).toEqual({ ...connection, disabled: true });
    });

    it.each([
      ['steam', () => syncApi.connectSteam('765', 'KEY'), { steam_id: '765', web_api_key: 'KEY' }],
      ['playstation-store', () => syncApi.connectPlaystationStore('tok'), { npsso_token: 'tok' }],
      ['epic-games-store', () => syncApi.connectEpicGamesStore('CODE'), { auth_code: 'CODE' }],
      ['gog', () => syncApi.connectGOG('CODE'), { auth_code: 'CODE' }],
      ['humble-bundle', () => syncApi.connectHumble('cookie'), { session_cookie: 'cookie' }],
      [
        'amazon-games',
        () => syncApi.connectAmazonGames('att-1', 'https://www.amazon.com/?x=1'),
        { attempt_id: 'att-1', redirect_url: 'https://www.amazon.com/?x=1' },
      ],
    ])('connects %s and answers with the connection', async (storefront, connect, body) => {
      vi.mocked(api.put).mockResolvedValueOnce(apiConnection);

      const result = await connect();

      expect(api.put).toHaveBeenCalledWith(`/sync/${storefront}/connection`, body);
      expect(result).toEqual(connection);
    });

    it('disconnects via DELETE', async () => {
      vi.mocked(api.delete).mockResolvedValueOnce(undefined);

      await syncApi.disconnect(SyncStorefront.GOG);

      expect(api.delete).toHaveBeenCalledWith('/sync/gog/connection');
    });
  });

  describe('Amazon Games API', () => {
    it('starts a sign-in and maps the attempt', async () => {
      vi.mocked(api.post).mockResolvedValueOnce({
        attempt_id: 'att-1',
        login_url: 'https://amazon.com/ap/signin?x=1',
      });

      const result = await syncApi.startAmazonGamesLogin();

      expect(api.post).toHaveBeenCalledWith('/sync/amazon-games/connection/login');
      expect(result).toEqual({ attemptId: 'att-1', loginUrl: 'https://amazon.com/ap/signin?x=1' });
    });
  });
});
