import { Trophy } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Progress } from '@/components/ui/progress';
import { achievementPercent, formatAchievementProgress } from '@/lib/achievements';
import { cn } from '@/lib/utils';
import type { AchievementProgress } from '@/types';

/** The bare "5/10", which screen readers hear as "5 of 10 achievements". */
export function AchievementCountText({ progress }: { progress: AchievementProgress }) {
  const { t } = useTranslation('games');
  return (
    <>
      <span aria-hidden="true">{formatAchievementProgress(progress)}</span>
      <span className="sr-only">
        {t('achievementProgress.count', { unlocked: progress.unlocked, count: progress.total })}
      </span>
    </>
  );
}

/**
 * Achievement progress as a count that stands out at 100%. The trophy is
 * always an outline: a filled one would read as the Mastered play status.
 */
export function AchievementCount({
  progress,
  showTrophy = true,
}: {
  progress: AchievementProgress;
  showTrophy?: boolean;
}) {
  const complete = achievementPercent(progress) === 100;
  return (
    // relative keeps the sr-only text inside a scrolling table.
    <span
      className={cn(
        'relative inline-flex items-center gap-1',
        complete && 'font-medium text-success',
      )}
    >
      {showTrophy && <Trophy className="h-3 w-3" aria-hidden="true" />}
      <AchievementCountText progress={progress} />
    </span>
  );
}

/** Achievement progress as a short bar. */
export function AchievementBar({
  progress,
  className,
}: {
  progress: AchievementProgress;
  className?: string;
}) {
  const { t } = useTranslation('games');
  return (
    <Progress
      value={achievementPercent(progress)}
      aria-label={t('achievementProgress.label')}
      className={cn('w-16 shrink-0', className)}
    />
  );
}
