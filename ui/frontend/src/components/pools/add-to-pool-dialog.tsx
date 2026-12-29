import { useState, type SubmitEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Plus } from 'lucide-react';
import {
  usePools,
  useGamePoolMemberships,
  useAddPoolGame,
  useRemovePoolGame,
  useCreatePool,
} from '@/hooks';
import { errorText } from '@/api/error-text';
import type { PoolListItem, PoolMembership } from '@/types';

export interface MembershipRow {
  pool: PoolListItem;
  member: boolean;
}

/**
 * Merge the full pool list with this game's memberships into checkbox rows.
 * `memberships` undefined (e.g. #971 read failed) degrades to all-unchecked.
 */
// eslint-disable-next-line react-refresh/only-export-components -- co-located pure helper, unit-tested
export function mergeMembership(
  pools: PoolListItem[],
  memberships: PoolMembership[] | undefined,
): MembershipRow[] {
  const memberIds = new Set((memberships ?? []).map((m) => m.pool_id));
  return pools.map((pool) => ({ pool, member: memberIds.has(pool.id) }));
}

interface AddToPoolDialogProps {
  userGameId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function AddToPoolDialog({ userGameId, open, onOpenChange }: AddToPoolDialogProps) {
  const { t } = useTranslation('collections');
  const { data: pools } = usePools();
  const { data: memberships } = useGamePoolMemberships(open ? userGameId : undefined);
  const addGame = useAddPoolGame();
  const removeGame = useRemovePoolGame();
  const createPool = useCreatePool();
  const [newName, setNewName] = useState('');

  const rows = mergeMembership(pools ?? [], memberships);

  const toggle = (poolId: string, nextMember: boolean) => {
    const mutation = nextMember ? addGame : removeGame;
    mutation.mutate(
      { poolId, userGameId },
      { onError: () => toast.error(t('addToPool.membershipFailed')) },
    );
  };

  const isCreating = createPool.isPending || addGame.isPending;

  const handleCreate = async (e: SubmitEvent) => {
    e.preventDefault();
    const name = newName.trim();
    if (!name) return;
    try {
      const pool = await createPool.mutateAsync({ name });
      await addGame.mutateAsync({ poolId: pool.id, userGameId });
      toast.success(t('addToPool.added', { name }));
      setNewName('');
    } catch (err) {
      toast.error(errorText(err, t('addToPool.createFailed')));
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('addToPool.title')}</DialogTitle>
          <DialogDescription>{t('addToPool.description')}</DialogDescription>
        </DialogHeader>
        <div className="max-h-64 space-y-2 overflow-y-auto py-2">
          {rows.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('addToPool.empty')}</p>
          ) : (
            rows.map(({ pool, member }) => (
              <label key={pool.id} className="flex cursor-pointer items-center gap-3 py-1">
                <Checkbox checked={member} onCheckedChange={(v) => toggle(pool.id, v === true)} />
                {pool.color && (
                  <span
                    className="h-3 w-3 rounded-full border"
                    style={{ backgroundColor: pool.color }}
                  />
                )}
                <span className="flex-1">{pool.name}</span>
              </label>
            ))
          )}
        </div>
        <form
          onSubmit={(e) => void handleCreate(e)}
          className="flex items-center gap-2 border-t pt-3"
        >
          <Input
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder={t('addToPool.newPlaceholder')}
            maxLength={100}
          />
          <Button
            type="submit"
            variant="outline"
            size="sm"
            disabled={isCreating || !newName.trim()}
          >
            <Plus className="mr-1 h-4 w-4" /> {t('addToPool.create')}
          </Button>
        </form>
        <DialogFooter>
          <Button onClick={() => onOpenChange(false)}>{t('addToPool.done')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
