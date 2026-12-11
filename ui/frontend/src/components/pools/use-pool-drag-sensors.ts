import { sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import { KeyboardSensor, PointerSensor, TouchSensor, useSensor, useSensors } from '@dnd-kit/core';

/**
 * The sensors for a pool's DndContext. A pointer needs a small move to start a
 * drag (so a click still opens the game); touch needs a brief press-and-hold
 * (so a quick swipe still scrolls the page); the keyboard drags from a card's
 * handle with Space or Enter, then the arrow keys.
 */
export function usePoolDragSensors() {
  return useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
}
