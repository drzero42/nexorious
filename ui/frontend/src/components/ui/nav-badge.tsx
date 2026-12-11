import { cn } from '@/lib/utils';

interface NavBadgeProps {
  count: number;
  /** `error` for counts of failures; review counts stay neutral. */
  variant?: 'neutral' | 'error';
  onClick?: (e: React.MouseEvent) => void;
  className?: string;
}

export function NavBadge({ count, variant = 'neutral', onClick, className }: NavBadgeProps) {
  if (count <= 0) return null;

  const displayCount = count > 99 ? '99+' : count.toString();

  const handleClick = (e: React.MouseEvent) => {
    if (onClick) {
      e.stopPropagation();
      e.preventDefault();
      onClick(e);
    }
  };

  return (
    <span
      onClick={handleClick}
      className={cn(
        'inline-flex h-5 min-w-5 items-center justify-center rounded-sm px-1.5 text-caption font-medium tabular-nums',
        variant === 'error'
          ? 'bg-destructive text-destructive-foreground'
          : 'bg-sidebar-count text-sidebar-foreground',
        onClick && 'cursor-pointer hover:brightness-125',
        className,
      )}
    >
      {displayCount}
    </span>
  );
}
