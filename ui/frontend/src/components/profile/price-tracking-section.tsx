import { useState, type SubmitEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { CheckPricesButton } from '@/components/price-tracking/check-prices-button';
import { DefaultFields } from '@/components/price-tracking/default-fields';
import { SetupDialog } from '@/components/price-tracking/setup-dialog';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { usePriceTracking, useSavePriceDefaults } from '@/hooks/use-price-tracking';
import { useSettings } from '@/hooks/use-settings';
import { draftOf, readDraft } from '@/lib/price-defaults';
import { SyncFrequency } from '@/types';
import type { PriceTracking } from '@/types/price-tracking';

/** The user's defaults for price tracking and how often prices are checked, or
 * the first-time dialog until they are confirmed; nothing while an admin has
 * price tracking switched off. */
export function PriceTrackingSection() {
  const { data: tracking } = usePriceTracking();
  if (!tracking?.enabled) return null;
  return tracking.defaults.confirmed ? (
    <Section tracking={tracking} />
  ) : (
    <Unconfirmed tracking={tracking} />
  );
}

function Unconfirmed({ tracking }: { tracking: PriceTracking }) {
  const { t } = useTranslation('profile');
  const { data: settings } = useSettings();
  const [open, setOpen] = useState(false);
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('priceTracking.title')}</CardTitle>
        <CardDescription>{t('priceTracking.unconfirmed')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Button aria-haspopup="dialog" disabled={!settings} onClick={() => setOpen(true)}>
          {t('priceTracking.setup.title', { ns: 'games' })}
        </Button>
        {open && settings && (
          <SetupDialog
            tracking={tracking}
            dealRegion={settings.dealRegion}
            confirmLabel={t('priceTracking.save')}
            onClose={() => setOpen(false)}
            onSaved={() => setOpen(false)}
          />
        )}
      </CardContent>
    </Card>
  );
}

function Section({ tracking }: { tracking: PriceTracking }) {
  const { t } = useTranslation('profile');
  const [draft, setDraft] = useState(() => draftOf(tracking.defaults));
  const [frequency, setFrequency] = useState(tracking.defaults.frequency);
  const save = useSavePriceDefaults();
  const values = readDraft(draft);

  const submit = (e: SubmitEvent) => {
    e.preventDefault();
    if (!values) return;
    save.mutate(
      { ...values, frequency },
      {
        onSuccess: () => toast.success(t('priceTracking.saved')),
        onError: (err) => toast.error(errorText(err, t('priceTracking.saveFailed'))),
      },
    );
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('priceTracking.title')}</CardTitle>
        <CardDescription>{t('priceTracking.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} className="space-y-6">
          <DefaultFields
            storefronts={tracking.storefronts}
            value={draft}
            onChange={setDraft}
            disabled={save.isPending}
          />
          <div className="space-y-2">
            <Label htmlFor="price-frequency">{t('priceTracking.frequency')}</Label>
            <Select
              value={frequency}
              onValueChange={(f) => setFrequency(f as SyncFrequency)}
              disabled={save.isPending}
            >
              <SelectTrigger id="price-frequency" className="w-64 max-w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {Object.values(SyncFrequency).map((f) => (
                  <SelectItem key={f} value={f}>
                    {t(`storefront.frequency.${f}`, { ns: 'sync' })}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <Button type="submit" disabled={!values || save.isPending}>
            {t('priceTracking.save')}
          </Button>
        </form>
        <div className="mt-6 border-t pt-6">
          <CheckPricesButton />
        </div>
      </CardContent>
    </Card>
  );
}
