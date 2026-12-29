import { isDialogOpen } from './open-dialog';

/**
 * The keyboard focus in a list: the games of the Library, the Wishlist or a
 * Pool, the pools of the Planning page, or a Storefront's Unmatched games. It is
 * the browser's own focus, on what opens a game or pool (`data-list-link`; an
 * Unmatched game's Find match) in its card or row (`data-user-game-id`,
 * `data-pool-id`, `data-unmatched-ids`). They are read from the page, in the
 * order it shows them, so a Pool's sections make one list.
 */

const CARD = '[data-user-game-id], [data-pool-id], [data-unmatched-ids]';
/** What opens over the list and gives the focus back to it. */
const OVERLAY = '[role="dialog"], [role="alertdialog"], [data-radix-popper-content-wrapper]';

export type Direction = 'next' | 'previous' | 'up' | 'down' | 'left' | 'right';

/** What has the focus, and the list around it when it was last seen. */
let held: { id: string; order: string[] } | null = null;
/** What to focus once the list shows it. */
let wanted: string | null = null;

function listLinks(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-list-link]')];
}

function cardOf(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>(CARD);
}

function idOf(element: Element): string {
  const { userGameId, poolId, unmatchedIds } = cardOf(element)?.dataset ?? {};
  return userGameId ?? poolId ?? unmatchedIds ?? '';
}

/**
 * Where a card is among others. An Unmatched game goes by the ids of all its
 * Editions: once one is decided alone, the rest is still the same game.
 */
function indexIn(ids: string[], id: string): number {
  const parts = id.split(' ');
  return ids.findIndex((other) => other.split(' ').some((part) => parts.includes(part)));
}

function focusLink(link: HTMLElement, revealAlways = true): void {
  // Focusing alone reveals the link, which is only the title of a cover.
  link.focus({ preventScroll: true });
  // Only the focused link can match, so this comes after focusing it.
  if (revealAlways || link.matches(':focus-visible'))
    cardOf(link)?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}

/** Where a card's middle is, across. */
function middle(rect: DOMRect): number {
  return rect.left + rect.width / 2;
}

function nearestAcross<T extends { rect: DOMRect }>(cards: T[], to: DOMRect): T | undefined {
  const distance = (card: T) => Math.abs(middle(card.rect) - middle(to));
  return cards.reduce<T | undefined>(
    (best, card) => (best && distance(best) <= distance(card) ? best : card),
    undefined,
  );
}

/**
 * The link beside another as the page lays them out. Cards that overlap in
 * height are one row: in a Pool's queue the first card sits lower than the rest.
 */
function linkBeside(
  links: HTMLElement[],
  from: HTMLElement,
  direction: 'up' | 'down' | 'left' | 'right',
): HTMLElement | undefined {
  const at = cardOf(from)!.getBoundingClientRect();
  const others = links
    .filter((link) => link !== from)
    .map((link) => ({ link, rect: cardOf(link)!.getBoundingClientRect() }));
  const sameRow = (a: DOMRect, b: DOMRect) => a.top < b.bottom - 1 && b.top < a.bottom - 1;

  if (direction === 'left' || direction === 'right') {
    const side = others.filter(
      ({ rect }) =>
        sameRow(rect, at) &&
        (direction === 'left' ? middle(rect) < middle(at) : middle(rect) > middle(at)),
    );
    return nearestAcross(side, at)?.link;
  }

  const beyond =
    direction === 'down'
      ? others.filter(({ rect }) => rect.top >= at.bottom - 1)
      : others.filter(({ rect }) => rect.bottom <= at.top + 1);
  if (beyond.length === 0) return undefined;
  const closest = beyond.reduce((best, card) =>
    (direction === 'down' ? card.rect.top < best.rect.top : card.rect.bottom > best.rect.bottom)
      ? card
      : best,
  );
  return nearestAcross(
    beyond.filter(({ rect }) => sameRow(rect, closest.rect)),
    at,
  )?.link;
}

