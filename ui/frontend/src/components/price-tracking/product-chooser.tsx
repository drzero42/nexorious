import { useState, type SubmitEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { ExternalLink, Loader2 } from 'lucide-react';
import { errorText } from '@/api/error-text';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useAllPlatforms } from '@/hooks/use-platforms';
import { useChangePriceTracking, usePriceProducts } from '@/hooks/use-price-tracking';
import { ProductPrice } from './product-price';

interface ProductChooserProps {
  userGameId: string;
  title: string;
  seller: string;
  /** What the seller is called. */
  sellerName: string;
  onClose: () => void;
}

/** Chooses the products of a seller to follow the price of. Mount it to open it. */
export function ProductChooser({
  userGameId,
  title,
  seller,
  sellerName,
  onClose,
}: ProductChooserProps) {
  const { t } = useTranslation('games');
  const [text, setText] = useState(title);
  const [query, setQuery] = useState(title);
  const [selected, setSelected] = useState<string[]>([]);
  const { data: platforms = [] } = useAllPlatforms();
  const products = usePriceProducts(userGameId, seller, query);
  const change = useChangePriceTracking(userGameId);

  const search = (e: SubmitEvent) => {
    e.preventDefault();
    const next = text.trim() || title;
    // What is chosen but no longer shown would be added unseen.
    setSelected([]);
    if (next === query) void products.refetch();
    else setQuery(next);
  };

  const add = () =>
    change.mutate(
      { kind: 'addListings', seller, productIds: selected },
      { onSuccess: () => onClose() },
    );

  const platformNames = (names: string[]) =>
    names.map((n) => platforms.find((p) => p.name === n)?.display_name ?? n).join(', ');

  return (
    <Dialog open onOpenChange={(open) => !open && !change.isPending && onClose()}>
      <DialogContent className="flex flex-col overflow-hidden sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('priceTracking.chooser.title', { storefront: sellerName })}</DialogTitle>
          <DialogDescription>{t('priceTracking.chooser.description')}</DialogDescription>
        </DialogHeader>
        <form onSubmit={search} className="space-y-2">
          <Label htmlFor="product-query">{t('priceTracking.chooser.query')}</Label>
          <div className="flex gap-2">
            <Input id="product-query" value={text} onChange={(e) => setText(e.target.value)} />
            <Button type="submit" variant="outline" disabled={products.isFetching}>
              {t('priceTracking.chooser.search')}
            </Button>
          </div>
        </form>

        <div className="-mx-6 min-h-24 overflow-y-auto px-6" aria-live="polite">
          {products.isFetching ? (
            <p className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
              {t('priceTracking.chooser.searching', { storefront: sellerName })}
            </p>
          ) : products.isError ? (
            <p className="text-sm text-destructive">
              {errorText(
                products.error,
                t('priceTracking.chooser.failed', { storefront: sellerName }),
              )}
            </p>
          ) : products.data?.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('priceTracking.chooser.empty')}</p>
          ) : (
            <ul className="divide-y">
              {products.data?.map((p) => (
                <li key={p.id} className="flex items-start gap-2 py-2">
                  <label className="flex min-w-0 flex-1 cursor-pointer items-start gap-3 has-disabled:cursor-default">
                    <Checkbox
                      className="mt-0.5"
                      checked={p.listed || selected.includes(p.id)}
                      disabled={p.listed || change.isPending}
                      onCheckedChange={(checked) =>
                        setSelected(
                          checked === true
                            ? [...selected, p.id]
                            : selected.filter((id) => id !== p.id),
                        )
                      }
                    />
                    <span className="min-w-0 space-y-0.5">
                      <span className="block text-sm font-medium break-words">{p.title}</span>
                      <ProductPrice state={p.state} price={p.price} discount={p.discount} />
                      <span className="block text-caption text-muted-foreground">
                        {p.listed
                          ? t('priceTracking.chooser.listed')
                          : t('priceTracking.chooser.platforms', {
                              platforms: platformNames(p.platforms),
                            })}
                      </span>
                    </span>
                  </label>
                  <Button variant="ghost" size="icon" asChild>
                    <a
                      href={p.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      aria-label={t('priceTracking.storePage', { title: p.title })}
                    >
                      <ExternalLink className="h-4 w-4" />
                    </a>
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>

        {change.isError && (
          <p className="text-sm text-destructive">
            {errorText(change.error, t('priceTracking.failed'))}
          </p>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={change.isPending}>
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button onClick={add} disabled={selected.length === 0 || change.isPending}>
            {change.isPending
              ? t('priceTracking.chooser.adding')
              : t('priceTracking.chooser.add', { count: selected.length })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
