import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { StatusLabel } from '@/components/games/status-label';
import { StarRating } from '@/components/ui/star-rating';
import { DEFAULT_TAG_COLOR } from '@/components/ui/tag-selector';
import { useChangeUserGame } from '@/hooks/use-games';
import {
  useChangeGamePool,
  useCreatePool,
  useGamePoolMemberships,
  usePools,
} from '@/hooks/use-pools';
import { useStatusLabels } from '@/hooks/use-status-labels';
import { useAllTags, useChangeUserGameTag } from '@/hooks/use-tags';
import { PLAY_STATUSES } from '@/lib/play-status';
import { AcquiredStep, AddCopyStep, HoursStep, OwnershipStep, RemoveCopyStep } from './copy-steps';
import { useCurrentGame } from './current-game';
import { StepList, type StepItem } from './step-list';
import type { GameStepName, StepProps } from './step-props';
import { useShowFailure } from './use-show-failure';

function ColorDot({ color }: { color: string | null }) {
  return (
    <span
      aria-hidden="true"
      className="h-3 w-3 shrink-0 rounded-full border"
      style={{ backgroundColor: color ?? 'transparent' }}
    />
  );
}

function StatusStep({ current, onBack, onDone }: StepProps) {
  const { t } = useTranslation('shell');
  const showFailure = useShowFailure();
  const { playStatusLabel } = useStatusLabels();
  const { data: game, isError } = useCurrentGame(current);
  const { mutateAsync: changeGame } = useChangeUserGame(current.id);

  return (
    <StepList
      title={t('commandMenu.game.statusTitle')}
      gameTitle={game?.game.title ?? ''}
      placeholder={t('commandMenu.game.statusPlaceholder')}
      items={
        game &&
        PLAY_STATUSES.map((status) => ({
          id: status,
          status,
          label: playStatusLabel(status),
          checked: status === game.play_status,
        }))
      }
      failed={isError && !game}
      render={({ status }) => <StatusLabel status={status} />}
      onPick={({ status }) => {
        onDone();
        showFailure(changeGame({ playStatus: status }));
      }}
      onBack={onBack}
    />
  );
}

function RatingStep({ current, onBack, onDone }: StepProps) {
  const { t } = useTranslation('shell');
  const showFailure = useShowFailure();
  const { data: game, isError } = useCurrentGame(current);
  const { mutateAsync: changeGame } = useChangeUserGame(current.id);

  return (
    <StepList
      title={t('commandMenu.game.ratingTitle')}
      gameTitle={game?.game.title ?? ''}
      placeholder={t('commandMenu.game.ratingPlaceholder')}
      items={
        game &&
        [1, 2, 3, 4, 5, null].map((rating) => ({
          id: `rating:${rating}`,
          rating,
          label: rating ? t('starRating.star', { count: rating }) : t('commandMenu.game.noRating'),
          checked: rating === (game.personal_rating ?? null),
        }))
      }
      failed={isError && !game}
      render={({ rating, label }) => (
        <>
          {rating && (
            <span aria-hidden="true">
              <StarRating value={rating} readonly size="sm" />
            </span>
          )}
          {label}
        </>
      )}
      onPick={({ rating }) => {
        onDone();
        showFailure(changeGame({ personalRating: rating }));
      }}
      onBack={onBack}
    />
  );
}

