import { lazy, Suspense, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Sparkles } from 'lucide-react';

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Skeleton } from '@/components/ui/skeleton';
import { changelogKeys, useChangelogContent } from '@/hooks';
import { isChangelogLink } from './whats-new-link';

const MarkdownDoc = lazy(() =>
  import('@/components/docs/markdown-doc').then((m) => ({ default: m.MarkdownDoc })),
);

interface WhatsNewProps {
  /** Changelog entries the user has not seen yet (`useFooterNews`). */
  hasUnseen: boolean;
}

export function WhatsNew({ hasUnseen }: WhatsNewProps) {
  const { t } = useTranslation('shell');
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [showAll, setShowAll] = useState(false);
  // A link to the changelog (the new-version push notification) opens the dialog.
  const openedByLink = isChangelogLink(useSearch({ strict: false }));
  const isOpen = open || openedByLink;

  // Content fetch is gated on the dialog being open; fetching marks releases
  // seen server-side, so we clear the dot after a successful open.
  const { data, isLoading } = useChangelogContent({ all: showAll }, isOpen);

  const scrollRef = useRef<HTMLDivElement>(null);
  const jumping = useRef(false);
  const [version, setVersion] = useState<string>();

  // The rendered changelog has one h2 per entry, in the same order.
  function versionHeadings() {
    return [...(scrollRef.current?.querySelectorAll('h2') ?? [])];
  }

  function jumpTo(next: string) {
    const box = scrollRef.current;
    const index = data?.entries.findIndex((e) => e.version === next) ?? -1;
    const heading = versionHeadings()[index];
    if (!box || !heading) return;
    const before = box.scrollTop;
    box.scrollTop += heading.getBoundingClientRect().top - box.getBoundingClientRect().top;
    // The jump's own scroll event must not replace the picked version.
    jumping.current = box.scrollTop !== before;
    setVersion(next);
  }

  // Scrolling by hand keeps the dropdown on the version being read.
  function handleScroll() {
    if (jumping.current) {
      jumping.current = false;
      return;
    }
    const box = scrollRef.current;
    if (!box || !showAll) return;
    const edge = box.getBoundingClientRect().top + 40;
    const index = versionHeadings().findLastIndex((h) => h.getBoundingClientRect().top <= edge);
    setVersion(data?.entries[Math.max(index, 0)]?.version);
  }

  function openDialog() {
    setShowAll(false);
    setOpen(true);
    // After the since-last fetch marks things seen, refresh the dot.
    void queryClient.invalidateQueries({ queryKey: changelogKeys.unseen() });
  }

  function viewFull() {
    setShowAll(true);
    // The button goes away; keep the keyboard in the notes.
    scrollRef.current?.focus();
  }

  function handleOpenChange(next: boolean) {
    setOpen(next);
    setVersion(undefined);
    if (!next) {
      void queryClient.invalidateQueries({ queryKey: changelogKeys.unseen() });
      if (openedByLink) void navigate({ to: '/dashboard', search: {}, replace: true });
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={openDialog}
        className="inline-flex min-h-6 shrink-0 items-center gap-1 text-sidebar-foreground hover:underline"
      >
        {t('whatsNew.title')}
        {hasUnseen && (
          <span
            aria-label={t('whatsNew.unseen')}
            className="ml-0.5 inline-block h-2 w-2 rounded-full bg-primary"
          />
        )}
      </button>

      <Dialog open={isOpen} onOpenChange={handleOpenChange}>
        <DialogContent
          className="flex max-h-[80vh] flex-col overflow-hidden sm:max-w-2xl"
          onOpenAutoFocus={(e) => {
            // Start in the notes, so the arrow and page keys scroll them.
            e.preventDefault();
            scrollRef.current?.focus();
          }}
        >
          <DialogHeader className="flex-row flex-wrap items-center gap-x-4 gap-y-2 space-y-0 pr-8">
            <DialogTitle className="flex items-center gap-2">
              <Sparkles className="h-4 w-4" />
              {showAll ? t('whatsNew.fullTitle') : t('whatsNew.title')}
            </DialogTitle>
            {showAll && data?.available && data.entries.length > 1 && (
              <Select value={version ?? data.entries[0].version} onValueChange={jumpTo}>
                <SelectTrigger className="w-52 sm:ml-auto" aria-label={t('whatsNew.version')}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent className="max-h-80">
                  {data.entries.map((e) => (
                    <SelectItem key={e.version} value={e.version}>
                      {e.version} — {e.date}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </DialogHeader>

          <div
            ref={scrollRef}
            role="region"
            aria-label={t('whatsNew.notes')}
            tabIndex={0}
            onScroll={handleScroll}
            className="-mr-6 min-h-0 overflow-y-auto pr-6"
          >
            {isLoading ? (
              <div className="space-y-3">
                <Skeleton className="h-5 w-48" />
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-5/6" />
              </div>
            ) : !data?.available ? (
              <p className="text-sm text-muted-foreground">{t('whatsNew.unavailable')}</p>
            ) : data.entries.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('whatsNew.upToDate')}</p>
            ) : (
              <Suspense fallback={<Skeleton className="h-24 w-full" />}>
                <MarkdownDoc markdown={data.markdown} />
              </Suspense>
            )}

            {!showAll && !isLoading && data?.available && (
              <div className="pt-2">
                <Button variant="ghost" size="sm" onClick={viewFull}>
                  {t('whatsNew.viewFull')}
                </Button>
              </div>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
