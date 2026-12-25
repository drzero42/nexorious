import { useState, useMemo } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Checkbox } from '@/components/ui/checkbox';
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select';
import { StarRating } from '@/components/ui/star-rating';
import { NotesEditor } from '@/components/ui/notes-editor';
import { PlatformSelector, type PlatformSelection } from '@/components/ui/platform-selector';
import { TagSelector } from '@/components/ui/tag-selector';
import { Skeleton } from '@/components/ui/skeleton';
import {
  useUpdateUserGame,
  useAddPlatformToUserGame,
  useRemovePlatformFromUserGame,
  useUpdatePlatformAssociation,
  useReplaceUserGameTags,
  useAllPlatforms,
  useAllTags,
  useCreateTag,
  useSyncConfig,
} from '@/hooks';
import { SyncStorefront, SyncFrequency } from '@/types/sync';
import { useSaveShortcut } from '@/hooks/use-save-shortcut';
import { commandKey } from '@/lib/command-key';
import { formatHoursPlayed, toDateInputValue } from '@/lib/game-utils';
import { storedIgdbPlatformIds } from '@/lib/igdb-platforms';
import { planPlatformChanges, type PlatformDetailState } from './platform-reconcile';
import { PlatformDetailFields } from './platform-detail-fields';
import { PlayStatusSelectItems } from '@/components/status-select-items';
import { PlayStatus, OwnershipStatus } from '@/types';
import type { Tag, UserGame } from '@/types';
import { ArrowLeft, Save, Loader2, Heart } from 'lucide-react';
import { PageHeader } from '@/components/layout/page-header';

export interface GameEditFormProps {
  game: UserGame;
}

