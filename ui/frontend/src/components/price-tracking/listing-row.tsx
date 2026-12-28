import { useState, type SubmitEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Check, ExternalLink, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import type { PriceTrackingChange } from '@/api/price-tracking';
import { useDateFormat } from '@/hooks/use-date-format';
import { formatPrice, parsePrice, priceInput } from '@/lib/price';
import type { PriceListing } from '@/types/price-tracking';
import { ProductPrice } from './product-price';

interface ListingRowProps {
  listing: PriceListing;
  onChange: (change: PriceTrackingChange) => void;
  disabled: boolean;
}

/** One followed product: its price, its state and its maximum price. */
export function ListingRow({ listing, onChange, disabled }: ListingRowProps) {
  const { t } = useTranslation('games');
  const { formatRelativeTime } = useDateFormat();
  const [editing, setEditing] = useState(false);
  const { title, price, maxPrice } = listing;
  const maximum = maxPrice === null ? null : formatPrice(maxPrice, listing.maxPriceCurrency);

  return (
    <li className="space-y-1 py-2">
      <div className="flex items-start justify-between gap-2">
        <a
          href={listing.url}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={t('priceTracking.storePage', { title })}
          className="inline-flex min-h-6 min-w-0 items-center gap-1 text-sm font-medium underline-offset-2 hover:underline"
        >
          <span className="break-words">{title}</span>
          <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground" aria-hidden="true" />
        </a>
        <Button
          variant="ghost"
          size="icon"
          className="h-6 w-6 shrink-0"
          aria-label={t('priceTracking.removeListing', { title })}
          disabled={disabled}
          onClick={() => onChange({ kind: 'removeListing', listingId: listing.id })}
        >
          <X className="h-4 w-4" />
        </Button>
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <ProductPrice state={listing.state} price={price} discount={listing.discount} />
        {listing.onTarget && (
          <span className="inline-flex items-center gap-1 text-sm font-medium text-success">
            <Check className="h-4 w-4" aria-hidden="true" />
            {t('priceTracking.onTarget')}
          </span>
        )}
        {listing.checkedAt && (
          <span className="text-caption text-muted-foreground">
            {t('priceTracking.checkedAt', { time: formatRelativeTime(listing.checkedAt) })}
          </span>
        )}
      </div>
      {listing.maxPriceIgnored && maximum && (
        <p className="text-sm text-warning">
          {t('priceTracking.maxPriceIgnored', { price: maximum })}
        </p>
      )}
      {/* A maximum price is in the currency of the price, so it needs one. */}
      {price &&
        (editing ? (
          <MaxPriceForm
            listing={listing}
            currency={price.currency}
            onClose={() => setEditing(false)}
            onSave={(amount) => {
              setEditing(false);
              onChange({ kind: 'maxPrice', listingId: listing.id, maxPrice: amount });
            }}
          />
        ) : (
          <Button
            variant="link"
            size="sm"
            className="h-auto min-h-6 p-0"
            disabled={disabled}
            onClick={() => setEditing(true)}
            aria-label={
              maximum && !listing.maxPriceIgnored
                ? t('priceTracking.changeMaxPriceOf', { title, price: maximum })
                : t('priceTracking.setMaxPriceOf', { title })
            }
          >
            {maximum && !listing.maxPriceIgnored
              ? t('priceTracking.maxPrice', { price: maximum })
              : t('priceTracking.setMaxPrice')}
          </Button>
        ))}
    </li>
  );
}

interface MaxPriceFormProps {
  listing: PriceListing;
  currency: string;
  onSave: (maxPrice: number | null) => void;
  onClose: () => void;
}

function MaxPriceForm({ listing, currency, onSave, onClose }: MaxPriceFormProps) {
  const { t } = useTranslation('games');
  const { maxPrice, maxPriceIgnored } = listing;
  const [text, setText] = useState(
    maxPrice === null || maxPriceIgnored ? '' : priceInput(maxPrice),
  );
  const [invalid, setInvalid] = useState(false);

  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    const amount = parsePrice(text);
    if (amount === null) setInvalid(true);
    else onSave(amount);
  };

  return (
    <form onSubmit={submit} className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <Input
          autoFocus
          inputMode="decimal"
          className="h-8 w-24 tabular-nums"
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setInvalid(false);
          }}
          aria-label={t('priceTracking.maxPriceIn', { title: listing.title, currency })}
          aria-invalid={invalid}
        />
        <span className="text-sm">{currency}</span>
        <Button type="submit" size="sm">
          {t('priceTracking.save')}
        </Button>
        {maxPrice !== null && (
          <Button type="button" size="sm" variant="outline" onClick={() => onSave(null)}>
            {t('priceTracking.removeMaxPrice')}
          </Button>
        )}
        <Button type="button" size="sm" variant="ghost" onClick={onClose}>
          {t('cancel', { ns: 'common' })}
        </Button>
      </div>
      {invalid && <p className="text-sm text-destructive">{t('priceTracking.maxPriceInvalid')}</p>}
    </form>
  );
}
