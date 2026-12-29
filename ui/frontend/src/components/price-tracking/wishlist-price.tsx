import { useTranslation } from 'react-i18next';
import { useAllStorefronts } from '@/hooks/use-platforms';
import type { PriceSummary } from '@/types/price-tracking';
import { OnTarget, ProductPrice } from './product-price';

/** A tracked game's best price on its Wishlist card, or why it has none. */
export function WishlistPrice({ summary }: { summary: PriceSummary }) {
  const { t } = useTranslation('games');
  const { data: storefronts = [] } = useAllStorefronts();
  const { best, no_price: noPrice } = summary;

  if (!best) {
    return noPrice === '' ? null : (
      <p className="text-body-sm text-muted-foreground">{t(`priceTracking.noPrice.${noPrice}`)}</p>
    );
  }
  const storefront =
    storefronts.find((s) => s.name === best.storefront)?.display_name ?? best.storefront;
  return (
    <div className="space-y-0.5">
      <div className="flex flex-wrap items-center gap-x-2">
        <ProductPrice state={best.state} price={best.price} discount={best.discount} />
        {best.on_target && <OnTarget />}
      </div>
      <p className="text-caption text-muted-foreground">{storefront}</p>
      {best.edition && (
        <p className="line-clamp-2 text-caption text-muted-foreground" title={best.edition}>
          {best.edition}
        </p>
      )}
    </div>
  );
}
