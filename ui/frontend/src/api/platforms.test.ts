import { describe, it, expect } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { getAllPlatforms, getAllStorefronts } from './platforms';

const API_URL = '/api';

describe('platforms.ts', () => {
  it.each([
    ['getAllPlatforms', getAllPlatforms, `${API_URL}/platforms`, 'platforms'],
    ['getAllStorefronts', getAllStorefronts, `${API_URL}/platforms/storefronts`, 'storefronts'],
  ] as const)(
    '%s asks for the first page of 100 active entries and returns them',
    async (_name, fetchAll, endpoint, field) => {
      let query: URLSearchParams | undefined;
      server.use(
        http.get(endpoint, ({ request }) => {
          query = new URL(request.url).searchParams;
          return HttpResponse.json({ [field]: [{ name: 'a', display_name: 'A' }], total: 1 });
        }),
      );

      const result = await fetchAll();

      expect(query?.get('active_only')).toBe('true');
      expect(query?.get('page')).toBe('1');
      expect(query?.get('per_page')).toBe('100');
      expect(result).toEqual([{ name: 'a', display_name: 'A' }]);
    },
  );
});
