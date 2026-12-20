import { useEffect } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Trans, useTranslation } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { PasswordInput } from '@/components/ui/password-input';
import { Label } from '@/components/ui/label';
import { Loader2, Send } from 'lucide-react';
import {
  useCreateChannel,
  useUpdateChannel,
  useTestChannel,
  useTestUrl,
} from '@/hooks/use-notifications';
import { errorText } from '@/api/error-text';
import { i18n } from '@/i18n';
import type { NotificationChannel } from '@/api/notifications';

// Messages are functions so they are translated when validation runs, not when
// this module loads.
const nameRequired = () => i18n.t('notifications.channelDialog.nameRequired', { ns: 'profile' });

const addSchema = z.object({
  name: z.string().min(1, { error: nameRequired }).trim(),
  url: z
    .string()
    .min(1, { error: () => i18n.t('notifications.channelDialog.urlRequired', { ns: 'profile' }) })
    .trim(),
});

const editSchema = z.object({
  name: z.string().min(1, { error: nameRequired }).trim(),
  url: z.string().trim(),
});

const codeMarkup = { code: <code className="rounded bg-muted px-1" /> };

type AddFormValues = z.infer<typeof addSchema>;
type EditFormValues = z.infer<typeof editSchema>;

interface ChannelDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  channel?: NotificationChannel | null;
}

interface ChannelDialogFormProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  channel?: NotificationChannel | null;
  isEdit: boolean;
}

// Inner component that owns useForm — rendered with a key so it remounts (and
// re-initialises with the correct resolver) whenever the add↔edit mode changes.
function ChannelDialogForm({ open, onOpenChange, channel, isEdit }: ChannelDialogFormProps) {
  const { t } = useTranslation('profile');
  const createChannel = useCreateChannel();
  const updateChannel = useUpdateChannel();
  const testChannel = useTestChannel();
  const testUrl = useTestUrl();

  const {
    register,
    handleSubmit,
    reset,
    getValues,
    formState: { errors },
  } = useForm<AddFormValues | EditFormValues>({
    resolver: zodResolver(isEdit ? editSchema : addSchema),
    defaultValues: { name: channel?.name ?? '', url: '' },
  });

  const nameField = register('name');
  const urlField = register('url');

  // Reset form when dialog opens or the channel being edited changes
  useEffect(() => {
    if (open) {
      reset({ name: channel?.name ?? '', url: '' });
    }
  }, [open, channel, reset]);

  const onSubmit = async (values: AddFormValues | EditFormValues) => {
    try {
      if (isEdit && channel) {
        const data: { name?: string; url?: string } = { name: values.name };
        if (values.url) {
          data.url = values.url;
        }
        await updateChannel.mutateAsync({ id: channel.id, data });
        toast.success(t('notifications.channelDialog.updated'));
      } else {
        await createChannel.mutateAsync({
          name: values.name,
          url: values.url as string,
        });
        toast.success(t('notifications.channelDialog.created'));
      }
      onOpenChange(false);
    } catch (err) {
      toast.error(errorText(err, t('notifications.channelDialog.saveFailed')));
    }
  };

  const handleTest = async () => {
    const typedUrl = getValues('url').trim();
    try {
      if (typedUrl) {
        // URL field has a value — test the typed URL without saving
        await testUrl.mutateAsync(typedUrl);
      } else if (isEdit && channel) {
        // Edit mode with blank URL field — test the already-saved channel URL
        await testChannel.mutateAsync(channel.id);
      } else {
        // Add mode with blank URL — nothing to test yet
        toast.error(t('notifications.channelDialog.testNeedsUrl'));
        return;
      }
      toast.success(t('notifications.channelDialog.testSent'));
    } catch (err) {
      toast.error(errorText(err, t('notifications.channelDialog.testFailed')));
    }
  };

  const isPending = createChannel.isPending || updateChannel.isPending;
  const isTestPending = testChannel.isPending || testUrl.isPending;

  return (
    <form onSubmit={handleSubmit(onSubmit)} className="space-y-4 py-2">
      <div className="space-y-2">
        <Label htmlFor="channel-name">{t('notifications.channelDialog.name')}</Label>
        <Input
          id="channel-name"
          placeholder={t('notifications.channelDialog.namePlaceholder')}
          {...nameField}
          disabled={isPending}
        />
        {errors.name && <p className="text-sm text-destructive">{errors.name.message}</p>}
      </div>

      <div className="space-y-2">
        <Label htmlFor="channel-url">
          {isEdit
            ? t('notifications.channelDialog.urlOptional')
            : t('notifications.channelDialog.url')}
        </Label>
        <PasswordInput
          id="channel-url"
          variant="secret"
          placeholder={
            isEdit
              ? t('notifications.channelDialog.urlPlaceholderEdit')
              : t('notifications.channelDialog.urlPlaceholderAdd')
          }
          autoComplete="off"
          {...urlField}
          disabled={isPending}
        />
        {errors.url && <p className="text-sm text-destructive">{errors.url.message}</p>}
        <p className="text-xs text-muted-foreground">
          <Trans t={t} i18nKey="notifications.channelDialog.urlHelp" components={codeMarkup} />
        </p>
      </div>

      <DialogFooter className="gap-2 sm:gap-0">
        <Button type="button" variant="outline" onClick={handleTest} disabled={isTestPending}>
          {isTestPending ? (
            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
          ) : (
            <Send className="mr-2 h-4 w-4" />
          )}
          {t('notifications.channelDialog.sendTest')}
        </Button>
        <Button variant="outline" type="button" onClick={() => onOpenChange(false)}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button type="submit" disabled={isPending}>
          {isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          {isEdit ? t('notifications.channelDialog.save') : t('notifications.channelDialog.add')}
        </Button>
      </DialogFooter>
    </form>
  );
}

export function ChannelDialog({ open, onOpenChange, channel }: ChannelDialogProps) {
  const { t } = useTranslation('profile');
  const isEdit = Boolean(channel);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {isEdit
              ? t('notifications.channelDialog.editTitle')
              : t('notifications.channelDialog.addTitle')}
          </DialogTitle>
          <DialogDescription>
            {isEdit
              ? t('notifications.channelDialog.editDescription')
              : t('notifications.channelDialog.addDescription')}
          </DialogDescription>
        </DialogHeader>

        {/* key ensures useForm remounts with the correct resolver when mode switches */}
        <ChannelDialogForm
          key={isEdit ? 'edit' : 'add'}
          open={open}
          onOpenChange={onOpenChange}
          channel={channel}
          isEdit={isEdit}
        />
      </DialogContent>
    </Dialog>
  );
}
