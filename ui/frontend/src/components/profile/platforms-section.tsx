import { useEffect, useId } from 'react';
import { useTranslation } from 'react-i18next';
import { useRouterState } from '@tanstack/react-router';
import { ChevronRight } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { PlatformIcon } from '@/components/ui/platform-icon';
import { Skeleton } from '@/components/ui/skeleton';
import { useAllPlatforms, useChoosePlatforms } from '@/hooks';
import { PLATFORMS_HASH } from '@/lib/platforms-hash';
import { PLATFORM_GROUPS, type Platform, type PlatformGroup } from '@/types/platform';

interface GroupRowProps {
  group: PlatformGroup;
  platforms: Platform[];
  onChoose: (choices: Record<string, boolean>) => void;
}

function GroupRow({ group, platforms, onChoose }: GroupRowProps) {
  const { t } = useTranslation('profile');
  const id = useId();
  const name = t(`platforms.groups.${group}`);
  const on = platforms.filter((p) => p.enabled).length;
  const allOn = on === platforms.length;

  // Only what changes is a choice: the others keep following their default.
  const chooseAll = () =>
    onChoose(
      Object.fromEntries(
        platforms.filter((p) => !p.locked && p.enabled === allOn).map((p) => [p.name, !allOn]),
      ),
    );

  return (
    <Collapsible className="py-1">
      <div className="flex items-center gap-3">
        {/* The label makes the touch target larger than the box. */}
        <label className="-m-2 flex cursor-pointer p-2 has-disabled:cursor-default">
          <Checkbox
            checked={allOn || (on > 0 && 'indeterminate')}
            onCheckedChange={chooseAll}
            disabled={platforms.every((p) => p.locked)}
            aria-label={t('platforms.all', { group: name })}
          />
        </label>
        <CollapsibleTrigger className="group flex min-h-9 flex-1 items-center gap-2 text-left text-sm font-medium">
          <ChevronRight
            className="h-4 w-4 shrink-0 text-muted-foreground transition-transform group-data-[state=open]:rotate-90"
            aria-hidden="true"
          />
          {name}
          <span className="ml-auto text-sm font-normal text-muted-foreground tabular-nums">
            {t('platforms.onOfTotal', { on, total: platforms.length })}
          </span>
        </CollapsibleTrigger>
      </div>
      <CollapsibleContent>
        <ul className="pb-2 pl-7">
          {platforms.map((p) => (
            <li key={p.name} className="flex flex-wrap items-center gap-x-3">
              <label
                htmlFor={`${id}-${p.name}`}
                className="flex min-h-9 cursor-pointer items-center gap-3 text-sm has-disabled:cursor-default"
              >
                <Checkbox
                  id={`${id}-${p.name}`}
                  checked={p.enabled}
                  disabled={p.locked}
                  onCheckedChange={(checked) => onChoose({ [p.name]: checked === true })}
                  aria-describedby={p.locked ? `${id}-${p.name}-locked` : undefined}
                />
                <PlatformIcon platform={p} size="sm" decorative />
                {p.display_name}
              </label>
              {p.locked && (
                <span
                  id={`${id}-${p.name}-locked`}
                  className="ml-auto text-caption text-muted-foreground"
                >
                  {t('platforms.locked')}
                </span>
              )}
            </li>
          ))}
        </ul>
      </CollapsibleContent>
    </Collapsible>
  );
}

/** Which platforms the user is offered where they choose one, by group. */
export function PlatformsSection() {
  const { t } = useTranslation('profile');
  const { data: platforms, isError } = useAllPlatforms();
  const { mutateAsync } = useChoosePlatforms();
  const hash = useRouterState({ select: (s) => s.location.hash });

  // The page's own jump to the hash comes before the card has its height.
  const loaded = !!platforms;
  useEffect(() => {
    if (hash === PLATFORMS_HASH && loaded) {
      document.getElementById(PLATFORMS_HASH)?.scrollIntoView();
    }
  }, [hash, loaded]);

  const choose = (choices: Record<string, boolean>) => {
    mutateAsync(choices).catch((err) => toast.error(errorText(err, t('platforms.saveFailed'))));
  };

  return (
    <Card id={PLATFORMS_HASH}>
      <CardHeader>
        <CardTitle>{t('platforms.title')}</CardTitle>
        <CardDescription>{t('platforms.description')}</CardDescription>
      </CardHeader>
      <CardContent className="divide-y">
        {!platforms && !isError && <Skeleton className="h-64 w-full" />}
        {!platforms && isError && (
          <p className="text-sm text-destructive">{t('platforms.loadFailed')}</p>
        )}
        {platforms &&
          PLATFORM_GROUPS.map((group) => ({
            group,
            platforms: platforms.filter((p) => p.group === group),
          }))
            .filter((row) => row.platforms.length > 0)
            .map((row) => <GroupRow key={row.group} {...row} onChoose={choose} />)}
      </CardContent>
    </Card>
  );
}
