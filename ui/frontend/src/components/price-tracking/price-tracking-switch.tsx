import { useTranslation } from 'react-i18next';
import { Tag } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { usePriceTracking, useSwitchPriceTracking } from '@/hooks/use-price-tracking';

/** The admin's switch for price tracking on the whole server. */
export function PriceTrackingSwitch() {
  const { t } = useTranslation('admin');
  const { data: tracking } = usePriceTracking();
  const change = useSwitchPriceTracking();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Tag className="h-5 w-5" />
          {t('maintenance.priceTracking.title')}
        </CardTitle>
        <CardDescription>{t('maintenance.priceTracking.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <div className="flex items-center justify-between gap-4">
          <div>
            <Label htmlFor="price-tracking-switch">{t('maintenance.priceTracking.label')}</Label>
            <p id="price-tracking-detail" className="text-sm text-muted-foreground">
              {t('maintenance.priceTracking.detail')}
            </p>
          </div>
          <Switch
            id="price-tracking-switch"
            aria-describedby="price-tracking-detail"
            checked={tracking?.enabled ?? false}
            disabled={!tracking || change.isPending}
            onCheckedChange={(on) =>
              change.mutate(on, {
                onError: (err) =>
                  toast.error(errorText(err, t('maintenance.priceTracking.failed'))),
              })
            }
          />
        </div>
      </CardContent>
    </Card>
  );
}
