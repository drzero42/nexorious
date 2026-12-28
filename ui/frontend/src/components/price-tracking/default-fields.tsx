import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { StorefrontIcon } from '@/components/ui/platform-icon';
import { useAllStorefronts } from '@/hooks/use-platforms';
import type { DefaultsDraft } from '@/lib/price-defaults';
import { parseDiscount } from '@/lib/price';
import { PlatformList } from './platform-list';

interface DefaultFieldsProps {
  /** The slugs of the storefronts whose prices can be tracked. */
  storefronts: string[];
  value: DefaultsDraft;
  onChange: (value: DefaultsDraft) => void;
  disabled?: boolean;
}

/** What to start tracking a game with, for the first-time dialog and the profile. */
export function DefaultFields({ storefronts, value, onChange, disabled }: DefaultFieldsProps) {
  const { t } = useTranslation('games');
  const id = useId();
  const { data: all = [] } = useAllStorefronts();
  return (
    <>
      <div role="group" aria-labelledby={`${id}-storefronts`} className="space-y-1">
        <p id={`${id}-storefronts`} className="text-sm font-medium">
          {t('priceTracking.fields.storefronts')}
        </p>
        <div className="flex flex-wrap gap-x-6">
          {storefronts.map((slug) => {
            const storefront = all.find((s) => s.name === slug);
            return (
              <label key={slug} className="flex min-h-9 cursor-pointer items-center gap-2 text-sm">
                <Checkbox
                  checked={value.storefronts.includes(slug)}
                  disabled={disabled}
                  onCheckedChange={(checked) =>
                    onChange({
                      ...value,
                      storefronts:
                        checked === true
                          ? [...value.storefronts, slug]
                          : value.storefronts.filter((s) => s !== slug),
                    })
                  }
                />
                {storefront && <StorefrontIcon storefront={storefront} size="sm" decorative />}
                {storefront?.display_name ?? slug}
              </label>
            );
          })}
        </div>
        {value.storefronts.length === 0 && (
          <p className="text-sm text-destructive">{t('priceTracking.fields.storefrontsNone')}</p>
        )}
      </div>
      <div className="space-y-2">
        <p className="text-sm font-medium">{t('priceTracking.fields.platforms')}</p>
        <PlatformList
          label={t('priceTracking.fields.platforms')}
          selected={value.platforms}
          onChange={(platforms) => onChange({ ...value, platforms })}
          disabled={disabled}
        />
      </div>
      <MinDiscountField
        value={value.discount}
        onChange={(discount) => onChange({ ...value, discount })}
        disabled={disabled}
      />
    </>
  );
}

interface MinDiscountFieldProps {
  /** As typed. */
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
}

export function MinDiscountField({ value, onChange, disabled }: MinDiscountFieldProps) {
  const { t } = useTranslation('games');
  const id = useId();
  return (
    <div className="space-y-2">
      <Label htmlFor={`${id}-discount`}>{t('priceTracking.minDiscount')}</Label>
      <div className="flex items-center gap-2">
        <Input
          id={`${id}-discount`}
          inputMode="numeric"
          className="w-20 tabular-nums"
          value={value}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          aria-describedby={`${id}-discount-hint`}
        />
        <span aria-hidden="true">{t('priceTracking.percent')}</span>
      </div>
      {parseDiscount(value) === null ? (
        <p id={`${id}-discount-hint`} className="text-sm text-destructive">
          {t('priceTracking.discountInvalid')}
        </p>
      ) : (
        <p id={`${id}-discount-hint`} className="text-sm text-muted-foreground">
          {t('priceTracking.minDiscountHint')}
        </p>
      )}
    </div>
  );
}
