import { useState } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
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
import { Bell, Plus, Pencil, Trash2, Loader2, RotateCcw } from 'lucide-react';
import {
  useChannels,
  useEventTypes,
  useSubscriptions,
  useDeleteChannel,
  usePutSubscriptions,
  useResetSubscriptions,
} from '@/hooks/use-notifications';
import { useDateFormat } from '@/hooks';
import { useEventTypeText } from '@/hooks/use-event-type-text';
import { ChannelDialog } from './channel-dialog';
import { errorText } from '@/api/error-text';
import type { NotificationChannel } from '@/api/notifications';

export function NotificationsSection() {
  const { t } = useTranslation('profile');
  const { eventTypeLabel, categoryName } = useEventTypeText();
  const { formatDate } = useDateFormat();
  const { data: channels, isLoading: channelsLoading } = useChannels();
  const { data: eventTypes, isLoading: eventTypesLoading } = useEventTypes();
  const { data: subscriptions, isLoading: subscriptionsLoading } = useSubscriptions();

  const deleteChannel = useDeleteChannel();
  const putSubscriptions = usePutSubscriptions();
  const resetSubscriptions = useResetSubscriptions();

  // Channel dialog state
  const [channelDialogOpen, setChannelDialogOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<NotificationChannel | null>(null);

  // Delete confirm state
  const [deleteTarget, setDeleteTarget] = useState<NotificationChannel | null>(null);

  // Reset confirm state
  const [resetDialogOpen, setResetDialogOpen] = useState(false);

  const handleOpenAdd = () => {
    setEditingChannel(null);
    setChannelDialogOpen(true);
  };

  const handleOpenEdit = (channel: NotificationChannel) => {
    setEditingChannel(channel);
    setChannelDialogOpen(true);
  };

  const handleDelete = async () => {
    if (!deleteTarget) return;
    try {
      await deleteChannel.mutateAsync(deleteTarget.id);
      toast.success(t('notifications.channels.deleted'));
    } catch (err) {
      toast.error(errorText(err, t('notifications.channels.deleteFailed')));
    } finally {
      setDeleteTarget(null);
    }
  };

  const handleToggleEvent = async (type: string, currentlyOn: boolean) => {
    if (!subscriptions) return;
    const current = subscriptions.event_types;
    const next = currentlyOn ? current.filter((et) => et !== type) : [...current, type];
    try {
      await putSubscriptions.mutateAsync(next);
    } catch (err) {
      toast.error(errorText(err, t('notifications.events.updateFailed')));
    }
  };

  const handleReset = async () => {
    try {
      await resetSubscriptions.mutateAsync();
      toast.success(t('notifications.events.resetDone'));
    } catch (err) {
      toast.error(errorText(err, t('notifications.events.resetFailed')));
    } finally {
      setResetDialogOpen(false);
    }
  };

  // Group event types by category ID
  const categorised = eventTypes
    ? eventTypes.reduce<Record<string, typeof eventTypes>>((acc, et) => {
        const cat = et.category_id;
        if (!acc[cat]) acc[cat] = [];
        acc[cat].push(et);
        return acc;
      }, {})
    : {};

  const isEventsLoading = eventTypesLoading || subscriptionsLoading;

  return (
    <>
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <CardTitle className="flex items-center gap-2">
              <Bell className="h-5 w-5" />
              {t('notifications.title')}
            </CardTitle>
          </div>
        </CardHeader>

        <CardContent className="space-y-8">
          {/* ── Channels ── */}
          <section aria-label={t('notifications.channels.sectionLabel')}>
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-sm font-semibold">{t('notifications.channels.title')}</h3>
              <Button size="sm" variant="outline" onClick={handleOpenAdd}>
                <Plus className="mr-1 h-4 w-4" />
                {t('notifications.channels.add')}
              </Button>
            </div>

            {channelsLoading ? (
              <div className="space-y-2">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            ) : !channels || channels.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('notifications.channels.empty')}</p>
            ) : (
              <div className="divide-y rounded-md border">
                {channels.map((ch) => (
                  <div key={ch.id} className="flex items-center justify-between px-4 py-3">
                    <div>
                      <p className="text-sm font-medium">{ch.name}</p>
                      <p className="text-xs text-muted-foreground">
                        {t('notifications.channels.added', { date: formatDate(ch.created_at) })}
                      </p>
                    </div>
                    <div className="flex items-center gap-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => handleOpenEdit(ch)}
                        aria-label={t('notifications.channels.editLabel', { name: ch.name })}
                      >
                        <Pencil className="h-4 w-4" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setDeleteTarget(ch)}
                        aria-label={t('notifications.channels.deleteLabel', { name: ch.name })}
                      >
                        <Trash2 className="h-4 w-4 text-destructive" />
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          {/* ── Event toggles ── */}
          <section aria-label={t('notifications.events.sectionLabel')}>
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-sm font-semibold">{t('notifications.events.title')}</h3>
              <Button
                size="sm"
                variant="outline"
                onClick={() => setResetDialogOpen(true)}
                disabled={resetSubscriptions.isPending}
              >
                {resetSubscriptions.isPending ? (
                  <Loader2 className="mr-1 h-4 w-4 animate-spin" />
                ) : (
                  <RotateCcw className="mr-1 h-4 w-4" />
                )}
                {t('notifications.events.reset')}
              </Button>
            </div>

            {isEventsLoading ? (
              <div className="space-y-3">
                <Skeleton className="h-6 w-32" />
                <Skeleton className="h-8 w-full" />
                <Skeleton className="h-8 w-full" />
              </div>
            ) : (
              <div className="space-y-6">
                {Object.entries(categorised).map(([categoryId, types]) => (
                  <div key={categoryId}>
                    <h4 className="mb-3 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                      {categoryName(types[0])}
                    </h4>
                    <div className="space-y-3">
                      {types.map((et) => {
                        const isOn = subscriptions?.event_types.includes(et.type) ?? false;
                        return (
                          <div key={et.type} className="flex items-center justify-between">
                            <Label
                              htmlFor={`event-${et.type}`}
                              className="cursor-pointer text-sm font-normal"
                            >
                              {eventTypeLabel(et)}
                            </Label>
                            <Switch
                              id={`event-${et.type}`}
                              checked={isOn}
                              onCheckedChange={() => handleToggleEvent(et.type, isOn)}
                              disabled={putSubscriptions.isPending}
                              aria-label={eventTypeLabel(et)}
                            />
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ))}

                {Object.keys(categorised).length === 0 && (
                  <p className="text-sm text-muted-foreground">{t('notifications.events.empty')}</p>
                )}
              </div>
            )}
          </section>
        </CardContent>
      </Card>

      {/* Channel add/edit dialog */}
      <ChannelDialog
        open={channelDialogOpen}
        onOpenChange={setChannelDialogOpen}
        channel={editingChannel}
      />

      {/* Delete channel confirm */}
      <AlertDialog open={Boolean(deleteTarget)} onOpenChange={(v) => !v && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('notifications.deleteDialog.title')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('notifications.deleteDialog.description', { name: deleteTarget?.name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDelete}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteChannel.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('delete', { ns: 'common' })}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Reset subscriptions confirm */}
      <AlertDialog open={resetDialogOpen} onOpenChange={setResetDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('notifications.resetDialog.title')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t('notifications.resetDialog.description')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction onClick={handleReset}>
              {t('notifications.resetDialog.confirm')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
