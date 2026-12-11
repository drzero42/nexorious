import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { PageHeader } from '@/components/layout/page-header';
import { useDocumentTitleOverride } from '@/lib/document-title';

/** What an unknown URL shows inside the app shell. */
export function NotFoundPage() {
  const { t } = useTranslation('shell');
  useDocumentTitleOverride(t('notFoundPage.pageTitle'));
  return (
    <div className="max-w-xl">
      <PageHeader title={t('notFoundPage.title')} description={t('notFoundPage.description')} />
      <Button asChild>
        <Link to="/games">{t('notFoundPage.backToLibrary')}</Link>
      </Button>
    </div>
  );
}
