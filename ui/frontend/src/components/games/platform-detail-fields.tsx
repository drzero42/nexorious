import { useId } from 'react';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectTrigger, SelectValue } from '@/components/ui/select';
import { useTranslation } from 'react-i18next';
import { OwnershipStatusSelectItems } from '@/components/status-select-items';
import type { OwnershipStatus } from '@/types';

/** Editable per-platform ownership/acquired/hours detail. */
export interface PlatformDetail {
  ownershipStatus: OwnershipStatus;
  /** Date in `YYYY-MM-DD` form (empty string when unset). */
  acquiredDate: string;
  hoursPlayed: number;
}

export interface PlatformDetailFieldsProps {
  /** Heading for the card (e.g. "Steam / Windows"). */
  label: string;
  value: PlatformDetail;
  onChange: (next: PlatformDetail) => void;
  /** When true, the hours input is disabled and labelled "(Synced)". */
  hoursSynced?: boolean;
  disabled?: boolean;
}

/**
 * Per-platform ownership/acquired-date/hours editor, shared by the edit page
 * and the add-game wizard so both stay visually and behaviourally in sync.
 */
export function PlatformDetailFields({
  label,
  value,
  onChange,
  hoursSynced = false,
  disabled = false,
}: PlatformDetailFieldsProps) {
  const { t } = useTranslation('games');
  const id = useId();
  return (
    <div className="rounded-md border bg-muted/30 p-4">
      {/* The copy's name (e.g. "PC / Steam") wraps rather than truncating */}
      <div className="mb-3 font-medium break-words">{label}</div>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {/* Ownership Status */}
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={`${id}-ownership`} className="text-xs text-muted-foreground">
            {t('platformDetail.ownership')}
          </Label>
          <Select
            value={value.ownershipStatus}
            onValueChange={(v) => onChange({ ...value, ownershipStatus: v as OwnershipStatus })}
            disabled={disabled}
          >
            <SelectTrigger id={`${id}-ownership`}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <OwnershipStatusSelectItems />
            </SelectContent>
          </Select>
        </div>

        {/* Acquired Date */}
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={`${id}-acquired`} className="text-xs text-muted-foreground">
            {t('platformDetail.acquired')}
          </Label>
          <Input
            id={`${id}-acquired`}
            type="date"
            value={value.acquiredDate}
            onChange={(e) => onChange({ ...value, acquiredDate: e.target.value })}
            disabled={disabled}
          />
        </div>

        {/* Hours Played */}
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={`${id}-hours`} className="text-xs text-muted-foreground">
            {hoursSynced ? t('platformDetail.hoursSynced') : t('platformDetail.hours')}
          </Label>
          <div className="flex items-center gap-2">
            <Input
              id={`${id}-hours`}
              type="number"
              min="0"
              step="0.5"
              className="w-24"
              value={value.hoursPlayed}
              onChange={(e) => onChange({ ...value, hoursPlayed: parseFloat(e.target.value) || 0 })}
              disabled={disabled || hoursSynced}
            />
            <span className="text-sm text-muted-foreground">{t('platformDetail.hoursUnit')}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
