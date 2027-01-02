import { Loader2 } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { BROWSER_HELPER_STORE_URLS, type Handoff } from '@/lib/browser-helper';
import { helpLinkProps, helpLinks } from '@/lib/help-links';
import { helpMarkup } from './help-markup';

interface HandoffControlsProps {
  handoff: Handoff;
  /** Starts the card's Handoff. */
  onStart: () => void;
  /** The card is busy (connecting, starting a sign-in) and cannot start one. */
  disabled?: boolean;
}

/**
 * A card's **Get sign-in from this browser** button (**Get my games from this
 * browser** where the Handoff hands over games), and its Handoff's state
 * while one runs. Renders nothing when the paired helper does not support the
 * card's Storefront.
 */
export function HandoffControls({ handoff, onStart, disabled }: HandoffControlsProps) {
  const { t } = useTranslation('sync');
  const { phase, available } = handoff;
  const games = handoff.handsOver === 'games';

  if (phase === 'idle') {
    if (!available) return null;
    return (
      <Button
        type="button"
        variant="outline"
        className="w-full"
        onClick={onStart}
        disabled={disabled}
      >
        {games ? t('browserHelper.getGames') : t('browserHelper.getSignIn')}
      </Button>
    );
  }

  return (
    <div role="status" className="space-y-3 rounded-lg border p-3 text-sm">
      <p className="flex items-center gap-2">
        <Loader2 className="h-4 w-4 animate-spin" />
        {phase === 'approving'
          ? t('browserHelper.approve')
          : games
            ? t('browserHelper.readGamesInTab')
            : t('browserHelper.signInInTab')}
      </p>
      <div className="flex gap-2">
        <Button type="button" variant="outline" onClick={handoff.cancel}>
          {t('browserHelper.cancel')}
        </Button>
        {phase === 'waiting' && (
          <Button type="button" onClick={handoff.check}>
            {t('browserHelper.signedIn')}
          </Button>
        )}
      </div>
    </div>
  );
}

/**
 * The help line pointing to the Browser helper's section of the user guide and
 * its store listings, shown while none has announced itself.
 */
export function BrowserHelperInstallLine({ handoff }: { handoff: Handoff }) {
  const { t } = useTranslation('sync');
  if (handoff.helperPresent) return null;
  const { anchor: firefox, icon } = helpMarkup(BROWSER_HELPER_STORE_URLS.firefox);
  const { anchor: chrome } = helpMarkup(BROWSER_HELPER_STORE_URLS.chrome);
  const guide = (
    <a
      href={helpLinks.browserHelper}
      {...helpLinkProps}
      className="text-primary underline underline-offset-4"
    />
  );
  return (
    <p>
      <Trans t={t} i18nKey="browserHelper.install" components={{ guide, firefox, chrome, icon }} />
    </p>
  );
}
