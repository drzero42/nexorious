import * as React from 'react';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { Check, ChevronsUpDown, Monitor, Plus, X } from 'lucide-react';
import { ChoosePlatformsButton } from '@/components/choose-platforms-button';
import { splitByIgdb } from '@/lib/igdb-platforms';
import { offeredPlatforms } from '@/lib/offered-platforms';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { Label } from '@/components/ui/label';
import {
  availableStorefronts,
  firstFreeStorefront,
  isPlatformExhausted,
  usedStorefronts,
} from '@/components/ui/platform-options';
import { PlatformIcon, StorefrontIcon } from '@/components/ui/platform-icon';
import type { Platform, Storefront } from '@/types';

// ============================================================================
// Types
// ============================================================================

export interface PlatformSelection {
  /** Stable client-side identity for this selected row. Always present. */
  key: string;
  /** Server UUID. Present only once the row is persisted in the database. */
  id?: string;
  platform: string;
  storefront?: string;
}

/** Generates a stable client-side key for a newly-created selection row. */
function newSelectionKey(): string {
  return typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `sel-${Math.random().toString(36).slice(2)}`;
}

/** Human label for a row's storefront, falling back to the raw name. */
function storefrontLabel(platform: Platform | undefined, storefront?: string): string | undefined {
  if (!storefront) return undefined;
  return platform?.storefronts?.find((s) => s.name === storefront)?.display_name ?? storefront;
}

/** Accessible label for a row's remove control. */
function removeLabel(
  t: TFunction<'shell'>,
  platform: Platform | undefined,
  storefront?: string,
): string {
  const storefrontName = storefrontLabel(platform, storefront);
  // A row with no platform chosen yet gets its own sentence, not a noun
  // dropped into the named one: some languages inflect it there.
  if (!platform) {
    return storefrontName
      ? t('platformSelector.removeUnknownWithStorefront', { storefront: storefrontName })
      : t('platformSelector.removeUnknown');
  }
  const name = platform.display_name;
  return storefrontName
    ? t('platformSelector.removeWithStorefront', { name, storefront: storefrontName })
    : t('platformSelector.remove', { name });
}

// ============================================================================
// Storefront Selector (shared)
// ============================================================================

interface StorefrontSelectorProps {
  /** Storefronts selectable in this row (already constrained to free slots). */
  storefronts: Storefront[];
  selectedStorefront?: string;
  onStorefrontChange: (storefront: string | undefined) => void;
  /** Whether the "No storefront" option is offered. */
  allowNone?: boolean;
  disabled?: boolean;
}

function StorefrontSelector({
  storefronts,
  selectedStorefront,
  onStorefrontChange,
  allowNone = true,
  disabled = false,
}: StorefrontSelectorProps) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = React.useState(false);
  const showNone = allowNone || selectedStorefront == null;
  const selected = storefronts.find((s) => s.name === selectedStorefront);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-label={
            selected
              ? t('platformSelector.changeStorefront', { name: selected.display_name })
              : t('platformSelector.selectStorefront')
          }
          disabled={disabled}
          className={cn(
            'h-auto min-h-9 w-full justify-between whitespace-normal py-1.5 text-left text-sm',
            !selected && 'text-muted-foreground',
          )}
        >
          <span className="flex items-center gap-1.5 min-w-0">
            {selected && <StorefrontIcon storefront={selected} size="sm" decorative />}
            <span className="break-words">
              {selected?.display_name ?? t('platformSelector.selectStorefront')}
            </span>
          </span>
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[220px] p-0" align="start">
        <Command>
          <CommandInput placeholder={t('platformSelector.searchStorefronts')} />
          <CommandList>
            <CommandEmpty>{t('platformSelector.noStorefrontsFound')}</CommandEmpty>
            <CommandGroup>
              {showNone && (
                <CommandItem
                  value={t('platformSelector.noStorefront')}
                  onSelect={() => {
                    onStorefrontChange(undefined);
                    setOpen(false);
                  }}
                  className="cursor-pointer"
                >
                  <Check
                    className={cn(
                      'mr-2 h-4 w-4',
                      selectedStorefront == null ? 'opacity-100' : 'opacity-0',
                    )}
                  />
                  {t('platformSelector.noStorefront')}
                </CommandItem>
              )}
              {storefronts.map((storefront) => {
                const isCurrent = storefront.name === selectedStorefront;
                return (
                  <CommandItem
                    key={storefront.name}
                    value={storefront.display_name}
                    onSelect={() => {
                      onStorefrontChange(storefront.name);
                      setOpen(false);
                    }}
                    className="cursor-pointer"
                  >
                    <Check
                      className={cn('mr-2 h-4 w-4', isCurrent ? 'opacity-100' : 'opacity-0')}
                    />
                    <StorefrontIcon storefront={storefront} size="sm" className="mr-2" decorative />
                    <span className="truncate">{storefront.display_name}</span>
                  </CommandItem>
                );
              })}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

