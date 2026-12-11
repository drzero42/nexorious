import { useStatusLabels } from '@/hooks/use-status-labels';
import * as React from 'react';
import * as ProgressPrimitive from '@radix-ui/react-progress';
import { useTranslation } from 'react-i18next';
import { cn } from '@/lib/utils';
import { PlayStatus } from '@/types';
import { statusColor } from '@/lib/play-status';
import { StatusIcon } from '@/components/games/status-label';

interface StatusProgressProps {
  status: PlayStatus;
  count: number;
  total: number;
  showDescription?: boolean;
  className?: string;
}

export function StatusProgress({
  status,
  count,
  total,
  showDescription = false,
  className,
}: StatusProgressProps) {
  const { t } = useTranslation('games');
  const { playStatusLabel } = useStatusLabels();
  const percentage = total > 0 ? (count / total) * 100 : 0;
  const color = statusColor(status);
  const label = playStatusLabel(status);
  const description = t(`dashboard.statusDescription.${status}`);

  return (
    <div className={cn('space-y-2', className)}>
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <StatusIcon status={status} className="h-4 w-4" />
          <div>
            <span className="font-medium text-foreground">{label}</span>
            <span className="ml-2 text-sm text-muted-foreground">
              {t('dashboard.statusCount', { count })}
            </span>
          </div>
        </div>
        <span className="text-sm text-muted-foreground">
          {t('dashboard.percent', { value: percentage.toFixed(1) })}
        </span>
      </div>
      <ProgressPrimitive.Root
        className="relative h-2 w-full overflow-hidden rounded-sm bg-muted"
        value={percentage}
      >
        <ProgressPrimitive.Indicator
          className="h-full transition-all"
          style={{ width: `${percentage}%`, backgroundColor: color }}
        />
      </ProgressPrimitive.Root>
      {showDescription && <p className="text-xs text-muted-foreground">{description}</p>}
    </div>
  );
}
