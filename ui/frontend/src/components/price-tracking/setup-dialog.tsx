import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '@/api/error-text';
import { DealRegionSelect } from '@/components/deal-region-select';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { useSavePriceDefaults } from '@/hooks/use-price-tracking';
import { useUpdateSettings } from '@/hooks/use-settings';
import { draftOf, readDraft } from '@/lib/price-defaults';
import type { PriceTracking } from '@/types/price-tracking';
import { DefaultFields } from './default-fields';

interface SetupDialogProps {
  tracking: PriceTracking;
  dealRegion: string;
  confirmLabel: string;
  onClose: () => void;
  /** The deal region and the defaults are saved. */
  onSaved: () => void;
}

/** Asked once, before a user first tracks a game or saves defaults: a user who never chose a
 * deal region has the default one. Mount it to open it. */
export function SetupDialog({
  tracking,
  dealRegion,
  confirmLabel,
  onClose,
  onSaved,
}: SetupDialogProps) {
  const { t } = useTranslation('games');
  const [region, setRegion] = useState(dealRegion);
  const [draft, setDraft] = useState(() => draftOf(tracking.defaults));
  const [failure, setFailure] = useState<unknown>(null);
  const updateSettings = useUpdateSettings();
  const saveDefaults = useSavePriceDefaults();
  const saving = updateSettings.isPending || saveDefaults.isPending;
  const values = readDraft(draft);

  const save = async () => {
    if (!values || saving) return;
    setFailure(null);
    try {
      if (region !== dealRegion) await updateSettings.mutateAsync({ dealRegion: region });
      await saveDefaults.mutateAsync({ ...values, frequency: tracking.defaults.frequency });
      onSaved();
    } catch (err) {
      setFailure(err);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && !saving && onClose()}>
      <DialogContent className="flex flex-col overflow-hidden sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('priceTracking.setup.title')}</DialogTitle>
          <DialogDescription>{t('priceTracking.setup.description')}</DialogDescription>
        </DialogHeader>
        <div className="-mx-6 min-h-0 space-y-6 overflow-y-auto px-6 py-2">
          <div className="space-y-2">
            <Label htmlFor="setup-deal-region">{t('priceTracking.setup.dealRegion')}</Label>
            <DealRegionSelect
              id="setup-deal-region"
              value={region}
              onChange={setRegion}
              disabled={saving}
            />
            <p className="text-sm text-muted-foreground">
              {t('priceTracking.setup.dealRegionHint')}
            </p>
          </div>
          <DefaultFields
            storefronts={tracking.storefronts}
            value={draft}
            onChange={setDraft}
            disabled={saving}
          />
        </div>
        {failure != null && (
          <p className="text-sm text-destructive">
            {errorText(failure, t('priceTracking.failed'))}
          </p>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={saving}>
            {t('cancel', { ns: 'common' })}
          </Button>
          <Button onClick={() => void save()} disabled={!values || saving}>
            {saving ? t('priceTracking.setup.saving') : confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