// ============================================================================
// PlatformSelector (row-based editor) — edit page
// ============================================================================

export interface PlatformSelectorProps {
  /** Currently selected platforms with optional storefronts */
  selectedPlatforms: PlatformSelection[];
  /** All platforms; a row's list offers those that are on for the user */
  availablePlatforms: Platform[];
  /** The platforms IGDB lists for the game, which a row's list shows first */
  igdbPlatformIds?: number[];
  /** Callback when selection changes */
  onChange: (selections: PlatformSelection[]) => void;
  /** Whether the selector is disabled */
  disabled?: boolean;
  /** Additional class name */
  className?: string;
  /** ID for accessibility */
  id?: string;
}

interface PlatformRowEditorProps {
  selection: PlatformSelection;
  allRows: PlatformSelection[];
  availablePlatforms: Platform[];
  igdbPlatformIds?: number[];
  disabled: boolean;
  /** The row was just added: its platforms are listed right away. */
  justAdded: boolean;
  onPlatformChange: (key: string, platformName: string) => void;
  onStorefrontChange: (key: string, storefront: string | undefined) => void;
  onRemove: (key: string) => void;
}

function PlatformRowEditor({
  selection,
  allRows,
  availablePlatforms,
  igdbPlatformIds,
  disabled,
  justAdded,
  onPlatformChange,
  onStorefrontChange,
  onRemove,
}: PlatformRowEditorProps) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = React.useState(justAdded);
  const [searchQuery, setSearchQuery] = React.useState('');

  const placeholder = t('platformSelector.selectPlatform');
  const platform = availablePlatforms.find((p) => p.name === selection.platform);
  const otherRows = React.useMemo(
    () => allRows.filter((r) => r.key !== selection.key),
    [allRows, selection.key],
  );

  // The groups the search leaves something of. Without platforms IGDB lists,
  // it is the full list, without a heading.
  const groups = React.useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    const matches = (p: Platform) =>
      p.display_name.toLowerCase().includes(query) || p.name.toLowerCase().includes(query);
    const { listed, others } = splitByIgdb(
      offeredPlatforms(availablePlatforms, [selection.platform]),
      igdbPlatformIds,
    );
    return [
      { heading: t('platformSelector.availableOn'), platforms: listed.filter(matches) },
      {
        heading: listed.length > 0 ? t('platformSelector.otherPlatforms') : undefined,
        platforms: others.filter(matches),
      },
    ].filter((group) => group.platforms.length > 0);
  }, [availablePlatforms, selection.platform, igdbPlatformIds, searchQuery, t]);

  const hasStorefronts = (platform?.storefronts?.length ?? 0) > 0;

  return (
    <div className="flex items-center gap-3 p-3 rounded-lg border bg-card">
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            role="combobox"
            aria-expanded={open}
            aria-label={
              platform
                ? t('platformSelector.changePlatform', { name: platform.display_name })
                : placeholder
            }
            disabled={disabled}
            className={cn('flex-1 justify-between min-w-0', !platform && 'text-muted-foreground')}
          >
            <span className="flex items-center gap-2 min-w-0">
              {platform ? (
                <PlatformIcon platform={platform} size="sm" decorative />
              ) : (
                <Monitor className="h-4 w-4 shrink-0" />
              )}
              <span className="truncate">{platform?.display_name ?? placeholder}</span>
            </span>
            <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-[280px] p-0" align="start">
          <Command shouldFilter={false}>
            <CommandInput
              placeholder={t('platformSelector.searchPlatforms')}
              value={searchQuery}
              onValueChange={setSearchQuery}
            />
            <CommandList>
              {groups.length === 0 && (
                <CommandEmpty>{t('platformSelector.noPlatformsFound')}</CommandEmpty>
              )}
              {groups.map((group) => (
                <CommandGroup key={group.heading ?? ''} heading={group.heading}>
                  {group.platforms.map((p) => {
                    const isCurrent = p.name === selection.platform;
                    const itemDisabled = !isCurrent && isPlatformExhausted(p, otherRows);
                    return (
                      <CommandItem
                        key={p.name}
                        value={p.name}
                        disabled={itemDisabled}
                        onSelect={() => {
                          onPlatformChange(selection.key, p.name);
                          setOpen(false);
                        }}
                        className={cn('cursor-pointer', itemDisabled && 'cursor-not-allowed')}
                      >
                        <Check
                          className={cn('mr-2 h-4 w-4', isCurrent ? 'opacity-100' : 'opacity-0')}
                        />
                        <PlatformIcon platform={p} size="sm" className="mr-2" decorative />
                        <span className="truncate">{p.display_name}</span>
                      </CommandItem>
                    );
                  })}
                </CommandGroup>
              ))}
            </CommandList>
          </Command>
          {/* Outside Command, which would take the button's Enter. */}
          <div className="border-t px-3 py-2">
            <ChoosePlatformsButton />
          </div>
        </PopoverContent>
      </Popover>

      {hasStorefronts && platform && (
        <div className="w-44 shrink-0">
          <StorefrontSelector
            storefronts={availableStorefronts(platform, allRows, selection.key)}
            allowNone={!usedStorefronts(allRows, platform.name, selection.key).has(undefined)}
            selectedStorefront={selection.storefront}
            onStorefrontChange={(sf) => onStorefrontChange(selection.key, sf)}
            disabled={disabled}
          />
        </div>
      )}

      <Button
        variant="ghost"
        size="icon"
        onClick={() => onRemove(selection.key)}
        disabled={disabled}
        className="shrink-0"
      >
        <X className="h-4 w-4" />
        <span className="sr-only">{removeLabel(t, platform, selection.storefront)}</span>
      </Button>
    </div>
  );
}