function PoolsStep({ current, onBack }: StepProps) {
  const { t } = useTranslation(['shell', 'collections']);
  const { data: game } = useCurrentGame(current);
  const { data: pools, isError: poolsFailed } = usePools();
  const { data: memberships, isError: membershipsFailed } = useGamePoolMemberships(current.id);
  const { changePool, pending } = useChangeGamePool(current.id);
  const { mutateAsync: createPool } = useCreatePool();

  // What the server has, with the changes on their way to it.
  const memberOf = new Set(memberships?.map((m) => m.pool_id));
  for (const { poolId, member } of pending) {
    if (member) memberOf.add(poolId);
    else memberOf.delete(poolId);
  }

  const change = async (poolId: string, member: boolean) => {
    try {
      await changePool({ poolId, member });
    } catch (err) {
      toast.error(errorText(err, t('addToPool.membershipFailed', { ns: 'collections' })));
    }
  };
  const create = async (name: string) => {
    let pool;
    try {
      pool = await createPool({ name });
    } catch (err) {
      toast.error(errorText(err, t('addToPool.createFailed', { ns: 'collections' })));
      return;
    }
    await change(pool.id, true);
  };

  return (
    <StepList
      title={t('commandMenu.pools')}
      gameTitle={game?.game.title ?? ''}
      placeholder={t('commandMenu.game.poolsPlaceholder')}
      items={
        memberships &&
        pools?.map(({ id, name, color }) => ({
          id,
          label: name,
          color,
          checked: memberOf.has(id),
        }))
      }
      failed={(poolsFailed && !pools) || (membershipsFailed && !memberships)}
      checklist
      emptyNote={t('commandMenu.game.noPools')}
      render={({ label, color }) => (
        <>
          {color && <ColorDot color={color} />}
          <span className="truncate">{label}</span>
        </>
      )}
      onPick={({ id, checked }) => void change(id, !checked)}
      onCreate={(name) => void create(name)}
      onBack={onBack}
    />
  );
}

function TagsStep({ current, onBack }: StepProps) {
  const { t } = useTranslation('shell');
  const showFailure = useShowFailure();
  // The list behind the menu may be older than the game's own data.
  const { data: game, isPlaceholderData, isError: gameFailed } = useCurrentGame(current);
  const { data: allTags, isError: tagsFailed } = useAllTags();
  const { changeTag, pending } = useChangeUserGameTag(current.id);

  // Tags are one by name, whatever its case: a new one has no id yet.
  const items = new Map<string, StepItem & { color: string | null }>();
  const gameTags = game?.tags ?? [];
  for (const { name, color } of [...(allTags ?? []), ...gameTags]) {
    const id = name.toLowerCase();
    items.set(id, { id, label: name, color, checked: false });
  }
  for (const { name } of gameTags) items.get(name.toLowerCase())!.checked = true;
  // What the server has, with the changes on their way to it.
  for (const { name, tagged } of pending) {
    const id = name.toLowerCase();
    const known = items.get(id);
    if (known) known.checked = tagged;
    else if (tagged) items.set(id, { id, label: name, color: null, checked: true });
  }

  const change = (name: string, tagged: boolean) => showFailure(changeTag({ name, tagged }));

  return (
    <StepList
      title={t('commandMenu.game.tagsTitle')}
      gameTitle={game?.game.title ?? ''}
      placeholder={t('commandMenu.game.tagsPlaceholder')}
      items={game && !isPlaceholderData && allTags ? [...items.values()] : undefined}
      failed={(gameFailed && !game) || (tagsFailed && !allTags)}
      checklist
      emptyNote={t('commandMenu.game.noTags')}
      render={({ label, color }) => (
        <>
          <ColorDot color={color ?? DEFAULT_TAG_COLOR} />
          <span className="truncate">{label}</span>
        </>
      )}
      onPick={({ label, checked }) => change(label, !checked)}
      onCreate={(name) => change(name, true)}
      onBack={onBack}
    />
  );
}

const steps: Record<GameStepName, (props: StepProps) => ReactNode> = {
  status: StatusStep,
  rating: RatingStep,
  pools: PoolsStep,
  tags: TagsStep,
  addCopy: AddCopyStep,
  ownership: OwnershipStep,
  hours: HoursStep,
  acquired: AcquiredStep,
  removeCopy: RemoveCopyStep,
};

/** The step of the Command menu that changes one thing of the current game. */
export function GameStep({ step, ...props }: StepProps & { step: GameStepName }) {
  const Step = steps[step];
  return <Step {...props} />;
}
