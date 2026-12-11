import { useEffect } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { PageHeader } from '@/components/layout/page-header';

export const Route = createFileRoute('/_authenticated/jobs/')({
  component: JobsPage,
});

function JobsPage() {
  const navigate = useNavigate();
  const { t } = useTranslation('sync');

  useEffect(() => {
    toast.info(t('redirect.jobsMoved'));
    navigate({ to: '/import-export', replace: true });
  }, [navigate, t]);

  return <PageHeader title={t('redirect.jobsMoved')} description={t('redirect.toImportExport')} />;
}
