import * as React from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronDown } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { cn } from '@/lib/utils';

export interface MultiSelectOption {
  value: string;
  label: string;
  icon?: React.ReactNode;
}

export interface MultiSelectFilterProps {
  label: string;
  options: MultiSelectOption[];
  selected: string[];
  onChange: (selected: string[]) => void;
  disabled?: boolean;
  className?: string;
}

export function MultiSelectFilter({
  label,
  options,
  selected,
  onChange,
  disabled = false,
  className,
}: MultiSelectFilterProps) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = React.useState(false);

  const handleToggle = (value: string) => {
    if (selected.includes(value)) {
      onChange(selected.filter((v) => v !== value));
    } else {
      onChange([...selected, value]);
    }
  };

  const displayText =
    selected.length > 0
      ? t('multiSelectFilter.withCount', { label, count: selected.length })
      : label;

  return (
    <div className={cn('relative', className)}>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            role="combobox"
            aria-expanded={open}
            // A combobox takes no name from its content, so name it outright.
            aria-label={displayText}
            disabled={disabled}
            className="justify-between"
          >
            {displayText}
            <ChevronDown
              className={cn(
                'ml-2 h-4 w-4 shrink-0 opacity-50 transition-transform',
                open && 'rotate-180',
              )}
            />
          </Button>
        </PopoverTrigger>
        <PopoverContent
          // Not portalled: keeps the popover inside the DOM tree of any modal
          // Dialog (e.g. the pool filter editor) so react-remove-scroll allows
          // wheel/trackpad scrolling. Radix Popper uses strategy:fixed, so it
          // still floats free of ancestor overflow in non-dialog usage too.
          portalled={false}
          className="max-h-[var(--radix-popover-content-available-height)] w-56 overflow-y-auto p-2"
          align="start"
        >
          {options.length === 0 ? (
            <div className="py-2 text-center text-sm text-muted-foreground">
              {t('multiSelectFilter.noOptions')}
            </div>
          ) : (
            <div className="flex flex-col gap-1">
              {options.map((option) => {
                const isSelected = selected.includes(option.value);
                return (
                  <label
                    key={option.value}
                    className="flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 hover:bg-accent"
                  >
                    <Checkbox
                      checked={isSelected}
                      onCheckedChange={() => handleToggle(option.value)}
                    />
                    {option.icon}
                    <span className="text-sm">{option.label}</span>
                  </label>
                );
              })}
            </div>
          )}
        </PopoverContent>
      </Popover>
    </div>
  );
}
