import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { DndContext } from '@dnd-kit/core';
import { SortableContext } from '@dnd-kit/sortable';
import { SortablePoolCard } from './pool-dnd';
import { usePoolDragSensors } from './use-pool-drag-sensors';
import { PlayStatus } from '@/types';
import type { UserGame, UserGameId } from '@/types';
import { clearGameReturn, getGameReturn } from '@/lib/game-return';

// Render router links as plain anchors with their params filled in.
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    Link: ({
      children,
      to,
      params,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      params?: Record<string, string>;
      [key: string]: unknown;
    }) => (
      <a
        href={Object.entries(params ?? {}).reduce((p, [k, v]) => p.replace(`$${k}`, v), to)}
        {...(props as React.AnchorHTMLAttributes<HTMLAnchorElement>)}
      >
        {children}
      </a>
    ),
  };
});
vi.mock('@/lib/env', () => ({
  config: {
    staticUrl: 'http://localhost:8000',
  },
}));

const game = {
  id: 'ug-1' as UserGameId,
  game: { title: 'Test Game' },
  play_status: PlayStatus.NOT_STARTED,
  hours_played: 0,
  is_loved: false,
  is_wishlisted: false,
  platforms: [],
  tags: [],
} as unknown as UserGame;

function PoolDnd({ children }: { children: React.ReactNode }) {
  return <DndContext sensors={usePoolDragSensors()}>{children}</DndContext>;
}

function renderCard(onAction = vi.fn()) {
  render(
    <PoolDnd>
      <SortableContext items={[game.id]}>
        <SortablePoolCard
          game={game}
          gameReturn={{ to: '/pools/$id', params: { id: 'p1' }, label: 'pool' }}
          actions={<button onClick={onAction}>Promote</button>}
        />
      </SortableContext>
    </PoolDnd>,
  );
  return {
    handle: screen.getByRole('button', { name: 'Move Test Game' }),
    link: screen.getByRole('link', { name: 'Test Game' }),
    action: screen.getByRole('button', { name: 'Promote' }),
  };
}

describe('SortablePoolCard', () => {
  it('keeps the drag handle, the link and the actions as siblings', () => {
    const { handle, link, action } = renderCard();

    for (const [outer, inner] of [
      [handle, link],
      [handle, action],
      [link, handle],
      [link, action],
    ]) {
      expect(outer).not.toContainElement(inner);
    }
    // No other interactive element wraps them (dnd-kit's role="button" lives on the handle).
    expect(screen.getAllByRole('button')).toHaveLength(2);
  });

  it('links to the game and records the pool as where it was opened from', async () => {
    const user = userEvent.setup();
    clearGameReturn();
    const { link } = renderCard();

    expect(link).toHaveAttribute('href', '/games/ug-1');
    await user.click(link);

    expect(getGameReturn()).toEqual({ to: '/pools/$id', params: { id: 'p1' }, label: 'pool' });
  });

  it('runs a card action without opening the game', async () => {
    const user = userEvent.setup();
    clearGameReturn();
    const onAction = vi.fn();
    const { action } = renderCard(onAction);

    await user.click(action);

    expect(onAction).toHaveBeenCalled();
    expect(getGameReturn().to).toBe('/games');
  });
});
