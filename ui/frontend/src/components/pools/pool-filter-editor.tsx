import { useStatusLabels } from '@/hooks/use-status-labels';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Checkbox } from '@/components/ui/checkbox';
import { MultiSelectFilter } from '@/components/ui/multi-select-filter';
import { Plus, Trash2, Loader2 } from 'lucide-react';
import {
  useUpdatePool,
  useAllPlatforms,
  useAllStorefronts,
  useFilterOptions,
  useAllTags,
} from '@/hooks';
import { offeredPlatforms, offeredStorefronts } from '@/lib/offered-platforms';
import { sanitizeFilter, isValidFilter } from '@/lib/pool-filter';
import { invalidAchievementFacet, withoutAchievementFacets } from '@/lib/achievements';
import { AchievementFilterSection } from '@/components/achievement-filter-section';
import { PLAY_STATUSES } from '@/lib/play-status';
import { errorText } from '@/api/error-text';
import type { FilterCard, PoolFilter } from '@/types';

interface PoolFilterEditorProps {
  poolId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initialFilter: PoolFilter | null;
}

function emptyCard(): FilterCard {
  return {};
}

interface PoolFilterBodyProps {
  poolId: string;
  initialFilter: PoolFilter | null;
  onOpenChange: (open: boolean) => void;
}

/** Inner form — mounted fresh on each open via `key`, so useState initializers
 *  act as the reset mechanism without needing a setState-in-effect. */