export function PlatformSelector({
  selectedPlatforms,
  availablePlatforms,
  igdbPlatformIds,
  onChange,
  disabled = false,
  className,
  id,
}: PlatformSelectorProps) {
  const { t } = useTranslation('shell');
  const [addedKey, setAddedKey] = React.useState<string>();
  const handleAddRow = () => {
    if (disabled) return;
    const key = newSelectionKey();
    setAddedKey(key);
    onChange([...selectedPlatforms, { key, platform: '', storefront: undefined }]);
  };

  const handlePlatformChange = (key: string, platformName: string) => {
    if (disabled) return;
    const others = selectedPlatforms.filter((s) => s.key !== key);
    const platform = availablePlatforms.find((p) => p.name === platformName);
    const storefront = platform ? firstFreeStorefront(platform, others) : undefined;
    onChange(
      selectedPlatforms.map((s) =>
        s.key === key ? { ...s, platform: platformName, storefront } : s,
      ),
    );
  };

  const handleStorefrontChange = (key: string, storefront: string | undefined) => {
    if (disabled) return;
    onChange(selectedPlatforms.map((s) => (s.key === key ? { ...s, storefront } : s)));
  };

  const handleRemove = (key: string) => {
    if (disabled) return;
    onChange(selectedPlatforms.filter((s) => s.key !== key));
  };

  // Of all platforms, so that a row's list, which leads to the platform choices,
  // can still be opened when the ones offered are used up.
  const allExhausted =
    availablePlatforms.length > 0 &&
    availablePlatforms.every((p) => isPlatformExhausted(p, selectedPlatforms));

  return (
    <div className={cn('space-y-3', className)} id={id}>
      {selectedPlatforms.length > 0 && (
        <div className="space-y-2">
          {selectedPlatforms.map((selection) => (
            <PlatformRowEditor
              key={selection.key}
              selection={selection}
              allRows={selectedPlatforms}
              availablePlatforms={availablePlatforms}
              igdbPlatformIds={igdbPlatformIds}
              disabled={disabled}
              justAdded={selection.key === addedKey}
              onPlatformChange={handlePlatformChange}
              onStorefrontChange={handleStorefrontChange}
              onRemove={handleRemove}
            />
          ))}
        </div>
      )}

      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={handleAddRow}
        disabled={disabled || availablePlatforms.length === 0 || allExhausted}
      >
        <Plus className="mr-2 h-4 w-4" />
        {t('platformSelector.addPlatform')}
      </Button>
    </div>
  );
}

// ============================================================================
// PlatformSelectorCompact (add wizard)
// ============================================================================

