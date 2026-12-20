import {
  Archive,
  Check,
  CircleDashed,
  Crown,
  EyeOff,
  Play,
  RotateCcw,
  Trophy,
  X,
  type LucideIcon,
} from 'lucide-react';
import { useStatusLabels } from '@/hooks/use-status-labels';
import { statusColor, statusTokens } from '@/lib/play-status';
import { cn } from '@/lib/utils';
import { PlayStatus } from '@/types';

const statusIcons: Record<PlayStatus, LucideIcon> = {
  [PlayStatus.NOT_STARTED]: CircleDashed,
  [PlayStatus.IN_PROGRESS]: Play,
  [PlayStatus.COMPLETED]: Check,
  [PlayStatus.MASTERED]: Trophy,
  [PlayStatus.DOMINATED]: Crown,
  [PlayStatus.SHELVED]: Archive,
  [PlayStatus.DROPPED]: X,
  [PlayStatus.NOT_INTERESTED]: EyeOff,
  [PlayStatus.REPLAY]: RotateCcw,
};

/** The icon of a play status in its colour; decorative, so pair it with text. */
function StatusIcon({ status, className }: { status: PlayStatus; className?: string }) {
  const Icon = statusIcons[status];
  if (!Icon) return null;
  return (
    <Icon
      className={cn('h-3.5 w-3.5 shrink-0', className)}
      style={{ color: statusColor(status) }}
      aria-hidden="true"
    />
  );
}

interface StatusLabelProps {
  status: PlayStatus;
  /** `chip` sits on a tinted fill and never wraps; for tables and dense rows. */
  variant?: 'plain' | 'chip';
  className?: string;
}

/**
 * A play status as icon and label in the status colour. Status is never shown
 * by colour alone: the label is always there.
 */
export function StatusLabel({ status, variant = 'plain', className }: StatusLabelProps) {
  const { playStatusLabel } = useStatusLabels();
  if (!statusTokens[status]) return null;
  const color = statusColor(status);
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 text-body-sm font-medium',
        variant === 'chip' && 'whitespace-nowrap rounded-sm px-1.5 py-0.5',
        className,
      )}
      style={{
        color,
        ...(variant === 'chip' && {
          backgroundColor: `color-mix(in oklab, ${color} 12%, var(--card))`,
        }),
      }}
    >
      <StatusIcon status={status} />
      {playStatusLabel(status)}
    </span>
  );
}