/**
 * Moves the focus to another game or pool. `next` and `previous` start at the
 * first when none has the focus; the others need the focus on one's link.
 * Returns whether the key was used: one that leads nowhere in the layout is
 * left to scroll the page.
 */
export function moveListFocus(direction: Direction): boolean {
  const links = listLinks();
  const focused = document.activeElement;

  if (direction === 'next' || direction === 'previous') {
    const card = focused && cardOf(focused);
    const at = card ? links.findIndex((link) => cardOf(link) === card) : -1;
    const link = at === -1 ? links[0] : links[at + (direction === 'next' ? 1 : -1)];
    if (link) focusLink(link);
    return links.length > 0;
  }

  const from = links.find((link) => link === focused);
  const link = from && linkBeside(links, from, direction);
  if (link) focusLink(link);
  return !!link;
}

/** Takes the focus off the focused game or pool, if there is one. */
export function dropListFocus(): boolean {
  const focused = document.activeElement;
  if (!(focused instanceof HTMLElement) || !cardOf(focused)) return false;
  held = null;
  focused.blur();
  return true;
}

/** Focuses a game or pool once the list being returned to shows it. */
export function focusInList(id: string): void {
  wanted = id;
}

/** Gives what is wanted the focus, or the focus a game or pool lost to its neighbour. */
function settleFocus(): void {
  if (!wanted && !held) return;
  const links = listLinks();

  const arrived = wanted && links.find((link) => idOf(link) === wanted);
  if (arrived) {
    focusLink(arrived);
    return;
  }
  if (!held || links.length === 0) return;

  const ids = links.map(idOf);
  const focused = document.activeElement;
  if ((focused && focused !== document.body) || isDialogOpen()) {
    // The focus is not lost: keep up with what the list shows around the game.
    const at = indexIn(ids, held.id);
    if (at !== -1) held = { id: ids[at], order: ids };
    return;
  }
  // A game that only moved, such as from a Pool's suggestions to its
  // candidates, keeps the focus.
  let link = links[indexIn(ids, held.id)];
  if (!link) {
    const before = held.order.slice(0, held.order.indexOf(held.id)).reverse();
    const previous = before.find((id) => indexIn(ids, id) !== -1);
    link = links[previous === undefined ? 0 : indexIn(ids, previous) + 1] ?? links.at(-1)!;
  }
  // After a click the focus doesn't show, so the page doesn't move for it.
  focusLink(link, false);
}

/**
 * Looks after the focus while a list is open: the game or pool returned to gets
 * it, and when the one that has it leaves the list, the next one does, or the
 * one before it if it was the last. Returns what stops it.
 */
export function keepListFocus(): () => void {
  const onFocusIn = ({ target }: Event) => {
    if (!(target instanceof Element)) return;
    const id = idOf(target);
    if (id) held = { id, order: listLinks().map(idOf) };
    else if (target.closest(OVERLAY)) return;
    else held = null;
    wanted = null;
  };
  // A click on nothing takes the focus away without giving it to anything.
  const onPointerDown = ({ target }: Event) => {
    if (!(target instanceof Element) || cardOf(target)) return;
    if (target.closest(OVERLAY) || isDialogOpen()) return;
    held = null;
    wanted = null;
  };
  const observer = new MutationObserver(settleFocus);
  observer.observe(document.body, { childList: true, subtree: true });
  document.addEventListener('focusin', onFocusIn);
  document.addEventListener('pointerdown', onPointerDown, true);
  settleFocus();
  return () => {
    observer.disconnect();
    document.removeEventListener('focusin', onFocusIn);
    document.removeEventListener('pointerdown', onPointerDown, true);
    held = null;
  };
}

/** Forgets what to focus: the user went elsewhere than to its list. */
export function forgetWanted(): void {
  wanted = null;
}
