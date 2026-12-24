import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Button } from '@/components/ui/button';
import type { FlaggedItem } from '@/api/library-health';
import { isOrphanActionRequired, type OrphanAction } from '@/api/sync';
import { useIgnoreSmell } from '@/hooks';
import { useMatchExternalGame } from '@/hooks/use-sync';
import { OrphanDialog } from '@/components/sync/orphan-dialog';
import { useSmellText } from '@/hooks/use-smell-text';

export interface StoreEntriesTableProps {
  checkID: string;
  /** Flagged storefront entries: each carries external_game_id and the store's game. */
  items: FlaggedItem[];
  busy?: boolean;
  onView: (userGameId: string) => void;
  /** Called after an entry is rematched or ignored. */
  onChanged?: () => void;
}

/**
 * The flagged rows of a Check that flags storefront entries
 * (store-disagrees-with-match): each entry with the game its store's ID names.
 * "Use the store's game" rematches the entry alone (the sync's Match with
 * only_this_edition), asking keep or remove when the game it leaves would
 * have no storefront; Ignore covers the entry, not the game.
 */
export function StoreEntriesTable({
  checkID,
  items,
  busy = false,
  onView,
  onChanged,
}: StoreEntriesTableProps) {
  const { t } = useTranslation(['collections', 'common']);
  const { titleWithYear, storeSaysText } = useSmellText();
  const match = useMatchExternalGame();
  const ignore = useIgnoreSmell();
  const [pendingOrphan, setPendingOrphan] = useState<FlaggedItem | null>(null);
  const disabled = busy || match.isPending || ignore.isPending;

  const sendMatch = (item: FlaggedItem, orphanAction?: OrphanAction) => {
    if (!item.external_game_id || item.store_igdb_id === undefined) return;
    match.mutate(
      {
        id: item.external_game_id,
        igdbId: item.store_igdb_id,
        orphanAction,
        onlyThisEdition: true,
      },
      {
        onSuccess: () => {
          toast.success(
            t('libraryHealth.storeMatch.matched', { game: item.store_igdb_title ?? '' }),
          );
          onChanged?.();
        },
        // Other refusals are shown by the hook.
        onError: (err) => {
          if (isOrphanActionRequired(err)) setPendingOrphan(item);
        },
      },
    );
  };

  const handleIgnore = (item: FlaggedItem) => {
    if (!item.external_game_id) return;
    void ignore
      .mutateAsync({ checkID, externalGameIds: [item.external_game_id] })
      .then(() => {
        toast.success(t('libraryHealth.check.ignored'));
        onChanged?.();
      })
      .catch(() => toast.error(t('libraryHealth.check.ignoreFailed')));
  };

  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('libraryHealth.table.game')}</TableHead>
            <TableHead className="text-right">{t('libraryHealth.table.actions')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((item) => (
            <TableRow key={item.external_game_id ?? item.user_game_id}>
              <TableCell>
                <button
                  type="button"
                  className="text-left font-medium text-primary hover:underline"
                  onClick={() => onView(item.user_game_id)}
                >
                  {item.title}
                </button>
                {item.matched_year ? (
                  <span className="ml-1 text-muted-foreground">
                    {t('libraryHealth.storeMatch.year', { year: item.matched_year })}
                  </span>
                ) : null}
                <div className="text-sm text-muted-foreground">{storeSaysText(item)}</div>
              </TableCell>
              <TableCell className="space-x-2 text-right">
                <Button size="sm" disabled={disabled} onClick={() => sendMatch(item)}>
                  {t('libraryHealth.storeMatch.useStoreGame')}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={disabled}
                  onClick={() => handleIgnore(item)}
                >
                  {t('libraryHealth.table.ignore')}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>

      {pendingOrphan && (
        <OrphanDialog
          current={titleWithYear(pendingOrphan.title, pendingOrphan.matched_year)}
          subject={t('libraryHealth.storeMatch.subject', {
            entry: pendingOrphan.external_title ?? pendingOrphan.title,
            storefront: pendingOrphan.storefront_name ?? pendingOrphan.storefront ?? '',
          })}
          newTitle={titleWithYear(
            pendingOrphan.store_igdb_title ?? '',
            pendingOrphan.store_igdb_year,
          )}
          onChoose={(action) => {
            sendMatch(pendingOrphan, action);
            setPendingOrphan(null);
          }}
          onCancel={() => setPendingOrphan(null)}
        />
      )}
    </>
  );
}
