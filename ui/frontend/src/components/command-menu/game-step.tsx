import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, Check, Plus } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { StatusLabel } from '@/components/games/status-label';
import { Button } from '@/components/ui/button';
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { DialogDescription, DialogTitle } from '@/components/ui/dialog';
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
import { cn } from '@/lib/utils';
import type { PlayStatus } from '@/types';
import { useCurrentGame, type CurrentGame } from './current-game';
import { labelMatches } from './label-matches';
import { useItemSelection } from './use-item-selection';

export type GameStepName = 'status' | 'pools' | 'tags';

const CREATE = 'create';

interface StepItem {
  id: string;
  label: string;
  checked: boolean;
}

interface StepProps {
  current: CurrentGame;
  onBack: () => void;
  /** The step's choice is made; the menu closes. */
  onDone: () => void;
}

interface StepListProps<T extends StepItem> {
  title: string;
  gameTitle: string;
  placeholder: string;
  /** Undefined while they load. */
  items: T[] | undefined;
  failed?: boolean;
  /** Any number of items can be checked, rather than one picked. */
  checklist?: boolean;
  /** What it says without any item. */
  emptyNote?: string;
  render: (item: T) => ReactNode;
  onPick: (item: T) => void;
  onCreate?: (name: string) => void;
  onBack: () => void;
}

/** A step of the Command menu: a way back, a search box and the choices. */
function StepList<T extends StepItem>({
  title,
  gameTitle,
  placeholder,
  items,
  failed = false,
  checklist = false,
  emptyNote,
  render,
  onPick,
  onCreate,
  onBack,
}: StepListProps<T>) {
  const { t } = useTranslation(['shell', 'common']);
  const [input, setInput] = useState('');
  const query = input.trim();
  const lowerQuery = query.toLowerCase();

  const ready = !failed && items ? items : [];
  const shown =
    query === ''
      ? ready
      : ready.filter(
          ({ label }) => labelMatches(label, query) || label.toLowerCase().includes(lowerQuery),
        );
  const canCreate =
    !!onCreate &&
    !failed &&
    !!items &&
    query !== '' &&
    !items.some((item) => item.label.toLowerCase() === lowerQuery);

  const { selected, select, selectFirst } = useItemSelection([
    ...shown.map((item) => item.id),
    ...(canCreate ? [CREATE] : []),
  ]);
  const changeInput = (value: string) => {
    setInput(value);
    selectFirst();
  };

  let note: string | undefined;
  if (failed) note = t('commandMenu.game.stepFailed');
  else if (!items) note = t('loading', { ns: 'common' });
  else if (query === '' && items.length === 0) note = emptyNote;
  else if (shown.length === 0 && !canCreate) note = t('commandMenu.game.noMatch');

  return (
    <>
      <div className="flex items-center gap-2 pt-3 pr-12 pl-2">
        <Button
          variant="ghost"
          size="icon"
          className="shrink-0"
          aria-label={t('commandMenu.game.back')}
          onClick={onBack}
        >
          <ArrowLeft className="h-4 w-4" />
        </Button>
        <div className="min-w-0">
          <DialogTitle className="truncate text-heading-md">{title}</DialogTitle>
          <DialogDescription className="truncate text-body-sm">{gameTitle}</DialogDescription>
        </div>
      </div>
      <Command
        label={title}
        shouldFilter={false}
        value={selected}
        onValueChange={select}
        className="min-h-0 flex-1 rounded-none"
      >
        <CommandInput
          autoFocus
          value={input}
          onValueChange={changeInput}
          placeholder={placeholder}
          className="text-base md:text-sm"
        />
        <CommandList className="max-h-none flex-1">
          {note && (
            <p role="status" className="px-3 py-2 text-body-sm text-muted-foreground">
              {note}
            </p>
          )}
          {(shown.length > 0 || canCreate) && (
            <CommandGroup>
              {shown.map((item) => (
                <CommandItem
                  key={item.id}
                  value={item.id}
                  aria-checked={item.checked}
                  onSelect={() => onPick(item)}
                >
                  {checklist && (
                    <span
                      className={cn(
                        'flex size-4 shrink-0 items-center justify-center rounded-sm border',
                        item.checked
                          ? 'border-primary bg-primary text-primary-foreground'
                          : 'border-input',
                      )}
                    >
                      {item.checked && <Check className="size-3!" />}
                    </span>
                  )}
                  {render(item)}
                  {!checklist && item.checked && <Check className="ml-auto" />}
                </CommandItem>
              ))}
              {canCreate && (
                <CommandItem
                  value={CREATE}
                  onSelect={() => {
                    changeInput('');
                    onCreate(query);
                  }}
                >
                  <Plus />
                  {t('commandMenu.game.create', { name: query })}
                </CommandItem>
              )}
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    </>
  );
}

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
  const { t } = useTranslation(['shell', 'games']);
  const { playStatusLabel } = useStatusLabels();
  const { data: game, isError } = useCurrentGame(current);
  const { mutateAsync: changeGame } = useChangeUserGame(current.id);

  const setStatus = async (playStatus: PlayStatus) => {
    try {
      await changeGame({ playStatus });
    } catch (err) {
      toast.error(errorText(err, t('edit.updateFailed', { ns: 'games' })));
    }
  };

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
        void setStatus(status);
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
  const { t } = useTranslation(['shell', 'games']);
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

  const change = async (name: string, tagged: boolean) => {
    try {
      await changeTag({ name, tagged });
    } catch (err) {
      toast.error(errorText(err, t('edit.updateFailed', { ns: 'games' })));
    }
  };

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
      onPick={({ label, checked }) => void change(label, !checked)}
      onCreate={(name) => void change(name, true)}
      onBack={onBack}
    />
  );
}

const steps = { status: StatusStep, pools: PoolsStep, tags: TagsStep };

/** The step of the Command menu that changes one thing of the current game. */
export function GameStep({ step, ...props }: StepProps & { step: GameStepName }) {
  const Step = steps[step];
  return <Step {...props} />;
}
