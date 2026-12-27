import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ChoosePlatformsButton } from '@/components/choose-platforms-button';
import { Checkbox } from '@/components/ui/checkbox';
import { PlatformIcon } from '@/components/ui/platform-icon';
import { Skeleton } from '@/components/ui/skeleton';
import { useAllPlatforms } from '@/hooks/use-platforms';
import { offeredPlatforms } from '@/lib/offered-platforms';

interface PlatformListProps {
  /** Names the list. */
  label: string;
  selected: string[];
  onChange: (platforms: string[]) => void;
  disabled?: boolean;
}

/** The platforms to want games on, at least one; those chosen at first on top. */
export function PlatformList({ label, selected, onChange, disabled }: PlatformListProps) {
  const { t } = useTranslation('games');
  const { data: platforms } = useAllPlatforms();
  const [first] = useState(selected);
  if (!platforms) return <Skeleton className="h-48 w-full" />;

  const offered = offeredPlatforms(platforms, [...first, ...selected]);
  const ordered = [
    ...offered.filter((p) => first.includes(p.name)),
    ...offered.filter((p) => !first.includes(p.name)),
  ];
  return (
    <div className="space-y-2">
      <div
        role="group"
        aria-label={label}
        className="max-h-48 overflow-y-auto rounded-md border border-input p-1"
      >
        {ordered.map((p) => (
          <label
            key={p.name}
            className="flex min-h-8 cursor-pointer items-center gap-2 rounded-sm px-2 text-sm hover:bg-accent has-disabled:cursor-default"
          >
            <Checkbox
              checked={selected.includes(p.name)}
              disabled={disabled}
              onCheckedChange={(checked) =>
                onChange(
                  checked === true
                    ? [...selected, p.name]
                    : selected.filter((name) => name !== p.name),
                )
              }
            />
            <PlatformIcon platform={p} size="sm" decorative />
            {p.display_name}
          </label>
        ))}
      </div>
      {selected.length === 0 && (
        <p className="text-sm text-destructive">{t('priceTracking.platforms.none')}</p>
      )}
      <ChoosePlatformsButton />
    </div>
  );
}