export interface PlatformSelectorCompactProps {
  /** Currently selected platforms with optional storefronts */
  selectedPlatforms: PlatformSelection[];
  /** Available platforms to choose from */
  availablePlatforms: Platform[];
  /** Callback when selection changes */
  onChange: (selections: PlatformSelection[]) => void;
  /** Whether the selector is disabled */
  disabled?: boolean;
  /** Additional class name */
  className?: string;
}

export function PlatformSelectorCompact({
  selectedPlatforms,
  availablePlatforms,
  onChange,
  disabled = false,
  className,
}: PlatformSelectorCompactProps) {
  const { t } = useTranslation('shell');
  const handleToggle = (platform: Platform) => {
    if (disabled) return;
    const rows = selectedPlatforms.filter((s) => s.platform === platform.name);
    if (rows.length > 0) {
      // Uncheck: drop every copy of this platform.
      onChange(selectedPlatforms.filter((s) => s.platform !== platform.name));
    } else {
      onChange([
        ...selectedPlatforms,
        {
          key: newSelectionKey(),
          platform: platform.name,
          storefront: firstFreeStorefront(platform, selectedPlatforms),
        },
      ]);
    }
  };

  const handleAddStorefront = (platform: Platform) => {
    if (disabled) return;
    onChange([
      ...selectedPlatforms,
      {
        key: newSelectionKey(),
        platform: platform.name,
        storefront: firstFreeStorefront(platform, selectedPlatforms),
      },
    ]);
  };

  const handleStorefrontChange = (key: string, storefront: string | undefined) => {
    if (disabled) return;
    onChange(selectedPlatforms.map((s) => (s.key === key ? { ...s, storefront } : s)));
  };

  const handleRemoveRow = (key: string) => {
    if (disabled) return;
    onChange(selectedPlatforms.filter((s) => s.key !== key));
  };

  if (availablePlatforms.length === 0) {
    return (
      <div className={cn('text-center py-8 text-muted-foreground', className)}>
        <Monitor className="w-12 h-12 mx-auto mb-4 text-muted-foreground/50" />
        <p className="text-sm">{t('platformSelector.noPlatformsAvailable')}</p>
      </div>
    );
  }

  return (
    <div className={cn('space-y-2', className)}>
      {availablePlatforms.map((platform) => {
        const rows = selectedPlatforms.filter((s) => s.platform === platform.name);
        const isSelected = rows.length > 0;
        const storefronts = platform.storefronts ?? [];
        const exhausted = isPlatformExhausted(platform, selectedPlatforms);

        return (
          <div
            key={platform.name}
            className={cn(
              'rounded-lg border p-3 transition-colors',
              isSelected
                ? 'bg-primary/5 border-primary/20'
                : 'bg-background border-border hover:bg-accent/50',
              disabled && 'opacity-50',
            )}
          >
            <label className="flex items-center gap-3 cursor-pointer">
              <input
                type="checkbox"
                className="h-4 w-4 rounded border-input text-primary focus:ring-primary"
                checked={isSelected}
                onChange={() => handleToggle(platform)}
                disabled={disabled}
              />
              <PlatformIcon platform={platform} size="sm" className="flex-shrink-0" decorative />
              <span className="font-medium flex-1">{platform.display_name}</span>
            </label>

            {isSelected && storefronts.length > 0 && (
              <div className="mt-2 ml-7 space-y-2">
                {rows.map((row) => (
                  <div key={row.key} className="flex items-center gap-2">
                    <Label className="text-xs text-muted-foreground">
                      {t('platformSelector.storefrontLabel')}
                    </Label>
                    <StorefrontSelector
                      storefronts={availableStorefronts(platform, selectedPlatforms, row.key)}
                      allowNone={
                        !usedStorefronts(selectedPlatforms, platform.name, row.key).has(undefined)
                      }
                      selectedStorefront={row.storefront}
                      onStorefrontChange={(sf) => handleStorefrontChange(row.key, sf)}
                      disabled={disabled}
                    />
                    {rows.length > 1 && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => handleRemoveRow(row.key)}
                        disabled={disabled}
                        className="h-7 w-7 p-0"
                      >
                        <X className="h-3.5 w-3.5" />
                        <span className="sr-only">{removeLabel(t, platform, row.storefront)}</span>
                      </Button>
                    )}
                  </div>
                ))}
                {!exhausted && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => handleAddStorefront(platform)}
                    disabled={disabled}
                    className="h-7 text-xs text-primary"
                  >
                    <Plus className="mr-1 h-3.5 w-3.5" />
                    {t('platformSelector.addStorefront')}
                  </Button>
                )}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
