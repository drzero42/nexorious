import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import userEvent from '@testing-library/user-event';
import { toast } from 'sonner';
import { render, screen, waitFor } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import type { UserGame } from '@/types';
import { ChangeCoverDialog } from './change-cover-dialog';

vi.mock('sonner', () => ({ toast: { error: vi.fn(), success: vi.fn() } }));

const COVER_URL = '*/api/user-games/ug-1/cover';

function gameWith(cover_source: UserGame['cover_source'], cover_art_url?: string): UserGame {
  return { id: 'ug-1', cover_source, game: { id: 1, title: 'Hades', cover_art_url } } as UserGame;
}

function image(size = 3): File {
  return new File([new Uint8Array(size)], 'cover.png', { type: 'image/png' });
}

async function open(game: UserGame) {
  const user = userEvent.setup();
  render(<ChangeCoverDialog game={game} />);
  await user.click(screen.getByRole('button', { name: 'Change cover' }));
  await screen.findByRole('dialog');
  return user;
}

describe('ChangeCoverDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // jsdom has neither.
    URL.createObjectURL = vi.fn(() => 'blob:preview');
    URL.revokeObjectURL = vi.fn();
  });
  afterEach(() => vi.restoreAllMocks());

  it('previews the chosen image, saves it at once and closes', async () => {
    let saved = 0;
    server.use(
      http.put(COVER_URL, () => {
        saved++;
        return HttpResponse.json(gameWith('custom', '/api/user-games/ug-1/cover/a.jpg'));
      }),
    );
    const user = await open(gameWith('igdb', '/static/cover_art/1.jpg'));
    const save = screen.getByRole('button', { name: 'Save' });
    expect(save).toBeDisabled();
    expect(screen.getByRole('img', { name: 'Hades' })).toHaveAttribute(
      'src',
      '/static/cover_art/1.jpg',
    );

    await user.upload(screen.getByLabelText('Image file'), image());
    expect(screen.getByRole('img', { name: 'Hades' })).toHaveAttribute('src', 'blob:preview');
    expect(saved).toBe(0);

    await user.click(save);
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(saved).toBe(1);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:preview');
  });

  it('keeps the dialog open and says why when the server refuses the image', async () => {
    server.use(
      http.put(COVER_URL, () =>
        HttpResponse.json({ message: 'x', code: 'animated_cover_image' }, { status: 400 }),
      ),
    );
    const user = await open(gameWith('none'));
    await user.upload(screen.getByLabelText('Image file'), image());
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'Animated images are not supported. Choose a still JPEG, PNG or WebP image.',
      ),
    );
    expect(screen.getByRole('dialog')).toBeInTheDocument();
  });

  it('refuses a file over 10 MB without sending it', async () => {
    const user = await open(gameWith('igdb'));
    await user.upload(screen.getByLabelText('Image file'), image(10 * 1024 * 1024 + 1));
    expect(toast.error).toHaveBeenCalledWith('The file is too large (max 10 MB).');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('removes a custom cover, and offers that only when there is one', async () => {
    const removed = vi.fn();
    server.use(
      http.delete(COVER_URL, () => {
        removed();
        return HttpResponse.json(gameWith('igdb', '/static/cover_art/1.jpg'));
      }),
    );
    const user = await open(gameWith('custom', '/api/user-games/ug-1/cover/a.jpg'));
    await user.click(screen.getByRole('button', { name: 'Remove custom cover' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(removed).toHaveBeenCalledOnce();
  });

  it('offers no removal for an IGDB cover', async () => {
    await open(gameWith('igdb', '/static/cover_art/1.jpg'));
    expect(screen.queryByRole('button', { name: 'Remove custom cover' })).not.toBeInTheDocument();
  });
});
