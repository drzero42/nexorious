import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { FileQuestion } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { useDocumentTitleOverride } from '@/lib/document-title';

/** What an unknown URL shows inside the app shell. */
export function NotFoundPage() {
  const { t } = useTranslation('shell');
  useDocumentTitleOverride(t('notFoundPage.pageTitle'));
  return (
    <div className="py-12 text-center">
      <div className="mx-auto max-w-md">
        <FileQuestion aria-hidden="true" className="mx-auto h-12 w-12 text-muted-foreground" />
        <h1 className="mt-4 text-2xl font-bold">{t('notFoundPage.title')}</h1>
        <p className="mt-2 text-sm text-muted-foreground">{t('notFoundPage.description')}</p>
        <div className="mt-6">
          <Button asChild>
            <Link to="/games">{t('notFoundPage.backToLibrary')}</Link>
          </Button>
        </div>
      </div>
    </div>
  );
}
