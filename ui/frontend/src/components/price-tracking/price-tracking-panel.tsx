import { useState, type SubmitEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Loader2, Search, Tag } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import type { PriceTrackingChange } from '@/api/price-tracking';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { StorefrontIcon } from '@/components/ui/platform-icon';
import { Skeleton } from '@/components/ui/skeleton';
import { useJobEndedWatch } from '@/hooks/use-job-ended-watch';
import { useAllPlatforms, useAllStorefronts } from '@/hooks/use-platforms';
import {
  useChangePriceTracking,
  useGamePriceTracking,
  usePriceTracking,
} from '@/hooks/use-price-tracking';
import { useSettings } from '@/hooks/use-settings';
import { parseDiscount } from '@/lib/price';
import { JobType } from '@/types';
import type { GamePriceTracking, PriceSeller, PriceTracking } from '@/types/price-tracking';
import { CheckPricesButton } from './check-prices-button';
import { ListingRow } from './listing-row';
import { ProductChooser } from './product-chooser';
import { SetupDialog } from './setup-dialog';
import { StorefrontsDialog } from './storefronts-dialog';
import { WantedPlatformsDialog } from './wanted-platforms-dialog';

interface PriceTrackingPanelProps {
  userGameId: string;
  title: string;
}

/** Price tracking of a wishlisted game, on its page; nothing while an admin has
 * price tracking switched off. */
export function PriceTrackingPanel(props: PriceTrackingPanelProps) {
  const { data: tracking } = usePriceTracking();
  if (!tracking?.enabled) return null;
  return <Panel {...props} tracking={tracking} />;
}

