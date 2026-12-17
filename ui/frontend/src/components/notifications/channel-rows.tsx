import type { ReactNode } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { Pencil, Send, Trash2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { useDateFormat } from '@/hooks';
import { useTestPushChannel } from '@/hooks/use-notifications';
import { errorText } from '@/api/error-text';
import type { NotificationChannel, PushChannel } from '@/api/notifications';

interface ChannelRowProps {
  name: string;
  kindLabel: string;
  createdAt: string;
  onDelete: () => void;
  /** The kind's own actions, shown before Delete. */
  children: ReactNode;
}

// The layout every channel row shares: its name, kind and date, its kind's
// actions and Delete.
function ChannelRow({ name, kindLabel, createdAt, onDelete, children }: ChannelRowProps) {
  const { t } = useTranslation('profile');
  const { formatDate } = useDateFormat();
  return (
    <div className="flex items-center justify-between px-4 py-3">
      <div>
        <p className="text-sm font-medium">{name}</p>
        <p className="text-xs text-muted-foreground">
          {kindLabel}
          {' · '}
          {t('notifications.channels.added', { date: formatDate(createdAt) })}
        </p>
      </div>
      <div className="flex items-center gap-1">
        {children}
        <Button
          variant="ghost"
          size="sm"
          onClick={onDelete}
          aria-label={t('notifications.channels.deleteLabel', { name })}
        >
          <Trash2 className="h-4 w-4 text-destructive" />
        </Button>
      </div>
    </div>
  );
}

interface ShoutrrrChannelRowProps {
  channel: NotificationChannel;
  onEdit: () => void;
  onDelete: () => void;
}

/** A Shoutrrr channel: edited (and tested) in the channel dialog. */
export function ShoutrrrChannelRow({ channel, onEdit, onDelete }: ShoutrrrChannelRowProps) {
  const { t } = useTranslation('profile');
  return (
    <ChannelRow
      name={channel.name}
      kindLabel={t('notifications.channels.kindShoutrrr')}
      createdAt={channel.created_at}
      onDelete={onDelete}
    >
      <Button
        variant="ghost"
        size="sm"
        onClick={onEdit}
        aria-label={t('notifications.channels.editLabel', { name: channel.name })}
      >
        <Pencil className="h-4 w-4" />
      </Button>
    </ChannelRow>
  );
}

interface PushChannelRowProps {
  channel: PushChannel;
  onRename: () => void;
  onDelete: () => void;
}

/** A push channel (a browser): tested from its row, and renamed. */
export function PushChannelRow({ channel, onRename, onDelete }: PushChannelRowProps) {
  const { t } = useTranslation('profile');
  const testPush = useTestPushChannel();

  const handleTest = async () => {
    try {
      await testPush.mutateAsync(channel.id);
      toast.success(t('notifications.push.testSent'));
    } catch (err) {
      toast.error(errorText(err, t('notifications.push.testFailed')));
    }
  };

  return (
    <ChannelRow
      name={channel.name}
      kindLabel={t('notifications.channels.kindPush')}
      createdAt={channel.created_at}
      onDelete={onDelete}
    >
      <Button
        variant="ghost"
        size="sm"
        onClick={handleTest}
        disabled={testPush.isPending}
        aria-label={t('notifications.channels.testLabel', { name: channel.name })}
      >
        <Send className="h-4 w-4" />
      </Button>
      <Button
        variant="ghost"
        size="sm"
        onClick={onRename}
        aria-label={t('notifications.channels.renameLabel', { name: channel.name })}
      >
        <Pencil className="h-4 w-4" />
      </Button>
    </ChannelRow>
  );
}
