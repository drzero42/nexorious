import { describe, it, expect } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { server } from '@/test/mocks/server';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { Route } from './tags';

const API_URL = '/api';

const rpg = {
  id: 'tag-1',
  user_id: 'u1',
  name: 'RPG',
  color: '#ff0000',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  game_count: 2,
};

// One dialog creates and edits a tag; what it sends depends on how it opened.
describe('tag dialog', () => {
  it('edits the chosen tag, then creates a new one from an empty form', async () => {
    const sent: Array<{ method: string; url: string; body: unknown }> = [];
    server.use(
      http.get(`${API_URL}/tags`, () => HttpResponse.json([rpg])),
      http.put(`${API_URL}/tags/tag-1`, async ({ request }) => {
        sent.push({ method: 'PUT', url: request.url, body: await request.json() });
        return HttpResponse.json({ ...rpg, name: 'Role-playing' });
      }),
      http.post(`${API_URL}/tags`, async ({ request }) => {
        sent.push({ method: 'POST', url: request.url, body: await request.json() });
        return HttpResponse.json({ ...rpg, id: 'tag-2', name: 'Action' });
      }),
    );
    const user = userEvent.setup();
    const Page = Route.options.component as React.ComponentType;
    render(<Page />);

    await user.click(await screen.findByRole('button', { name: 'Edit' }));
    let dialog = screen.getByRole('dialog', { name: 'Edit Tag' });
    const name = within(dialog).getByLabelText('Name *');
    expect(name).toHaveValue('RPG');
    await user.clear(name);
    await user.type(name, 'Role-playing');
    await user.click(within(dialog).getByRole('button', { name: 'Update Tag' }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Tag updated successfully'));

    await user.click(screen.getAllByRole('button', { name: 'Create Tag' })[0]);
    dialog = await screen.findByRole('dialog', { name: 'Create New Tag' });
    expect(within(dialog).getByLabelText('Name *')).toHaveValue('');
    await user.type(within(dialog).getByLabelText('Name *'), 'Action');
    await user.click(within(dialog).getByRole('button', { name: 'Create Tag' }));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Tag created successfully'));

    expect(sent.map((r) => r.method)).toEqual(['PUT', 'POST']);
    expect(sent[0].body).toMatchObject({ name: 'Role-playing', color: '#ff0000' });
    expect(sent[1].body).toMatchObject({ name: 'Action' });
  });
});
