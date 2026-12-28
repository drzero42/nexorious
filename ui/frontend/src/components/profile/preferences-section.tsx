import { useTranslation } from 'react-i18next';
import { DealRegionSelect } from '@/components/deal-region-select';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { useSettings, useThemePreference, useUpdateSettings } from '@/hooks';
import { LANGUAGES } from '@/i18n/languages';
import { resolveSavedLanguage } from '@/i18n/resolve';
import { DATE_FORMAT_OPTIONS, type DateFormatPref } from '@/lib/format-date';
import { THEME_OPTIONS, type ThemePref } from '@/lib/theme';

export function PreferencesSection() {
  const { t } = useTranslation('profile');
  const { data: settings } = useSettings();
  const updateSettings = useUpdateSettings();
  const { pref: themePref, setPref: setThemePref } = useThemePreference();

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('preferences.title')}</CardTitle>
        <CardDescription>{t('preferences.description')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div>
          <Label htmlFor="language">{t('preferences.language.label')}</Label>
          <p className="mb-2 text-sm text-muted-foreground">{t('preferences.language.help')}</p>
          <Select
            value={resolveSavedLanguage(settings?.language)}
            onValueChange={(language) => updateSettings.mutate({ language })}
          >
            <SelectTrigger id="language" className="w-64">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="auto">{t('preferences.language.auto')}</SelectItem>
              {/* Each language under its own name, whatever the interface language. */}
              {LANGUAGES.map((l) => (
                <SelectItem key={l.code} value={l.code} lang={l.code}>
                  {l.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div>
          <Label htmlFor="dealRegion">{t('preferences.dealRegion.label')}</Label>
          <p className="mb-2 text-sm text-muted-foreground">{t('preferences.dealRegion.help')}</p>
          <DealRegionSelect
            id="dealRegion"
            value={settings?.dealRegion ?? 'us'}
            onChange={(dealRegion) => updateSettings.mutate({ dealRegion })}
          />
        </div>
        <div>
          <Label htmlFor="dateFormat">{t('preferences.dateFormat.label')}</Label>
          <p className="mb-2 text-sm text-muted-foreground">{t('preferences.dateFormat.help')}</p>
          <Select
            value={settings?.dateFormat ?? 'auto'}
            onValueChange={(value) =>
              updateSettings.mutate({ dateFormat: value as DateFormatPref })
            }
          >
            <SelectTrigger id="dateFormat" className="w-64">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {DATE_FORMAT_OPTIONS.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {o.pattern ?? t('preferences.dateFormat.auto')}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div>
          <Label htmlFor="theme">{t('preferences.theme.label')}</Label>
          <p className="mb-2 text-sm text-muted-foreground">{t('preferences.theme.help')}</p>
          <Select value={themePref} onValueChange={(value) => setThemePref(value as ThemePref)}>
            <SelectTrigger id="theme" className="w-64">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {THEME_OPTIONS.map((o) => (
                <SelectItem key={o.value} value={o.value}>
                  {t(`theme.${o.value}`, { ns: 'common' })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div>
          <Label htmlFor="keyboardShortcuts">{t('preferences.keyboardShortcuts.label')}</Label>
          <p id="keyboardShortcutsHelp" className="mb-2 text-sm text-muted-foreground">
            {t('preferences.keyboardShortcuts.help')}
          </p>
          <Switch
            id="keyboardShortcuts"
            aria-describedby="keyboardShortcutsHelp"
            checked={settings?.keyboardShortcuts ?? true}
            onCheckedChange={(keyboardShortcuts) => updateSettings.mutate({ keyboardShortcuts })}
          />
        </div>
      </CardContent>
    </Card>
  );
}
