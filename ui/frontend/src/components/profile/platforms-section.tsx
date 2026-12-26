import { useTranslation } from 'react-i18next';
import { PlatformChoices } from '@/components/platform-choices';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';

/** Which platforms the user is offered where they choose one. */
export function PlatformsSection() {
  const { t } = useTranslation('profile');
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('platforms.title')}</CardTitle>
        <CardDescription>{t('platforms.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <PlatformChoices />
      </CardContent>
    </Card>
  );
}