export function GameEditForm({ game }: GameEditFormProps) {
  const { t } = useTranslation('games');
  const navigate = useNavigate();

  // Form state
  const [playStatus, setPlayStatus] = useState<PlayStatus>(game.play_status);
  const [personalRating, setPersonalRating] = useState<number | null>(game.personal_rating ?? null);
  const [isLoved, setIsLoved] = useState(game.is_loved);
  const [platformPlaytimes, setPlatformPlaytimes] = useState<Record<string, number>>(
    Object.fromEntries(game.platforms.map((p) => [p.id, p.hours_played])),
  );
  const [platformOwnership, setPlatformOwnership] = useState<
    Record<
      string,
      {
        ownershipStatus: OwnershipStatus;
        acquiredDate: string;
      }
    >
  >(
    Object.fromEntries(
      game.platforms.map((p) => [
        p.id,
        {
          ownershipStatus: p.ownership_status,
          acquiredDate: toDateInputValue(p.acquired_date),
        },
      ]),
    ),
  );
  const [personalNotes, setPersonalNotes] = useState(game.personal_notes ?? '');
  const [selectedTagIds, setSelectedTagIds] = useState<string[]>(
    game.tags?.map((tag) => tag.id) ?? [],
  );
  const [createdTags, setCreatedTags] = useState<Tag[]>([]);
  const [selectedPlatforms, setSelectedPlatforms] = useState<PlatformSelection[]>(
    game.platforms
      .filter((p) => p.platform)
      .map((p) => ({
        key: p.id,
        id: p.id,
        platform: p.platform!,
        storefront: p.storefront,
      })),
  );

  // Data fetching
  const { data: platforms = [], isLoading: platformsLoading } = useAllPlatforms();
  const { data: tags = [], isLoading: tagsLoading } = useAllTags();
  const { data: steamSyncConfig } = useSyncConfig(SyncStorefront.STEAM);

  // Check if Steam sync is enabled (non-manual frequency when configured)
  const isSteamSyncEnabled =
    steamSyncConfig?.connected && steamSyncConfig?.frequency !== SyncFrequency.MANUAL;

  // Mutations
  const updateGame = useUpdateUserGame();
  const addPlatform = useAddPlatformToUserGame();
  const removePlatform = useRemovePlatformFromUserGame();
  const updatePlatformAssoc = useUpdatePlatformAssociation();
  const replaceTags = useReplaceUserGameTags();
  const createTag = useCreateTag();

  const isSaving =
    updateGame.isPending ||
    addPlatform.isPending ||
    removePlatform.isPending ||
    updatePlatformAssoc.isPending ||
    replaceTags.isPending;

  const igdbPlatformIds = useMemo(
    () => storedIgdbPlatformIds(game.game.igdb_platform_ids),
    [game.game.igdb_platform_ids],
  );

  // Selections that have a platform chosen (blank rows from "Add platform" are
  // ignored until the user picks a platform).
  const activeSelections = useMemo(
    () => selectedPlatforms.filter((s) => s.platform),
    [selectedPlatforms],
  );

  // Per-row detail state resolved for one selection: edited value, else the
  // persisted row's value, else a sensible default for a brand-new row.
  const detailFor = (s: PlatformSelection) => {
    const persisted = game.platforms.find((p) => p.id === s.id);
    const ownership = platformOwnership[s.key];
    return {
      hoursPlayed: platformPlaytimes[s.key] ?? persisted?.hours_played ?? 0,
      ownershipStatus:
        ownership?.ownershipStatus ?? persisted?.ownership_status ?? OwnershipStatus.OWNED,
      acquiredDate: ownership?.acquiredDate ?? toDateInputValue(persisted?.acquired_date),
    };
  };

  // Total hours = sum of the per-platform playtime across the selected rows, kept
  // live so in-progress edits (and newly-added rows) are reflected.
  const totalHoursPlayed = useMemo(
    () => activeSelections.reduce((sum, s) => sum + detailFor(s).hoursPlayed, 0),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [activeSelections, platformPlaytimes],
  );

  const allTags = useMemo(() => {
    const byId = new Map<string, Tag>();
    for (const tag of tags) byId.set(tag.id, tag);
    for (const tag of createdTags) byId.set(tag.id, tag);
    return [...byId.values()];
  }, [tags, createdTags]);
  const tagNameById = useMemo(() => new Map(allTags.map((tag) => [tag.id, tag.name])), [allTags]);

  const handleSave = async () => {
    try {
      // 1. Update basic game properties (no longer updating hours_played or ownership - it's per platform now)
      await updateGame.mutateAsync({
        id: game.id,
        data: {
          playStatus,
          personalRating,
          isLoved,
          personalNotes: personalNotes || undefined,
        },
      });

      // 2. Reconcile platform associations by row identity. Details are keyed by
      //    the row `key` (present on both persisted and newly-added rows).
      const details: Record<string, PlatformDetailState> = {};
      for (const s of activeSelections) {
        details[s.key] = detailFor(s);
      }

      const { adds, removes, updates } = planPlatformChanges(
        game.platforms,
        activeSelections,
        details,
      );

      for (const add of adds) {
        await addPlatform.mutateAsync({
          userGameId: game.id,
          data: {
            platform: add.platform,
            storefront: add.storefront,
            hoursPlayed: add.hoursPlayed,
            ownershipStatus: add.ownershipStatus,
            acquiredDate: add.acquiredDate,
          },
        });
      }

      for (const remove of removes) {
        await removePlatform.mutateAsync({
          userGameId: game.id,
          platformAssociationId: remove.id,
        });
      }

      for (const update of updates) {
        await updatePlatformAssoc.mutateAsync({
          userGameId: game.id,
          platformAssociationId: update.id,
          data: {
            platform: update.platform,
            storefront: update.storefront,
            hoursPlayed: update.hoursPlayed,
            ownershipStatus: update.ownershipStatus,
            acquiredDate: update.acquiredDate,
          },
        });
      }

      // 3. Replace the full tag set (resolved by name on the backend).
      const tagNames = selectedTagIds
        .map((id) => tagNameById.get(id))
        .filter((name): name is string => name !== undefined);
      await replaceTags.mutateAsync({ userGameId: game.id, tags: tagNames });

      toast.success(t('edit.updated'));
      navigate({ to: `/games/${game.id}` });
    } catch (error) {
      console.error('Failed to update game:', error);
      toast.error(t('edit.updateFailed'));
    }
  };

  useSaveShortcut(() => void handleSave(), isSaving);

  const handleCreateTag = async (name: string) => {
    try {
      const created = await createTag.mutateAsync({ name });
      setCreatedTags((prev) => [...prev, created]);
      setSelectedTagIds((prev) => [...prev, created.id]);
      toast.success(t('edit.tagCreated', { name }));
    } catch (error) {
      console.error('Failed to create tag:', error);
      toast.error(t('edit.tagCreateFailed'));
    }
  };

  const handleCancel = () => {
    navigate({ to: `/games/${game.id}` });
  };

  return (
    <div className="space-y-6">
      <PageHeader
        title={game.game.title}
        description={game.game.developer || undefined}
        back={
          <Button variant="ghost" size="sm" onClick={handleCancel}>
            <ArrowLeft className="h-4 w-4" />
            {t('cancel', { ns: 'common' })}
          </Button>
        }
        actions={
          <Button
            onClick={handleSave}
            disabled={isSaving}
            aria-keyshortcuts={`${commandKey.aria}+Enter`}
          >
            {isSaving ? (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            ) : (
              <Save className="mr-2 h-4 w-4" />
            )}
            {t('edit.save')}
          </Button>
        }
      />

      {/* Status & Rating */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-md">{t('edit.statusAndRating')}</h2>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="grid grid-cols-1 gap-x-6 gap-y-4 md:grid-cols-2">
            {/* Play Status */}
            <div className="flex flex-col gap-2">
              <Label htmlFor="play-status">{t('edit.playStatus')}</Label>
              <Select value={playStatus} onValueChange={(v) => setPlayStatus(v as PlayStatus)}>
                <SelectTrigger id="play-status">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <PlayStatusSelectItems />
                </SelectContent>
              </Select>
            </div>

            {/* Personal Rating */}
            <div className="flex flex-col gap-2">
              <Label>{t('edit.personalRating')}</Label>
              <div className="flex h-9 items-center">
                <StarRating
                  value={personalRating}
                  onChange={setPersonalRating}
                  clearable
                  size="lg"
                />
              </div>
            </div>

            {/* Is Loved */}
            <div className="flex flex-col gap-2">
              <Label htmlFor="is-loved">{t('edit.loved')}</Label>
              <div className="flex h-9 items-center gap-2">
                <Checkbox
                  id="is-loved"
                  checked={isLoved}
                  onCheckedChange={(checked) => setIsLoved(checked === true)}
                />
                <label
                  htmlFor="is-loved"
                  className="text-sm font-medium leading-none peer-disabled:cursor-not-allowed peer-disabled:opacity-70 flex items-center gap-1"
                >
                  <Heart
                    className={`h-4 w-4 ${isLoved ? 'fill-current text-destructive' : ''}`}
                    aria-hidden="true"
                  />
                  {t('edit.markAsLoved')}
                </label>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Progress */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-md">{t('edit.progress')}</h2>
        </CardHeader>
        <CardContent>
          {/* Hours Played - now per-platform */}
          <div className="space-y-2">
            <p className="text-sm font-medium">{t('edit.totalHours')}</p>
            <p className="text-sm text-muted-foreground">{t('edit.perPlatformHint')}</p>
            <p className="text-heading-lg tabular-nums">
              {t('edit.hoursTotal', { hours: formatHoursPlayed(totalHoursPlayed) })}
            </p>
          </div>
        </CardContent>
      </Card>

      {/* Copies */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-md">{t('edit.copies')}</h2>
        </CardHeader>
        <CardContent className="space-y-4">
          {platformsLoading ? (
            <Skeleton className="h-10 w-full" />
          ) : (
            <>
              <PlatformSelector
                selectedPlatforms={selectedPlatforms}
                availablePlatforms={platforms}
                igdbPlatformIds={igdbPlatformIds}
                onChange={setSelectedPlatforms}
              />

              {/* Per-platform details — one card per selected row (incl. unsaved adds) */}
              {activeSelections.length > 0 && (
                <div className="space-y-4 pt-4 border-t">
                  {activeSelections.map((s) => {
                    const isSteamSynced = isSteamSyncEnabled && s.storefront === 'steam';
                    const platform = platforms.find((pp) => pp.name === s.platform);
                    const storefront = platform?.storefronts?.find(
                      (sf) => sf.name === s.storefront,
                    );
                    const label = platform
                      ? storefront
                        ? t('platformSlashStorefront', {
                            platform: platform.display_name,
                            storefront: storefront.display_name,
                          })
                        : platform.display_name
                      : s.platform;
                    const detail = detailFor(s);

                    return (
                      <PlatformDetailFields
                        key={s.key}
                        label={label}
                        value={detail}
                        hoursSynced={isSteamSynced}
                        onChange={(next) => {
                          setPlatformOwnership((prev) => ({
                            ...prev,
                            [s.key]: {
                              ownershipStatus: next.ownershipStatus,
                              acquiredDate: next.acquiredDate,
                            },
                          }));
                          setPlatformPlaytimes((prev) => ({
                            ...prev,
                            [s.key]: next.hoursPlayed,
                          }));
                        }}
                      />
                    );
                  })}
                </div>
              )}
            </>
          )}
        </CardContent>
      </Card>

      {/* Tags */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-md">{t('edit.tags')}</h2>
        </CardHeader>
        <CardContent>
          {tagsLoading ? (
            <Skeleton className="h-10 w-full" />
          ) : (
            <TagSelector
              selectedTagIds={selectedTagIds}
              availableTags={allTags}
              onChange={setSelectedTagIds}
              onCreateTag={handleCreateTag}
              allowCreate
              placeholder={t('edit.tagsPlaceholder')}
            />
          )}
        </CardContent>
      </Card>

      {/* Personal Notes */}
      <Card>
        <CardHeader>
          <h2 className="text-heading-md">{t('edit.notes')}</h2>
        </CardHeader>
        <CardContent>
          <NotesEditor
            value={personalNotes}
            onChange={setPersonalNotes}
            placeholder={t('edit.notesPlaceholder')}
          />
        </CardContent>
      </Card>

      {/* Bottom Actions */}
      <div className="flex items-center justify-end gap-4">
        <Button variant="outline" onClick={handleCancel}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button
          onClick={handleSave}
          disabled={isSaving}
          aria-keyshortcuts={`${commandKey.aria}+Enter`}
        >
          {isSaving ? (
            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          ) : (
            <Save className="mr-2 h-4 w-4" />
          )}
          {t('edit.save')}
        </Button>
      </div>
    </div>
  );
}
