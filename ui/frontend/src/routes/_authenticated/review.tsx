import { useEffect } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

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

  return (
    <div className="flex min-h-[50vh] items-center justify-center">
      <p className="text-muted-foreground">{t('redirect.toSync')}</p>
    </div>
  );
}
