import { useTranslation } from 'react-i18next';
import { Checkbox } from '@/components/ui/checkbox';
import { Label } from '@/components/ui/label';
import { useSettings, useUpdateSettings } from '@/hooks';
import { DASHBOARD_SHELVES } from '@/lib/dashboard-shelves';
import type { DashboardShelfId } from '@/types/settings';

/** Which of the dashboard's shelves the user sees, a checkbox each. */
export function DashboardShelvesSetting() {
  const { t } = useTranslation(['profile', 'games']);
  const { data: settings } = useSettings();
  const { mutate, isPending, variables } = useUpdateSettings();

  // While a change is being saved it counts as made, so the next click adds to
  // it rather than to the list the server had before.
  const hidden =
    (isPending ? variables.hiddenDashboardSections : undefined) ??
    settings?.hiddenDashboardSections;

  const setShown = (shelf: DashboardShelfId, shown: boolean) =>
    mutate({
      hiddenDashboardSections: DASHBOARD_SHELVES.filter((s) =>
        s === shelf ? !shown : hidden?.includes(s),
      ),
    });

  return (
    <fieldset>
      <legend className="mb-1 text-sm leading-none font-medium">
        {t('preferences.dashboard.label')}
      </legend>
      <p className="mb-2 text-sm text-muted-foreground">{t('preferences.dashboard.help')}</p>
      <div className="space-y-2">
        {DASHBOARD_SHELVES.map((shelf) => (
          <div key={shelf} className="flex items-center">
            <Checkbox
              id={`dashboard-shelf-${shelf}`}
              checked={hidden !== undefined && !hidden.includes(shelf)}
              disabled={hidden === undefined}
              onCheckedChange={(checked) => setShown(shelf, checked === true)}
            />
            <Label htmlFor={`dashboard-shelf-${shelf}`} className="flex min-h-6 items-center pl-2">
              {t(`dashboard.shelf.${shelf}`, { ns: 'games' })}
            </Label>
          </div>
        ))}
      </div>
    </fieldset>
  );
}
