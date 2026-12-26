import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ChoosePlatformsButton } from '@/components/choose-platforms-button';
import { PlatformIcon, StorefrontIcon } from '@/components/ui/platform-icon';
import {
  availableStorefronts,
  isPlatformExhausted,
  usedStorefronts,
  type PlatformRow,
} from '@/components/ui/platform-options';
import { useChangeUserGameCopies } from '@/hooks/use-games';
import { useHoursSynced } from '@/hooks/use-hours-synced';
import { useAllPlatforms } from '@/hooks/use-platforms';
import { useStatusLabels } from '@/hooks/use-status-labels';
import { formatPlatformLabel, toDateInputValue } from '@/lib/game-utils';
import { splitByIgdb, storedIgdbPlatformIds } from '@/lib/igdb-platforms';
import { offeredPlatforms } from '@/lib/offered-platforms';
import { OWNERSHIP_STATUSES } from '@/lib/play-status';
import { OwnershipStatus, type Storefront, type UserGame, type UserGamePlatform } from '@/types';
import { useCurrentGame } from './current-game';
import { StepInput, StepList } from './step-list';
import type { StepProps } from './step-props';
import { useShowFailure } from './use-show-failure';

const NO_STOREFRONT = 'no-storefront';

/** Adds a Copy: the platform first, then its storefront if it has any. */
export function AddCopyStep({ current, picked, onNext, initialItem, onBack, onDone }: StepProps) {
  const { t } = useTranslation('shell');
  const showFailure = useShowFailure();
  // The list behind the menu may be older than the game's own data.
  const { data: game, isPlaceholderData, isError: gameFailed } = useCurrentGame(current);
  const { data: platforms, isError: platformsFailed } = useAllPlatforms();
  const { changeCopies, adding } = useChangeUserGameCopies(current.id);

  const ready = !!game && !isPlaceholderData && !!platforms;
  // What the game has, with the Copies on their way to it.
  const taken: PlatformRow[] = [...(game?.platforms ?? []), ...adding].map((copy, i) => ({
    key: String(i),
    platform: copy.platform ?? '',
    storefront: copy.storefront ?? undefined,
  }));
  const add = (platform: string, storefront?: string) => {
    onDone();
    showFailure(
      changeCopies({ add: { platform, storefront, ownershipStatus: OwnershipStatus.OWNED } }),
    );
  };

  const shared = {
    title: t('commandMenu.game.addCopyTitle'),
    failed: (gameFailed && !game) || (platformsFailed && !platforms),
    onBack,
  };
  const title = game?.game.title ?? '';

  const platform = platforms?.find((p) => p.name === picked);
  if (platform) {
    const storefronts: (Storefront | undefined)[] = availableStorefronts(platform, taken, '');
    if (!usedStorefronts(taken, platform.name).has(undefined)) storefronts.push(undefined);
    return (
      <StepList
        {...shared}
        subtitle={t('commandMenu.game.ofCopy', { title, copy: platform.display_name })}
        backLabel={t('commandMenu.game.backStep')}
        placeholder={t('commandMenu.game.storefrontPlaceholder')}
        initialItem={platform.default_storefront}
        items={
          ready
            ? storefronts.map((storefront) => ({
                id: storefront?.name ?? NO_STOREFRONT,
                label: storefront?.display_name ?? t('platformSelector.noStorefront'),
                storefront,
              }))
            : undefined
        }
        render={({ label, storefront }) => (
          <>
            {storefront && <StorefrontIcon storefront={storefront} size="sm" decorative />}
            {label}
          </>
        )}
        onPick={({ storefront }) => add(platform.name, storefront?.name)}
      />
    );
  }

  const { listed, others } = splitByIgdb(
    offeredPlatforms(platforms ?? []),
    storedIgdbPlatformIds(game?.game.igdb_platform_ids),
  );
  const othersHeading = listed.length > 0 ? t('platformSelector.otherPlatforms') : undefined;
  return (
    <StepList
      {...shared}
      subtitle={title}
      placeholder={t('commandMenu.game.platformPlaceholder')}
      initialItem={initialItem}
      items={
        ready
          ? [
              ...listed.map((p) => ({ platform: p, group: t('platformSelector.availableOn') })),
              ...others.map((p) => ({ platform: p, group: othersHeading })),
            ]
              .filter((item) => !isPlatformExhausted(item.platform, taken))
              .map((item) => ({
                ...item,
                id: item.platform.name,
                label: item.platform.display_name,
              }))
          : undefined
      }
      emptyNote={t('commandMenu.game.noCopies')}
      render={({ label, platform }) => (
        <>
          <PlatformIcon platform={platform} size="sm" decorative />
          {label}
        </>
      )}
      onPick={({ platform }) => {
        if (platform.storefronts?.length) onNext(platform.name);
        else add(platform.name);
      }}
      footer={<ChoosePlatformsButton />}
    />
  );
}

interface CopyListProps extends StepProps {
  title: string;
  /** Which Copies there are to choose from; all by default. */
  offers?: (copy: UserGamePlatform) => boolean;
  onPick: (game: UserGame, copy: UserGamePlatform) => void;
}

