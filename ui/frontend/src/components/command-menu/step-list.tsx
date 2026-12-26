import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowLeft, Check, Plus } from 'lucide-react';
import { Button } from '@/components/ui/button';
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import { labelMatches } from './label-matches';
import { useItemSelection } from './use-item-selection';

const CREATE = 'create';

export interface StepItem {
  id: string;
  label: string;
  /** The one the game has; none where the step picks what to act on. */
  checked?: boolean;
  /** The heading it is listed under; items of one group are next to each other. */
  group?: string;
}

interface StepHeaderProps {
  title: string;
  /** The game, and its Copy if the step is about one. */
  subtitle: string;
  /** Where Back leads; the menu by default. */
  backLabel?: string;
  onBack: () => void;
}

function StepHeader({ title, subtitle, backLabel, onBack }: StepHeaderProps) {
  const { t } = useTranslation('shell');
  return (
    <div className="flex items-center gap-2 pt-3 pr-12 pl-2">
      <Button
        variant="ghost"
        size="icon"
        className="shrink-0"
        aria-label={backLabel ?? t('commandMenu.game.back')}
        onClick={onBack}
      >
        <ArrowLeft className="h-4 w-4" />
      </Button>
      <div className="min-w-0">
        <DialogTitle className="truncate text-heading-md">{title}</DialogTitle>
        <DialogDescription className="truncate text-body-sm">{subtitle}</DialogDescription>
      </div>
    </div>
  );
}

interface StepListProps<T extends StepItem> extends StepHeaderProps {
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
  /** The item selected to start with, when it is listed; else the first. */
  initialItem?: string | null;
  /** Shown below the list, whatever the search finds. */
  footer?: ReactNode;
}

/** A step of the Command menu: a way back, a search box and the choices. */
export function StepList<T extends StepItem>({
  title,
  subtitle,
  placeholder,
  items,
  failed = false,
  checklist = false,
  emptyNote,
  render,
  onPick,
  onCreate,
  onBack,
  backLabel,
  initialItem,
  footer,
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

  const { selected, select, selectFirst } = useItemSelection(
    [...shown.map((item) => item.id), ...(canCreate ? [CREATE] : [])],
    initialItem,
  );
  const changeInput = (value: string) => {
    setInput(value);
    selectFirst();
  };

  const groups = [...new Set(shown.map((item) => item.group))];

  let note: string | undefined;
  if (failed) note = t('commandMenu.game.stepFailed');
  else if (!items) note = t('loading', { ns: 'common' });
  else if (query === '' && items.length === 0) note = emptyNote;
  else if (shown.length === 0 && !canCreate) note = t('commandMenu.game.noMatch');

  return (
    <>
      <StepHeader title={title} subtitle={subtitle} backLabel={backLabel} onBack={onBack} />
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
          {groups.map((group) => (
            <CommandGroup key={group ?? ''} heading={group}>
              {shown
                .filter((item) => item.group === group)
                .map((item) => (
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
            </CommandGroup>
          ))}
          {canCreate && (
            <CommandGroup>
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
            </CommandGroup>
          )}
        </CommandList>
      </Command>
      {/* Outside Command, which would take a button's Enter. */}
      {footer && <div className="border-t px-3 py-2">{footer}</div>}
    </>
  );
}

interface StepInputProps extends StepHeaderProps {
  type: 'number' | 'date';
  /** What the input starts with. */
  value: string;
  onSubmit: (value: string) => void;
  /** Leaves the thing without a value, when it can be. */
  onClear?: () => void;
}

/** A step of the Command menu that takes a value typed, which Enter applies. */
export function StepInput({ type, value, onSubmit, onClear, ...header }: StepInputProps) {
  const { t } = useTranslation(['shell', 'common']);
  // Until something is typed, what the game has: newer data may still arrive.
  const [typed, setTyped] = useState<string | null>(null);
  const input = typed ?? value;
  return (
    <>
      <StepHeader {...header} />
      <form
        className="flex items-center gap-2 p-3"
        onSubmit={(e) => {
          e.preventDefault();
          onSubmit(input);
        }}
      >
        <Input
          autoFocus
          type={type}
          aria-label={header.title}
          min={type === 'number' ? 0 : undefined}
          step={type === 'number' ? 'any' : undefined}
          required
          value={input}
          onChange={(e) => setTyped(e.target.value)}
          onFocus={(e) => e.target.select()}
        />
        <Button type="submit">{t('commandMenu.game.set')}</Button>
        {onClear && (
          <Button type="button" variant="outline" onClick={onClear}>
            {t('clear', { ns: 'common' })}
          </Button>
        )}
      </form>
    </>
  );
}
