import { useTranslation } from 'react-i18next';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { DEAL_REGIONS } from '@/lib/deal-regions';

interface DealRegionSelectProps {
  id: string;
  value: string;
  onChange: (code: string) => void;
  disabled?: boolean;
}

/** Chooses the country whose prices the user sees. */
export function DealRegionSelect({ id, value, onChange, disabled }: DealRegionSelectProps) {
  const { t, i18n } = useTranslation('profile');
  // Regions in alphabetical order of their names in the interface language.
  const collator = new Intl.Collator(i18n.language);
  const regions = DEAL_REGIONS.map((code) => ({ code, name: t(`dealRegions.${code}`) })).sort(
    (a, b) => collator.compare(a.name, b.name),
  );
  return (
    <Select value={value} onValueChange={onChange} disabled={disabled}>
      <SelectTrigger id={id} className="w-64 max-w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {regions.map((r) => (
          <SelectItem key={r.code} value={r.code}>
            {r.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
