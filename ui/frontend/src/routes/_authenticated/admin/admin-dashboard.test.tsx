import { describe, it, expect, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import { render, screen } from '@/test/test-utils';
import { AdminDashboardPage } from './index';

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  createFileRoute: () => () => ({}),
  Link: ({ children }: { children: React.ReactNode }) => <span>{children}</span>,
}));

describe('AdminDashboardPage total games', () => {
  it.each([1234, 0])('shows the count %i from the server', async (count) => {
    server.use(
      http.get('/api/auth/admin/users', () =>
        HttpResponse.json([
          {
            id: 'user-1',
            username: 'admin',
            is_admin: true,
            is_active: true,
            created_at: '2024-01-01T00:00:00Z',
            updated_at: '2024-01-01T00:00:00Z',
          },
        ]),
      ),
      http.get('/api/admin/statistics', () => HttpResponse.json({ total_games: count })),
    );

    render(<AdminDashboardPage />);

    const label = await screen.findByText('Total Games');
    expect(label.nextElementSibling).toHaveTextContent(new RegExp(`^${count}$`));
  });
});
