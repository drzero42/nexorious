import { useEffect } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { PageHeader } from '@/components/layout/page-header';

export const Route = createFileRoute('/_authenticated/review')({
  component: ReviewPage,
});

function ReviewPage() {
  const navigate = useNavigate();
  const { t } = useTranslation('sync');

  useEffect(() => {
    toast.info(t('redirect.reviewMoved'));
    navigate({ to: '/sync', replace: true });
  }, [navigate, t]);

  return <PageHeader title={t('redirect.reviewMoved')} description={t('redirect.toSync')} />;
}
