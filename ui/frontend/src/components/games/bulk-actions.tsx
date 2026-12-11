import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, buttonVariants } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { toast } from 'sonner';
import {
  useBulkUpdateUserGames,
  useBulkDeleteUserGames,
  usePools,
  useBulkAddPoolGames,
} from '@/hooks';
import { PlayStatusSelectItems } from '@/components/status-select-items';
import type { PlayStatus, SelectionMode } from '@/types';
import { ListPlus, Trash2, X } from 'lucide-react';

export interface BulkActionsProps {
  selectedIds: Set<string>;
  onClearSelection: () => void;
  onSuccess?: () => void;
  // New props for select all
  selectionMode: SelectionMode;
  visibleCount: number;
  totalCount: number;
  onSelectAllClick: () => void;
}

export function BulkActions({
  selectedIds,
  onClearSelection,
  onSuccess,
  selectionMode,
  visibleCount,
  totalCount,
  onSelectAllClick,
}: BulkActionsProps) {
  const { t } = useTranslation('games');
  const bulkUpdate = useBulkUpdateUserGames();
  const bulkDelete = useBulkDeleteUserGames();
  const { data: pools } = usePools();
  const bulkAddPoolGames = useBulkAddPoolGames();
  const [isDeleteDialogOpen, setIsDeleteDialogOpen] = useState(false);

  // Don't render if no games exist
  if (totalCount === 0) {
    return null;
  }

  const handleStatusChange = async (status: PlayStatus) => {
    try {
      await bulkUpdate.mutateAsync({
        ids: Array.from(selectedIds),
        updates: { playStatus: status },
      });
      onClearSelection();
      onSuccess?.();
    } catch (error) {
      console.error('Failed to update games:', error);
    }
  };

  const handleDelete = async () => {
    try {
      await bulkDelete.mutateAsync(Array.from(selectedIds));
      setIsDeleteDialogOpen(false);
      onClearSelection();
      onSuccess?.();
    } catch (error) {
      console.error('Failed to remove games:', error);
    }
  };

  const handleAddToPool = async (poolId: string) => {
    const ids = Array.from(selectedIds);
    try {
      await bulkAddPoolGames.mutateAsync({ poolId, userGameIds: ids });
      const pool = pools?.find((p) => p.id === poolId);
      toast.success(
        t('bulk.addedToPool', { count: ids.length, pool: pool?.name ?? t('bulk.poolFallback') }),
      );
      onClearSelection();
      onSuccess?.();
    } catch {
      toast.error(t('bulk.addToPoolFailed'));
    }
  };

  const isLoading = bulkUpdate.isPending || bulkDelete.isPending || bulkAddPoolGames.isPending;
  const selectedCount = selectedIds.size;
  const hasSelection = selectedCount > 0;

  // Determine checkbox state
  const isAllVisibleSelected =
    selectionMode === 'all-visible' ||
    (selectionMode === 'manual' && selectedCount === visibleCount && visibleCount > 0);
  const isAllCollectionSelected = selectionMode === 'all-collection';
  const isIndeterminate =
    selectionMode === 'manual' && selectedCount > 0 && selectedCount < visibleCount;
  const isChecked = isAllVisibleSelected || isAllCollectionSelected;

  // Determine label text
  const getSelectionLabel = (): string => {
    if (isAllCollectionSelected) {
      return t('bulk.allInLibrary', { count: totalCount });
    }
    if (isAllVisibleSelected) {
      // Check if visible = total (collapsed state)
      if (visibleCount === totalCount) {
        return t('bulk.allGames', { count: totalCount });
      }
      return t('bulk.allVisible', { count: visibleCount });
    }
    return t('bulk.selectAll');
  };

  return (
    <div className="flex items-center gap-4 p-3 bg-muted rounded-lg">
      {/* Select all checkbox */}
      <div className="flex items-center gap-2">
        <Checkbox
          id="select-all"
          checked={isIndeterminate ? 'indeterminate' : isChecked}
          onCheckedChange={() => onSelectAllClick()}
          disabled={isLoading}
        />
        <label htmlFor="select-all" className="text-sm font-medium cursor-pointer select-none">
          {getSelectionLabel()}
        </label>
      </div>

      {/* Show actions only when games are selected */}
      {hasSelection && (
        <>
          <div className="h-4 w-px bg-border" />

          <span className="text-sm text-muted-foreground">
            {t('bulk.selected', { count: selectedCount })}
          </span>

          {/* Bulk status change */}
          <Select
            onValueChange={(value) => handleStatusChange(value as PlayStatus)}
            disabled={isLoading}
          >
            <SelectTrigger className="w-40" aria-label={t('bulk.changeStatus')}>
              <SelectValue placeholder={t('bulk.changeStatus')} />
            </SelectTrigger>
            <SelectContent>
              <PlayStatusSelectItems />
            </SelectContent>
          </Select>

          {/* Bulk add to pool (only when the user has pools) */}
          {pools && pools.length > 0 && (
            <Select onValueChange={handleAddToPool} disabled={isLoading}>
              <SelectTrigger className="w-40" aria-label={t('bulk.addToPool')}>
                <ListPlus className="h-4 w-4" />
                <SelectValue placeholder={t('bulk.addToPool')} />
              </SelectTrigger>
              <SelectContent>
                {pools.map((pool) => (
                  <SelectItem key={pool.id} value={pool.id}>
                    {pool.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}

          {/* Remove button with confirmation */}
          <AlertDialog open={isDeleteDialogOpen} onOpenChange={setIsDeleteDialogOpen}>
            <AlertDialogTrigger asChild>
              <Button variant="destructive" size="sm" disabled={isLoading}>
                <Trash2 className="h-4 w-4 mr-1" />
                {t('remove', { ns: 'common' })}
              </Button>
            </AlertDialogTrigger>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>{t('bulk.removeTitle')}</AlertDialogTitle>
                <AlertDialogDescription>
                  {t('bulk.removeDescription', { count: selectedCount })}
                </AlertDialogDescription>
              </AlertDialogHeader>
              <AlertDialogFooter>
                <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
                <AlertDialogAction
                  onClick={handleDelete}
                  disabled={bulkDelete.isPending}
                  className={buttonVariants({ variant: 'destructive-solid' })}
                >
                  {t('remove', { ns: 'common' })}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>

          {/* Clear selection */}
          <Button variant="ghost" size="sm" onClick={onClearSelection} disabled={isLoading}>
            <X className="h-4 w-4 mr-1" />
            {t('clear', { ns: 'common' })}
          </Button>
        </>
      )}
    </div>
  );
}