/** Asks which Copy of the game to act on. */
function CopyList({ current, title, offers, onPick, initialItem, onBack }: CopyListProps) {
  const { t } = useTranslation('shell');
  const { data: game, isError } = useCurrentGame(current);
  // One still being added is one to choose from too, once it is there.
  const { adding } = useChangeUserGameCopies(current.id);
  const copies = adding.length > 0 ? undefined : game?.platforms.filter(offers ?? (() => true));
  return (
    <StepList
      title={title}
      subtitle={game?.game.title ?? ''}
      placeholder={t('commandMenu.game.copyPlaceholder')}
      initialItem={initialItem}
      items={copies?.map((copy) => ({ id: copy.id, label: formatPlatformLabel(copy), copy }))}
      failed={isError && !game}
      emptyNote={t('commandMenu.game.noCopies')}
      render={({ label }) => <span className="truncate">{label}</span>}
      onPick={({ copy }) => game && onPick(game, copy)}
      onBack={onBack}
    />
  );
}

interface CopyStepProps extends Omit<CopyListProps, 'onPick'> {
  /** The step for one Copy, with what its header shows. */
  children: (
    copy: UserGamePlatform,
    header: { title: string; subtitle: string; backLabel?: string; onBack: () => void },
  ) => ReactNode;
}

/** A step about one Copy, which asks which one first if the game has several. */
function CopyStep({ children, ...props }: CopyStepProps) {
  const { t } = useTranslation('shell');
  const { current, picked, title, offers, onNext, onBack } = props;
  const { data: game } = useCurrentGame(current);
  const { adding } = useChangeUserGameCopies(current.id);
  const copies = game?.platforms ?? [];
  const onlyCopy = copies.length === 1 && adding.length === 0 ? copies[0] : undefined;
  const copy = picked ? copies.find((c) => c.id === picked) : onlyCopy;

  if (!game || !copy || offers?.(copy) === false)
    return <CopyList {...props} onPick={(_, { id }) => onNext(id)} />;
  return children(copy, {
    title,
    subtitle: t('commandMenu.game.ofCopy', {
      title: game.game.title,
      copy: formatPlatformLabel(copy),
    }),
    backLabel: picked && t('commandMenu.game.backStep'),
    onBack,
  });
}

/** Changes one thing of a Copy, and closes the menu. */
function useSetOnCopy({ current, onDone }: StepProps) {
  const { changeCopies } = useChangeUserGameCopies(current.id);
  const showFailure = useShowFailure();
  return (
    copy: UserGamePlatform,
    set: { ownershipStatus: OwnershipStatus } | { hoursPlayed: number } | { acquiredDate: string },
  ) => {
    onDone();
    showFailure(changeCopies({ copyId: copy.id, set }));
  };
}

export function OwnershipStep(props: StepProps) {
  const { t } = useTranslation('shell');
  const { ownershipStatusLabel } = useStatusLabels();
  const setOnCopy = useSetOnCopy(props);
  return (
    <CopyStep {...props} title={t('commandMenu.game.ownershipTitle')}>
      {(copy, header) => (
        <StepList
          {...header}
          placeholder={t('commandMenu.game.ownershipPlaceholder')}
          items={OWNERSHIP_STATUSES.map((status) => ({
            id: status,
            status,
            label: ownershipStatusLabel(status),
            checked: status === copy.ownership_status,
          }))}
          render={({ label }) => label}
          onPick={({ status }) => setOnCopy(copy, { ownershipStatus: status })}
        />
      )}
    </CopyStep>
  );
}

export function HoursStep(props: StepProps) {
  const { t } = useTranslation('shell');
  const isHoursSynced = useHoursSynced();
  const setOnCopy = useSetOnCopy(props);
  return (
    <CopyStep
      {...props}
      title={t('commandMenu.game.hoursTitle')}
      offers={(copy) => !isHoursSynced(copy.storefront)}
    >
      {(copy, header) => (
        <StepInput
          {...header}
          type="number"
          value={String(copy.hours_played)}
          onSubmit={(hours) => setOnCopy(copy, { hoursPlayed: Number(hours) })}
        />
      )}
    </CopyStep>
  );
}

export function AcquiredStep(props: StepProps) {
  const { t } = useTranslation('shell');
  const setOnCopy = useSetOnCopy(props);
  return (
    <CopyStep {...props} title={t('commandMenu.game.acquiredTitle')}>
      {(copy, header) => (
        <StepInput
          {...header}
          type="date"
          value={toDateInputValue(copy.acquired_date)}
          onSubmit={(date) => setOnCopy(copy, { acquiredDate: date })}
          // The server takes an empty date as none.
          onClear={copy.acquired_date ? () => setOnCopy(copy, { acquiredDate: '' }) : undefined}
        />
      )}
    </CopyStep>
  );
}

/** Asks which of several Copies to remove; the confirmation is a dialog. */
export function RemoveCopyStep(props: StepProps) {
  const { t } = useTranslation('shell');
  return (
    <CopyList
      {...props}
      title={t('commandMenu.game.removeCopyTitle')}
      onPick={(game, copy) => props.onDialog({ kind: 'removeCopy', game, copy })}
    />
  );
}
