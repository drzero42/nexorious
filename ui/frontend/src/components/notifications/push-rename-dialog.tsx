import { useState } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import { Loader2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { useRenamePushChannel } from '@/hooks/use-notifications';
import { errorText } from '@/api/error-text';
import type { PushChannel } from '@/api/notifications';

interface PushRenameDialogProps {
  channel: PushChannel | null;
  onClose: () => void;
}

/** Renames a push channel. Mounted with a key per channel, so its name resets. */
export function PushRenameDialog({ channel, onClose }: PushRenameDialogProps) {
  const { t } = useTranslation('profile');
  const rename = useRenamePushChannel();
  const [name, setName] = useState(channel?.name ?? '');

  const handleSave = async (e: React.SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!channel || !name.trim()) return;
    try {
      await rename.mutateAsync({ id: channel.id, name: name.trim() });
      toast.success(t('notifications.push.renamed'));
      onClose();
    } catch (err) {
      toast.error(errorText(err, t('notifications.push.renameFailed')));
    }
  };

  return (
    <Dialog open={Boolean(channel)} onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={handleSave} className="space-y-4">
          <DialogHeader>
            <DialogTitle>{t('notifications.push.renameDialog.title')}</DialogTitle>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="push-channel-name">{t('notifications.push.renameDialog.name')}</Label>
            <Input
              id="push-channel-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button type="submit" disabled={!name.trim() || rename.isPending}>
              {rename.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('notifications.push.renameDialog.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
