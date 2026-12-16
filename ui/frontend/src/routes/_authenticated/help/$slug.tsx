import { lazy, Suspense } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useDoc } from '@/hooks';
import { Skeleton } from '@/components/ui/skeleton';
import { ApiErrorException } from '@/api/client';
import { i18n } from '@/i18n';
import { useDocumentTitleOverride } from '@/lib/document-title';
import { PageHeader } from '@/components/layout/page-header';
import { HelpBackButton } from '@/components/docs/help-back-button';

// Lazy-load the renderer so the heavy markdown stack (react-markdown + the
// micromark/mdast/hast ecosystem) is code-split into its own chunk, fetched
// only when a help page is opened rather than bundled into the main entry.
const MarkdownDoc = lazy(() =>
  import('@/components/docs/markdown-doc').then((m) => ({ default: m.MarkdownDoc })),
);

export const Route = createFileRoute('/_authenticated/help/$slug')({
  head: () => ({ meta: [{ title: i18n.t('help.pageTitle', { ns: 'shell' }) }] }),
  component: HelpDocPage,
});

// The guides the navigation links; any other help page needs its own way back.
const navGuides = new Set(['user-guide', 'admin-guide']);

const titleHeading = /^# +(.+?)\s*#*\s*$/m;

/** The guide's title: the text of its first level-one heading. */
function guideTitle(markdown: string | undefined): string | undefined {
  const heading = markdown?.match(titleHeading);
  return heading?.[1];
}

/** The guide without its title heading, which the page header shows instead. */
function guideBody(markdown: string | undefined): string {
  return (markdown ?? '').replace(titleHeading, '');
}

function DocSkeleton() {
  return (
    <div className="mx-auto max-w-5xl space-y-4 p-6">
      <Skeleton className="h-8 w-64" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-5/6" />
      <Skeleton className="h-4 w-4/6" />
    </div>
  );
}

function HelpDocPage() {
  const { t } = useTranslation('shell');
  const { slug } = Route.useParams();
  const { data, isLoading, error } = useDoc(slug);
  const title = guideTitle(data);
  useDocumentTitleOverride(title ? t('help.pageTitleNamed', { title }) : undefined);

  const backButton = navGuides.has(slug) ? undefined : <HelpBackButton />;

  if (isLoading) {
    return <DocSkeleton />;
  }

  if (error) {
    const status = error instanceof ApiErrorException ? error.status : 0;
    const message =
      status === 403
        ? t('help.forbidden')
        : status === 404
          ? t('help.notFound')
          : t('help.loadFailed');
    // Always a way back here, even on a guide: the page it failed to show is none.
    return (
      <div className="mx-auto max-w-5xl p-6">
        <PageHeader title={t('nav.help')} description={message} back={<HelpBackButton />} />
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl p-6">
      {title ? (
        <PageHeader title={title} back={backButton} />
      ) : (
        backButton && <PageHeader title={t('nav.help')} back={backButton} />
      )}
      <Suspense fallback={<DocSkeleton />}>
        <MarkdownDoc slug={slug} markdown={title ? guideBody(data) : (data ?? '')} />
      </Suspense>
    </div>
  );
}
