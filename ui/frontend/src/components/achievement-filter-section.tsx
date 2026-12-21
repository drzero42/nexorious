import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
  ACHIEVEMENT_PRESETS,
  achievementFacetsActive,
  invalidAchievementFacet,
  matchingPreset,
  pickAchievementFacets,
  type AchievementFacets,
} from '@/lib/achievements';

type RangeKey = Exclude<keyof AchievementFacets, 'has_achievements'>;

// The four range inputs in display order, with their catalog label and step.
const RANGES: {
  key: RangeKey;
  label: 'missingMin' | 'missingMax' | 'pctMin' | 'pctMax';
  step: string;
  max?: number;
}[] = [
  { key: 'achievements_missing_min', label: 'missingMin', step: '1' },
  { key: 'achievements_missing_max', label: 'missingMax', step: '1' },
  { key: 'achievement_pct_min', label: 'pctMin', step: 'any', max: 100 },
  { key: 'achievement_pct_max', label: 'pctMax', step: 'any', max: 100 },
];

export interface AchievementFilterSectionProps {
  value: AchievementFacets;
  onChange: (value: AchievementFacets) => void;
  /** Makes the section's element ids unique where it appears more than once. */
  idPrefix: string;
}

/**
 * The Achievements filter of the library and of a pool card: shortcuts that
 * fill it in, the two ranges and "Has achievement data". The value holds only
 * the achievement facets, under the API's names.
 */
export function AchievementFilterSection({
  value,
  onChange,
  idPrefix,
}: AchievementFilterSectionProps) {
  const { t } = useTranslation('games');
  const current = pickAchievementFacets(value);
  const { has_achievements: hasData, ...ranges } = current;
  const rangeSet = achievementFacetsActive(ranges);
  const preset = matchingPreset(current);
  const invalid = invalidAchievementFacet(current) != null;

  const setRange = (key: RangeKey, raw: string) => {
    const next = { ...current };
    if (raw === '' || Number.isNaN(Number(raw))) delete next[key];
    else next[key] = Number(raw);
    onChange(next);
  };

  return (
    <fieldset className="space-y-3">
      <legend className="mb-2 text-sm font-medium">{t('filters.achievements.title')}</legend>

      <div
        role="group"
        aria-label={t('filters.achievements.presets')}
        className="flex flex-wrap gap-2"
      >
        {ACHIEVEMENT_PRESETS.map((p) => (
          <Button
            key={p.id}
            type="button"
            size="sm"
            variant={preset?.id === p.id ? 'secondary' : 'outline'}
            aria-pressed={preset?.id === p.id}
            onClick={() => onChange({ ...p.facets })}
          >
            {t(`filters.achievements.preset.${p.id}`)}
          </Button>
        ))}
      </div>

      <div className="grid grid-cols-2 gap-2">
        {RANGES.map((r) => (
          <div key={r.key} className="space-y-1">
            <Label htmlFor={`${idPrefix}-${r.key}`} className="text-xs">
              {t(`filters.achievements.${r.label}`)}
            </Label>
            <Input
              id={`${idPrefix}-${r.key}`}
              type="number"
              inputMode="decimal"
              min={0}
              max={r.max}
              step={r.step}
              value={current[r.key] ?? ''}
              aria-invalid={invalid || undefined}
              onChange={(e) => setRange(r.key, e.target.value)}
            />
          </div>
        ))}
      </div>
      {invalid && (
        <p role="alert" className="text-body-sm text-destructive">
          {t('filters.achievements.invalid')}
        </p>
      )}

      <div className="flex items-start gap-2">
        <Checkbox
          id={`${idPrefix}-has-achievements`}
          checked={hasData === true || rangeSet}
          disabled={rangeSet}
          onCheckedChange={(checked) =>
            onChange(checked === true ? { ...current, has_achievements: true } : ranges)
          }
          aria-describedby={`${idPrefix}-has-achievements-hint`}
        />
        <div className="space-y-1">
          <Label htmlFor={`${idPrefix}-has-achievements`}>
            {t('filters.achievements.hasData')}
          </Label>
          <p
            id={`${idPrefix}-has-achievements-hint`}
            className="text-body-sm text-muted-foreground"
          >
            {t('filters.achievements.hasDataHint')}
          </p>
        </div>
      </div>
    </fieldset>
  );
}
