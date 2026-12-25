import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core';
import {
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { PageHeader } from '@/components/layout/page-header';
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
import { ListChecks, Plus, XCircle } from 'lucide-react';
import { usePools, useCreatePool, useUpdatePool, useDeletePool, useReorderPools } from '@/hooks';
import { PoolCard } from '@/components/pools/pool-card';
import { PoolFormDialog, type PoolFormValues } from '@/components/pools/pool-form-dialog';
import { reorderQueue } from '@/lib/pool-queue';
import { errorText } from '@/api/error-text';
import { i18n } from '@/i18n';
import type { PoolListItem } from '@/types';

export const Route = createFileRoute('/_authenticated/pools/')({
  head: () => ({ meta: [{ title: i18n.t('pools.pageTitle', { ns: 'collections' }) }] }),
  component: PoolsIndexPage,
});

function PoolsIndexPage() {
  const { t } = useTranslation(['collections', 'common']);
  const navigate = useNavigate();
  const { data: pools, isLoading, error, refetch } = usePools();
  const createPool = useCreatePool();
  const updatePool = useUpdatePool();
  const deletePool = useDeletePool();
  const reorderPools = useReorderPools();

  const [showForm, setShowForm] = useState(false);
  const [editing, setEditing] = useState<PoolListItem | null>(null);
  const [deleting, setDeleting] = useState<PoolListItem | null>(null);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const handleSubmit = async (values: PoolFormValues) => {
    try {
      if (editing) {
        await updatePool.mutateAsync({ id: editing.id, data: values });
        toast.success(t('pools.updated'));
      } else {
        await createPool.mutateAsync(values);
        toast.success(t('pools.created'));
      }
      setShowForm(false);
      setEditing(null);
    } catch (err) {
      toast.error(errorText(err, t('pools.saveFailed')));
    }
  };

  const handleDelete = async () => {
    if (!deleting) return;
    try {
      await deletePool.mutateAsync(deleting.id);
      toast.success(t('pools.deleted'));
    } catch (err) {
      toast.error(errorText(err, t('pools.deleteFailed')));
    }
    setDeleting(null);
  };

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id || !pools) return;
    const from = pools.findIndex((p) => p.id === active.id);
    const to = pools.findIndex((p) => p.id === over.id);
    if (from < 0 || to < 0) return;
    const nextIds = reorderQueue(
      pools.map((p) => p.id),
      from,
      to,
    );
    reorderPools.mutate(nextIds, {
      onError: () => toast.error(t('pools.reorderFailed')),
    });
  };

  if (isLoading) {
    return (
      <div>
        <PageHeader title={t('pools.heading')} description={t('pools.subtitle')} />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }

  if (error) {
    return (
      <div>
        <PageHeader title={t('pools.heading')} />
        <div className="flex flex-col items-center justify-center py-12">
          <XCircle className="h-12 w-12 text-destructive" />
          <h2 className="mt-4 text-lg font-semibold">{t('pools.loadFailed')}</h2>
          <p className="text-muted-foreground">{errorText(error, t('loadFailedHint'))}</p>
          <Button onClick={() => refetch()} className="mt-4">
            {t('tryAgain')}
          </Button>
        </div>
      </div>
    );
  }

  const list = pools ?? [];

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('pools.heading')}
        description={t('pools.subtitle')}
        actions={
          <Button
            onClick={() => {
              setEditing(null);
              setShowForm(true);
            }}
          >
            <Plus className="mr-2 h-4 w-4" />
            {t('pools.create')}
          </Button>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle>{t('pools.listTitle', { total: list.length })}</CardTitle>
          <CardDescription>{t('pools.listHint')}</CardDescription>
        </CardHeader>
        <CardContent>
          {list.length === 0 ? (
            <div className="py-12 text-center">
              <ListChecks className="mx-auto h-12 w-12 text-muted-foreground" />
              <h3 className="mt-2 font-medium">{t('pools.empty')}</h3>
              <p className="text-sm text-muted-foreground">{t('pools.emptyHint')}</p>
            </div>
          ) : (
            <DndContext
              sensors={sensors}
              collisionDetection={closestCenter}
              onDragEnd={handleDragEnd}
            >
              <SortableContext items={list.map((p) => p.id)} strategy={verticalListSortingStrategy}>
                <div>
                  {list.map((pool) => (
                    <PoolCard
                      key={pool.id}
                      pool={pool}
                      onOpen={(id) => navigate({ to: '/pools/$id', params: { id } })}
                      onEdit={(p) => {
                        setEditing(p);
                        setShowForm(true);
                      }}
                      onDelete={setDeleting}
                    />
                  ))}
                </div>
              </SortableContext>
            </DndContext>
          )}
        </CardContent>
      </Card>

      <PoolFormDialog
        open={showForm}
        onOpenChange={setShowForm}
        editing={editing}
        onSubmit={handleSubmit}
        pending={createPool.isPending || updatePool.isPending}
      />

      <AlertDialog open={!!deleting} onOpenChange={(o) => !o && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('pools.deleteDialog.title')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('pools.deleteDialog.body', { name: deleting?.name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction onClick={handleDelete} variant="destructive-solid">
              {t('delete', { ns: 'common' })}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