function Panel({
  userGameId,
  title,
  tracking,
}: PriceTrackingPanelProps & { tracking: PriceTracking }) {
  const { t } = useTranslation('games');
  const { data: game, isError } = useGamePriceTracking(userGameId);
  const { data: settings } = useSettings();
  const { data: platforms = [] } = useAllPlatforms();
  const { data: storefronts = [] } = useAllStorefronts();
  const change = useChangePriceTracking(userGameId);
  const [dialog, setDialog] = useState<'setup' | 'platforms' | 'storefronts' | 'stop' | null>(null);
  // Shows what a check on schedule or after a change of deal region found.
  useJobEndedWatch(JobType.PRICE_CHECK);

  const make = (c: PriceTrackingChange) =>
    change.mutate(c, {
      onError: (err) => toast.error(errorText(err, t('priceTracking.failed'))),
    });
  const starting = change.isPending && change.variables.kind === 'track';

  if (!game) {
    return isError ? (
      <p className="text-sm text-destructive">{t('priceTracking.loadFailed')}</p>
    ) : (
      <Skeleton className="h-24 w-full" />
    );
  }

  const wanted = game.platforms.map(
    (name) => platforms.find((p) => p.name === name)?.display_name ?? name,
  );

  // In the order they are offered in.
  const from = tracking.storefronts
    .filter((slug) => game.storefronts.includes(slug))
    .map((slug) => storefronts.find((s) => s.name === slug)?.display_name ?? slug);

  return (
    <section aria-label={t('priceTracking.title')} className="space-y-4">
      <div className="space-y-1">
        <Wanted
          label={t('priceTracking.wantedOn')}
          values={wanted}
          changeLabel={t('priceTracking.changePlatforms')}
          disabled={change.isPending || !settings}
          onChange={() => setDialog('platforms')}
        />
        <Wanted
          label={t('priceTracking.buyFrom')}
          values={from}
          changeLabel={t('priceTracking.changeStorefronts')}
          disabled={change.isPending || !settings}
          onChange={() => setDialog('storefronts')}
        />
      </div>

      {game.tracked ? (
        <>
          {/* Starts over when the server's value changes. */}
          <MinDiscount
            key={game.minDiscount}
            percent={game.minDiscount}
            onSave={(percent) => make({ kind: 'minDiscount', percent })}
            disabled={change.isPending}
          />
          <Sellers
            userGameId={userGameId}
            title={title}
            game={game}
            onChange={make}
            disabled={change.isPending}
          />
          <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-4">
            <CheckPricesButton />
            <Button
              variant="destructive"
              size="sm"
              disabled={change.isPending}
              onClick={() => setDialog('stop')}
            >
              {t('priceTracking.stop')}
            </Button>
          </div>
        </>
      ) : (
        <div className="space-y-2">
          <Button
            size="sm"
            variant="outline"
            // The dialog asks to confirm the deal region, so it must be known.
            disabled={change.isPending || !settings}
            onClick={() =>
              tracking.defaults.confirmed ? make({ kind: 'track' }) : setDialog('setup')
            }
          >
            {starting ? (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            ) : (
              <Tag className="mr-2 h-4 w-4" />
            )}
            {starting ? t('priceTracking.tracking') : t('priceTracking.track')}
          </Button>
          <p className="text-sm text-muted-foreground">{t('priceTracking.trackHint')}</p>
        </div>
      )}

      {dialog === 'setup' && settings && (
        <SetupDialog
          forGame
          tracking={tracking}
          dealRegion={settings.dealRegion}
          confirmLabel={t('priceTracking.setup.confirm')}
          onClose={() => setDialog(null)}
          onSaved={() => {
            setDialog(null);
            make({ kind: 'track' });
          }}
        />
      )}
      {dialog === 'platforms' && (
        <WantedPlatformsDialog
          userGameId={userGameId}
          game={game}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'storefronts' && (
        <StorefrontsDialog
          userGameId={userGameId}
          game={game}
          defaults={tracking.defaults.storefronts}
          onClose={() => setDialog(null)}
        />
      )}
      <AlertDialog open={dialog === 'stop'} onOpenChange={(open) => !open && setDialog(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('priceTracking.stopTitle')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('priceTracking.stopDescription', { title })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction variant="destructive-solid" onClick={() => make({ kind: 'stop' })}>
              {t('priceTracking.stop')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}

interface WantedProps {
  label: string;
  values: string[];
  /** Names the button that changes them. */
  changeLabel: string;
  disabled: boolean;
  onChange: () => void;
}

/** What the game is wanted on or from, with a button to change it. */
function Wanted({ label, values, changeLabel, disabled, onChange }: WantedProps) {
  const { t } = useTranslation('games');
  return (
    <div className="flex flex-wrap items-baseline gap-x-2">
      <span className="text-sm text-muted-foreground">{label}</span>
      <span className="text-sm font-medium">{values.join(', ')}</span>
      <Button
        variant="link"
        size="sm"
        className="h-auto min-h-6 p-0"
        aria-haspopup="dialog"
        aria-label={changeLabel}
        disabled={disabled}
        onClick={onChange}
      >
        {t('priceTracking.change')}
      </Button>
    </div>
  );
}

interface MinDiscountProps {
  percent: number;
  onSave: (percent: number) => void;
  disabled: boolean;
}

function MinDiscount({ percent, onSave, disabled }: MinDiscountProps) {
  const { t } = useTranslation('games');
  const [text, setText] = useState(String(percent));
  const value = parseDiscount(text);
  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    if (value !== null) onSave(value);
  };
  return (
    <form onSubmit={submit} className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <Label htmlFor="min-discount" className="text-sm font-normal text-muted-foreground">
          {t('priceTracking.minDiscount')}
        </Label>
        <Input
          id="min-discount"
          inputMode="numeric"
          className="h-8 w-16 tabular-nums"
          value={text}
          disabled={disabled}
          onChange={(e) => setText(e.target.value)}
          aria-invalid={value === null}
        />
        <span aria-hidden="true">{t('priceTracking.percent')}</span>
        {value !== null && value !== percent && (
          <Button type="submit" size="sm" disabled={disabled}>
            {t('priceTracking.save')}
          </Button>
        )}
      </div>
      {value === null && (
        <p className="text-sm text-destructive">{t('priceTracking.discountInvalid')}</p>
      )}
    </form>
  );
}

interface SellersProps extends PriceTrackingPanelProps {
  game: GamePriceTracking;
  onChange: (change: PriceTrackingChange) => void;
  disabled: boolean;
}

function Sellers({ userGameId, title, game, onChange, disabled }: SellersProps) {
  const { t } = useTranslation('games');
  const { data: storefronts = [] } = useAllStorefronts();
  const [choosing, setChoosing] = useState<PriceSeller | null>(null);
  // One that wasn't to be asked sells nothing for the wanted platforms, or isn't one
  // to buy this game from.
  const shown = game.sellers.filter(
    (s) => s.outcome !== '' || s.neverAsked || s.listings.length > 0,
  );
  const has = shown.filter((s) => s.outcome === 'found' || s.listings.length > 0);
  const without = shown.filter((s) => !has.includes(s));
  const whyWithout = (s: PriceSeller) => {
    if (s.neverAsked) return t('priceTracking.neverAsked', { storefront: s.sellerName });
    return s.outcome === 'not_found'
      ? t('priceTracking.notFound', { storefront: s.sellerName })
      : t('priceTracking.unanswered', { storefront: s.sellerName });
  };

  if (shown.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('priceTracking.nothingSold')}</p>;
  }
  return (
    <div className="space-y-4">
      {has.map((s) => {
        const storefront = storefronts.find((sf) => sf.name === s.storefront);
        const name = s.sellerName;
        return (
          <section key={s.seller} aria-label={name} className="border-t pt-4">
            <div className="flex items-center justify-between gap-2">
              <h3 className="flex items-center gap-2 text-heading-md">
                {storefront && <StorefrontIcon storefront={storefront} size="sm" decorative />}
                {name}
              </h3>
              <Button
                variant="ghost"
                size="sm"
                aria-haspopup="dialog"
                aria-label={t('priceTracking.findProductOn', { storefront: name })}
                disabled={disabled}
                onClick={() => setChoosing(s)}
              >
                <Search className="mr-2 h-4 w-4" />
                {t('priceTracking.findProduct')}
              </Button>
            </div>
            {s.listings.length > 0 ? (
              <ul className="divide-y">
                {s.listings.map((l) => (
                  <ListingRow key={l.id} listing={l} onChange={onChange} disabled={disabled} />
                ))}
              </ul>
            ) : (
              <Button
                variant="link"
                size="sm"
                className="h-auto min-h-6 px-0 py-2"
                aria-haspopup="dialog"
                disabled={disabled}
                onClick={() => setChoosing(s)}
              >
                {t('priceTracking.chooseProduct')}
              </Button>
            )}
          </section>
        );
      })}
      {without.length > 0 && (
        <ul className="space-y-1 border-t pt-4">
          {without.map((s) => (
            <li key={s.seller} className="flex flex-wrap items-baseline gap-x-2 text-sm">
              <span className="text-muted-foreground">{whyWithout(s)}</span>
              <Button
                variant="link"
                size="sm"
                className="h-auto min-h-6 p-0"
                aria-haspopup="dialog"
                aria-label={t('priceTracking.searchOn', { storefront: s.sellerName })}
                disabled={disabled}
                onClick={() => setChoosing(s)}
              >
                {t('priceTracking.search')}
              </Button>
            </li>
          ))}
        </ul>
      )}
      {choosing && (
        <ProductChooser
          userGameId={userGameId}
          title={title}
          seller={choosing.seller}
          sellerName={choosing.sellerName}
          onClose={() => setChoosing(null)}
        />
      )}
    </div>
  );
}
