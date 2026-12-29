import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Loader2 } from 'lucide-react';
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
import { StorefrontIcon } from '@/components/ui/platform-icon';
import { useAllStorefronts } from '@/hooks/use-platforms';
import { useChangePriceTracking, useFindStorefronts } from '@/hooks/use-price-tracking';
import type { GamePriceTracking } from '@/types/price-tracking';

interface StorefrontsDialogProps {
  userGameId: string;
  game: GamePriceTracking;
  /** The user's default storefronts. */
  defaults: string[];
  onClose: () => void;
}

/** Chooses the storefronts to buy one wishlisted game from, of those that have
 * it. Mount it to open it. */
export function StorefrontsDialog({ userGameId, game, defaults, onClose }: StorefrontsDialogProps) {
  const { t, i18n } = useTranslation('games');
  const { data: all = [] } = useAllStorefronts();
  const found = useFindStorefronts(userGameId);
  // null: the default. Keeps those that can't be chosen now, as they may have
  // the game later.
  const [chosen, setChosen] = useState(game.storefrontsChosen ? game.storefronts : null);
  const [touched, setTouched] = useState(false);
  const change = useChangePriceTracking(userGameId);

  // A tracked game keeps the default it was tracked with until this is saved.
  const selected = chosen ?? (touched ? defaults : game.storefronts);
  const choose = (storefronts: string[] | null) => {
    setTouched(true);
    setChosen(storefronts);
  };
  const nameOf = (slug: string) => all.find((s) => s.name === slug)?.display_name ?? slug;
  const usable = found.data?.filter((s) => s.outcome === 'found') ?? [];
  // Each storefront once, whichever of its sellers the products are from.
  const lost = [
    ...new Set(
      game.sellers
        .filter((s) => s.listings.length > 0 && !selected.includes(s.storefront))
        .map((s) => nameOf(s.storefront)),
    ),
  ];

  // Where the tracked game is found by now, but isn't followed yet.
  const foundNow =
    game.tracked &&
    usable.some(
      ({ storefront }) =>
        selected.includes(storefront) &&
        !game.sellers.some((s) => s.storefront === storefront && s.outcome === 'found'),
    );

  const save = () => {
    if (!touched && !foundNow) return onClose();
    change.mutate(
      { kind: 'storefronts', storefronts: touched ? chosen : selected },
      { onSuccess: onClose },
    );
  };

  return (
    <Dialog open onOpenChange={(open) => !open && !change.isPending && onClose()}>
      <DialogContent className="flex flex-col overflow-hidden sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('priceTracking.storefronts.title')}</DialogTitle>
          <DialogDescription>{t('priceTracking.storefronts.description')}</DialogDescription>
        </DialogHeader>
        <div className="min-h-16 overflow-y-auto" aria-live="polite">
          {found.isFetching ? (
            <p className="flex items-center gap-2 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
              {t('priceTracking.storefronts.looking')}
            </p>
          ) : found.isError ? (
            <p className="text-sm text-destructive">
              {errorText(found.error, t('priceTracking.storefronts.failed'))}
            </p>
          ) : found.data?.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('priceTracking.nothingSold')}</p>
          ) : (
            found.data?.map(({ storefront: slug, outcome }) => {
              const storefront = all.find((s) => s.name === slug);
              const has = outcome === 'found';
              return (
                <label
                  key={slug}
                  className="flex min-h-9 cursor-pointer items-center gap-2 text-sm has-disabled:cursor-default has-disabled:text-muted-foreground"
                >
                  <Checkbox
                    checked={has && selected.includes(slug)}
                    disabled={!has || change.isPending}
                    onCheckedChange={(checked) =>
                      choose(
                        checked === true
                          ? [...selected, slug]
                          : selected.filter((name) => name !== slug),
                      )
                    }
                  />
                  {storefront && <StorefrontIcon storefront={storefront} size="sm" decorative />}
                  {has
                    ? nameOf(slug)
                    : outcome === 'not_found'
                      ? t('priceTracking.notFound', { storefront: nameOf(slug) })
                      : t('priceTracking.storefronts.noAnswer', { storefront: nameOf(slug) })}
                </label>
              );
            })
          )}
        </div>
        {!found.isFetching &&
          (found.isError || found.data?.some((s) => s.outcome === 'unanswered')) && (
            <Button
              variant="outline"
              size="sm"
              className="self-start"
              disabled={change.isPending}
              onClick={() => void found.refetch()}
            >
              {t('priceTracking.storefronts.retry')}
            </Button>
          )}
        {lost.length > 0 && (
          <p className="text-sm text-warning">
            {t('priceTracking.storefronts.lost', {
              storefronts: new Intl.ListFormat(i18n.language).format(lost),
            })}
          </p>
        )}
        {change.isError && (
          <p className="text-sm text-destructive">
            {errorText(change.error, t('priceTracking.failed'))}
          </p>
        )}
        <DialogFooter>
          {game.storefrontsChosen && (
            <Button
              variant="outline"
              className="sm:mr-auto"
              onClick={() => choose(null)}
              disabled={chosen === null || change.isPending}
            >
              {t('priceTracking.useDefault')}
            </Button>
          )}
          <Button variant="outline" onClick={onClose} disabled={change.isPending}>
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button
            onClick={save}
            disabled={
              found.isFetching ||
              change.isPending ||
              // Going back to the default is always possible.
              (chosen !== null && !usable.some((s) => chosen.includes(s.storefront)))
            }
          >
            {change.isPending ? t('priceTracking.platforms.saving') : t('priceTracking.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
