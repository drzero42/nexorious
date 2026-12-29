import type { CurrentGame } from './current-game';
import type { GameDialog } from './use-game-entries';

export type GameStepName =
  | 'status'
  | 'rating'
  | 'pools'
  | 'tags'
  | 'addCopy'
  | 'ownership'
  | 'hours'
  | 'acquired'
  | 'removeCopy';

/** A step of the menu, and what was picked in it so far: a Copy or a platform. */
export interface GameStepAt {
  name: GameStepName;
  picked?: string;
}

export interface StepProps {
  current: CurrentGame;
  /** The Copy or platform picked before, by its id or name. */
  picked?: string;
  /** Picks the Copy or platform to go on with, in a step of its own. */
  onNext: (picked: string) => void;
  /** The item to start on, when the user came back to this step. */
  initialItem: string | null;
  onBack: () => void;
  /** The step's choice is made; the menu closes. */
  onDone: () => void;
  /** The menu closes and gives way to a dialog. */
  onDialog: (dialog: GameDialog) => void;
}
