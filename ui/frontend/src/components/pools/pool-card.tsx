import { useTranslation } from 'react-i18next';
import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { Button } from '@/components/ui/button';
import { GripVertical, Pencil, Trash2, ListChecks } from 'lucide-react';
import type { PoolListItem } from '@/types';

interface PoolCardProps {
  pool: PoolListItem;
  onOpen: (id: string) => void;
  onEdit: (pool: PoolListItem) => void;
  onDelete: (pool: PoolListItem) => void;
}

export function PoolCard({ pool, onOpen, onEdit, onDelete }: PoolCardProps) {
  const { t } = useTranslation(['collections', 'common']);
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: pool.id,
  });

  return (
    <div
      ref={setNodeRef}
      data-pool-id={pool.id}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={`flex scroll-m-4 items-center justify-between gap-3 border-b py-3 ${
        isDragging ? 'opacity-50' : ''
      }`}
    >
      <button
        type="button"
        className="cursor-grab touch-none text-muted-foreground"
        aria-label={t('poolCard.dragHandle')}
        {...attributes}
        {...listeners}
      >
        <GripVertical className="h-4 w-4" />
      </button>
      <button
        type="button"
        data-list-link
        className="flex flex-1 items-center gap-3 text-left"
        onClick={() => onOpen(pool.id)}
      >
        <span
          className="h-4 w-4 shrink-0 rounded-full border"
          style={{ backgroundColor: pool.color ?? 'transparent' }}
        />
        <span className="min-w-0 flex-1 truncate font-medium">{pool.name}</span>
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          <ListChecks className="h-3 w-3" />
          {t('poolCard.counts', {
            queued: t('poolCard.queued', { count: pool.queue_count }),
            candidates: t('poolCard.candidates', { count: pool.candidate_count }),
          })}
        </span>
      </button>
      <div className="flex items-center gap-1">
        <Button variant="ghost" size="sm" onClick={() => onEdit(pool)}>
          <Pencil className="h-4 w-4" />
          <span className="sr-only">{t('edit', { ns: 'common' })}</span>
        </Button>
        <Button variant="ghost" size="sm" onClick={() => onDelete(pool)}>
          <Trash2 className="h-4 w-4 text-destructive" />
          <span className="sr-only">{t('delete', { ns: 'common' })}</span>
        </Button>
      </div>
    </div>
  );
}
