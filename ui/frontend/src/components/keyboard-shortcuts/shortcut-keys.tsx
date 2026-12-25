import { Fragment } from 'react';
import { cn } from '@/lib/utils';

interface ShortcutKeysProps {
  keys: string[];
  /** What to say between the keys, such as "then". */
  between?: string;
  className?: string;
}

/** The keys of a shortcut, each drawn as a key. */
export function ShortcutKeys({ keys, between, className }: ShortcutKeysProps) {
  return (
    <span className={cn('inline-flex shrink-0 items-center gap-1', className)}>
      {keys.map((key, i) => (
        <Fragment key={key}>
          {i > 0 && between && <span className="text-caption">{between}</span>}
          <kbd className="inline-flex h-5 min-w-5 items-center justify-center rounded-sm border bg-background px-1 font-sans text-xs text-muted-foreground">
            {key}
          </kbd>
        </Fragment>
      ))}
    </span>
  );
}
