import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { AccordionContent, AccordionItem, AccordionTrigger } from '@/components/ui/accordion';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Check } from 'lucide-react';
import type { SmellSummaryItem } from '@/api/library-health';
import { useSmellItems, useApplySmell, useApplyAllSmell, useIgnoreSmell } from '@/hooks';
import { useSmellText } from '@/hooks/use-smell-text';
import { FlaggedItemsTable } from './flagged-items-table';
import { IgnoredItems } from './ignored-items';
import { StoreEntriesTable } from './store-entries-table';

export interface CheckSectionProps {
  check: SmellSummaryItem;
  // Whether this check's flagged-item list is expanded. Owned by the page (and
  // persisted to sessionStorage) so it survives navigation; also gates the
  // lazy item fetch below.
  expanded: boolean;
  onView: (userGameId: string) => void;
  onEdit: (userGameId: string) => void;
}

export function CheckSection({ check, expanded, onView, onEdit }: CheckSectionProps) {
  const { t } = useTranslation(['collections', 'common']);
  const { checkTitle, checkDescription } = useSmellText();
  const title = checkTitle(check);
  const [confirmAll, setConfirmAll] = useState(false);
  const [showIgnored, setShowIgnored] = useState(false);
  const [page, setPage] = useState(1);

  const items = useSmellItems(check.id, page, expanded);
  const apply = useApplySmell();
  const applyAll = useApplyAllSmell();
  const ignore = useIgnoreSmell();
  const busy = apply.isPending || applyAll.isPending || ignore.isPending;

  // Zero-count checks render as a muted, non-expandable "All clear" row.
  if (check.count === 0) {
    return (
      <div className="flex items-center justify-between rounded-md border border-dashed px-4 py-3 text-muted-foreground">
        <span className="flex items-center gap-2">
          <Check className="h-4 w-4 text-success" aria-hidden />
          {title}
        </span>
        <span className="text-sm">{t('libraryHealth.check.allClear')}</span>
      </div>
    );
  }

  const flagged = items.data?.items ?? [];
  const pages = items.data?.pages ?? 0;

  const handleApply = (userGameId: string) => {
    void apply
      .mutateAsync({ checkID: check.id, userGameIds: [userGameId] })
      .then((r) => {
        toast.success(t('libraryHealth.check.applied', { applied: r.applied, skipped: r.skipped }));
        setPage(1);
      })
      .catch(() => toast.error(t('libraryHealth.check.applyFailed')));
  };

  const handleIgnore = (userGameId: string) => {
    void ignore
      .mutateAsync({ checkID: check.id, userGameIds: [userGameId] })
      .then(() => {
        toast.success(t('libraryHealth.check.ignored'));
        setPage(1);
      })
      .catch(() => toast.error(t('libraryHealth.check.ignoreFailed')));
  };

  const handleApplyAll = () => {
    setConfirmAll(false);
    void applyAll
      .mutateAsync({ checkID: check.id })
      .then((r) => {
        toast.success(t('libraryHealth.check.applied', { applied: r.applied, skipped: r.skipped }));
        setPage(1);
      })
      .catch(() => toast.error(t('libraryHealth.check.applyAllFailed')));
  };

  return (
    <>
      <AccordionItem value={check.id}>
        <AccordionTrigger>
          <span className="flex flex-1 items-center justify-between gap-3 pr-2 text-left">
            <span className="flex items-center gap-2">
              <span className="font-medium">{title}</span>
              {check.auto_fixable && (
                <Badge variant="secondary">{t('libraryHealth.check.autoFix')}</Badge>
              )}
            </span>
            <Badge>{check.count}</Badge>
          </span>
        </AccordionTrigger>
        <AccordionContent>
          <p className="mb-3 text-sm text-muted-foreground">{checkDescription(check)}</p>

          {check.auto_fixable && (
            <div className="mb-3">
              <Button
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => setConfirmAll(true)}
              >
                {t('libraryHealth.check.applyAll', { total: check.count })}
              </Button>
            </div>
          )}

          {items.isLoading ? (
            <p className="text-sm text-muted-foreground">{t('libraryHealth.check.loading')}</p>
          ) : (
            <>
              {check.per_storefront_entry ? (
                <StoreEntriesTable
                  checkID={check.id}
                  items={flagged}
                  busy={busy}
                  onView={onView}
                  onChanged={() => setPage(1)}
                />
              ) : (
                <FlaggedItemsTable
                  items={flagged}
                  autoFixable={check.auto_fixable}
                  busy={busy}
                  onApply={handleApply}
                  onIgnore={handleIgnore}
                  onView={onView}
                  onEdit={onEdit}
                />
              )}
              {pages > 1 && (
                <div className="mt-2 flex items-center justify-between">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={page <= 1 || items.isFetching}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                  >
                    {t('previous', { ns: 'common' })}
                  </Button>
                  <span className="text-sm text-muted-foreground">
                    {t('page', { ns: 'common', page, pages })}
                  </span>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={page >= pages || items.isFetching}
                    onClick={() => setPage((p) => p + 1)}
                  >
                    {t('next', { ns: 'common' })}
                  </Button>
                </div>
              )}
            </>
          )}

          <div className="mt-3">
            <Button size="sm" variant="ghost" onClick={() => setShowIgnored((v) => !v)}>
              {showIgnored
                ? t('libraryHealth.check.hideIgnored')
                : t('libraryHealth.check.showIgnored')}
            </Button>
            {showIgnored && (
              <div className="mt-2">
                <IgnoredItems checkID={check.id} />
              </div>
            )}
          </div>
        </AccordionContent>
      </AccordionItem>

      <AlertDialog open={confirmAll} onOpenChange={setConfirmAll}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('libraryHealth.check.confirmTitle')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('libraryHealth.check.confirmBody', { count: check.count, title })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction variant="destructive-solid" onClick={handleApplyAll}>
              {t('libraryHealth.check.confirm')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