function PoolFilterBody({ poolId, initialFilter, onOpenChange }: PoolFilterBodyProps) {
  const { t } = useTranslation(['collections', 'common', 'games']);
  const updatePool = useUpdatePool();
  const { data: platforms } = useAllPlatforms();
  const { data: storefronts } = useAllStorefronts();
  const { data: options } = useFilterOptions();
  const { data: tags } = useAllTags();
  const { playStatusLabel } = useStatusLabels();

  const playStatusOpts = PLAY_STATUSES.map((s) => ({ value: s, label: playStatusLabel(s) }));

  const [cards, setCards] = useState<FilterCard[]>(
    initialFilter?.filters.length ? initialFilter.filters : [emptyCard()],
  );

  const updateCard = (idx: number, patch: Partial<FilterCard>) => {
    setCards((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)));
  };

  const platformOpts = (selected?: string[]) =>
    offeredPlatforms(platforms ?? [], selected).map((p) => ({
      value: p.name,
      label: p.display_name ?? p.name,
    }));
  const storefrontOpts = (selected?: string[]) =>
    offeredStorefronts(storefronts ?? [], platforms ?? [], selected).map((s) => ({
      value: s.name,
      label: s.display_name ?? s.name,
    }));
  const genreOpts = (options?.genres ?? []).map((g) => ({ value: g, label: g }));
  const themeOpts = (options?.themes ?? []).map((th) => ({ value: th, label: th }));
  const modeOpts = (options?.gameModes ?? []).map((m) => ({ value: m, label: m }));
  const perspectiveOpts = (options?.playerPerspectives ?? []).map((p) => ({ value: p, label: p }));
  const tagOpts = (tags ?? []).map((tag) => ({ value: tag.id, label: tag.name }));

  const handleSave = async () => {
    if (cards.some((c) => invalidAchievementFacet(c) != null)) {
      toast.error(t('filters.achievements.invalid', { ns: 'games' }));
      return;
    }
    const filter = sanitizeFilter({ filters: cards });
    if (!isValidFilter(filter)) {
      toast.error(t('poolFilter.needsFacet'));
      return;
    }
    try {
      await updatePool.mutateAsync({ id: poolId, data: { filter } });
      toast.success(t('poolFilter.saved'));
      onOpenChange(false);
    } catch (err) {
      toast.error(errorText(err, t('poolFilter.saveFailed')));
    }
  };

  const handleClear = async () => {
    try {
      await updatePool.mutateAsync({ id: poolId, data: { filter: null } });
      toast.success(t('poolFilter.cleared'));
      onOpenChange(false);
    } catch (err) {
      toast.error(errorText(err, t('poolFilter.clearFailed')));
    }
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('poolFilter.title')}</DialogTitle>
        <DialogDescription>{t('poolFilter.description')}</DialogDescription>
      </DialogHeader>

      <div className="space-y-4 py-2">
        {cards.map((card, idx) => (
          <div key={idx} className="space-y-3 rounded-md border p-3">
            <div className="flex items-center justify-between">
              <span className="text-sm font-medium">
                {t('poolFilter.card', { number: idx + 1 })}
              </span>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setCards((prev) => prev.filter((_, i) => i !== idx))}
                disabled={cards.length === 1}
                aria-label={t('poolFilter.removeCard')}
              >
                <Trash2 className="h-4 w-4 text-destructive" />
              </Button>
            </div>

            <div className="grid grid-cols-2 gap-2">
              <MultiSelectFilter
                label={t('poolFilter.facet.genre')}
                options={genreOpts}
                selected={card.genre ?? []}
                onChange={(v) => updateCard(idx, { genre: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.theme')}
                options={themeOpts}
                selected={card.theme ?? []}
                onChange={(v) => updateCard(idx, { theme: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.platform')}
                options={platformOpts(card.platform)}
                selected={card.platform ?? []}
                onChange={(v) => updateCard(idx, { platform: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.storefront')}
                options={storefrontOpts(card.storefront)}
                selected={card.storefront ?? []}
                onChange={(v) => updateCard(idx, { storefront: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.gameMode')}
                options={modeOpts}
                selected={card.game_mode ?? []}
                onChange={(v) => updateCard(idx, { game_mode: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.perspective')}
                options={perspectiveOpts}
                selected={card.player_perspective ?? []}
                onChange={(v) => updateCard(idx, { player_perspective: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.tag')}
                options={tagOpts}
                selected={card.tag ?? []}
                onChange={(v) => updateCard(idx, { tag: v })}
              />
              <MultiSelectFilter
                label={t('poolFilter.facet.playStatus')}
                options={playStatusOpts}
                selected={card.play_status ?? []}
                onChange={(v) => updateCard(idx, { play_status: v })}
              />
            </div>

            <div className="grid grid-cols-2 gap-2">
              <div className="space-y-1">
                <Label className="text-xs">{t('poolFilter.ratingMin')}</Label>
                <Input
                  type="number"
                  value={card.rating_min ?? ''}
                  onChange={(e) =>
                    updateCard(idx, {
                      rating_min: e.target.value === '' ? undefined : Number(e.target.value),
                    })
                  }
                />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">{t('poolFilter.ratingMax')}</Label>
                <Input
                  type="number"
                  value={card.rating_max ?? ''}
                  onChange={(e) =>
                    updateCard(idx, {
                      rating_max: e.target.value === '' ? undefined : Number(e.target.value),
                    })
                  }
                />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">{t('poolFilter.timeToBeatMin')}</Label>
                <Input
                  type="number"
                  value={card.time_to_beat_min ?? ''}
                  onChange={(e) =>
                    updateCard(idx, {
                      time_to_beat_min: e.target.value === '' ? undefined : Number(e.target.value),
                    })
                  }
                />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">{t('poolFilter.timeToBeatMax')}</Label>
                <Input
                  type="number"
                  value={card.time_to_beat_max ?? ''}
                  onChange={(e) =>
                    updateCard(idx, {
                      time_to_beat_max: e.target.value === '' ? undefined : Number(e.target.value),
                    })
                  }
                />
              </div>
            </div>

            <AchievementFilterSection
              idPrefix={`card-${idx}`}
              value={card}
              onChange={(achievements) =>
                setCards((prev) =>
                  prev.map((c, i) =>
                    i === idx ? { ...withoutAchievementFacets(c), ...achievements } : c,
                  ),
                )
              }
            />

            <div className="flex items-center gap-2">
              <Checkbox
                id={`loved-${idx}`}
                checked={card.is_loved === true}
                onCheckedChange={(v) =>
                  updateCard(idx, { is_loved: v === true ? true : undefined })
                }
              />
              <Label htmlFor={`loved-${idx}`}>{t('poolFilter.lovedOnly')}</Label>
            </div>
          </div>
        ))}

        <Button
          variant="outline"
          size="sm"
          onClick={() => setCards((prev) => [...prev, emptyCard()])}
        >
          <Plus className="mr-1 h-4 w-4" /> {t('poolFilter.addCard')}
        </Button>
      </div>

      <DialogFooter className="flex items-center justify-between">
        <Button variant="ghost" onClick={handleClear} disabled={updatePool.isPending}>
          {t('poolFilter.clear')}
        </Button>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button onClick={handleSave} disabled={updatePool.isPending}>
            {updatePool.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
            {t('poolFilter.save')}
          </Button>
        </div>
      </DialogFooter>
    </>
  );
}

export function PoolFilterEditor({
  poolId,
  open,
  onOpenChange,
  initialFilter,
}: PoolFilterEditorProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] max-w-2xl overflow-y-auto">
        {open && (
          <PoolFilterBody
            key={`${poolId}-${String(initialFilter != null)}`}
            poolId={poolId}
            initialFilter={initialFilter}
            onOpenChange={onOpenChange}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
