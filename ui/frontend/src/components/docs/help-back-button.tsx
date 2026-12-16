import { useCanGoBack, useRouter } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { ArrowLeft } from 'lucide-react';
import { Button } from '@/components/ui/button';

/**
 * The way back from a help page the navigation does not list: to the previous
 * page in the app's history, or to the user guide when there is none (the page
 * was opened directly, e.g. from a link outside the app). An installed app has
 * no browser back button.
 */
export function HelpBackButton() {
  const { t } = useTranslation('shell');
  const router = useRouter();
  const canGoBack = useCanGoBack();

  const goBack = () => {
    if (canGoBack) {
      router.history.back();
    } else {
      void router.navigate({ to: '/help/$slug', params: { slug: 'user-guide' } });
    }
  };

  return (
    <Button variant="ghost" size="sm" onClick={goBack}>
      <ArrowLeft className="h-4 w-4" />
      {t('help.back')}
    </Button>
  );
}
