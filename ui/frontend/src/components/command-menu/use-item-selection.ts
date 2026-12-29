import { useState } from 'react';

/**
 * Which item of the menu is selected, among the ids listed: the one the user
 * moved to, or else the first, so items that arrive above it take the
 * selection. `initial` is the one selected to start with.
 */
export function useItemSelection(ids: string[], initial: string | null = null) {
  const [movedTo, setMovedTo] = useState<string | null>(initial);
  const first = ids[0] ?? '';
  return {
    first,
    selected: movedTo !== null && ids.includes(movedTo) ? movedTo : first,
    select: (id: string) => setMovedTo(id === first ? null : id),
    selectFirst: () => setMovedTo(null),
  };
}
