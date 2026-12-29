import { useTranslation } from 'react-i18next';
import { Check } from 'lucide-react';
import { Badge } from '@/components/ui/badge';
import { formatPrice } from '@/lib/price';
import type { ListingState, Price } from '@/types/price-tracking';

interface ProductPriceProps {
  state: ListingState;
  price: Price | null;
  discount: number;
}

/** Marks a price that meets the Price target. */
export function OnTarget() {
  const { t } = useTranslation('games');
  return (
    <span className="inline-flex items-center gap-1 text-sm font-medium text-success">
      <Check className="h-4 w-4" aria-hidden="true" />
      {t('priceTracking.onTarget')}
    </span>
  );
}

/** A product's price and discount, and its state when that isn't just a price. */
export function ProductPrice({ state, price, discount }: ProductPriceProps) {
  const { t } = useTranslation('games');
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 text-sm tabular-nums">
      {state !== 'priced' && (
        <span className={state === 'free' ? 'font-medium' : 'text-muted-foreground'}>
          {t(`priceTracking.state.${state === '' ? 'unchecked' : state}`)}
        </span>
      )}
      {price && state !== 'free' && (
        <span className="font-medium">{formatPrice(price.current, price.currency)}</span>
      )}
      {price && price.regular > price.current && (
        <>
          <s
            className="text-muted-foreground"
            aria-label={t('priceTracking.wasPrice', {
              price: formatPrice(price.regular, price.currency),
            })}
          >
            {formatPrice(price.regular, price.currency)}
          </s>
          {discount > 0 && (
            <Badge variant="muted">{t('priceTracking.discount', { percent: discount })}</Badge>
          )}
        </>
      )}
    </span>
  );
}
