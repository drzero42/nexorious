import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Copy, Loader2, AlertTriangle } from 'lucide-react';
import { useCreateApiKey } from '@/hooks';
import { i18n } from '@/i18n';
import { EXPIRY_PRESETS, expiryPresetToRFC3339, type ExpiryPreset } from '@/lib/api-key-expiry';
import { errorText } from '@/api/error-text';
import type { CreatedApiKey } from '@/api/auth';

// Messages are functions so they are translated when validation runs, not when
// this module loads.
const schema = z.object({
  name: z
    .string()
    .min(1, { error: () => i18n.t('apiKeys.nameRequired', { ns: 'profile' }) })
    .trim(),
});

type FormValues = z.infer<typeof schema>;

interface CreateApiKeyDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function CreateApiKeyDialog({ open, onOpenChange }: CreateApiKeyDialogProps) {
  const { t } = useTranslation('profile');
  const createApiKey = useCreateApiKey();
  const [created, setCreated] = useState<CreatedApiKey | null>(null);
  const [scopes, setScopes] = useState<'read' | 'write'>('write');
  const [expiry, setExpiry] = useState<ExpiryPreset>('30');

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: { name: '' },
  });

  const nameField = register('name');

  const handleClose = () => {
    // Clear the revealed key and form state, then notify the parent.
    setCreated(null);
    reset({ name: '' });
    setScopes('write');
    setExpiry('30');
    onOpenChange(false);
  };

  const onSubmit = async (values: FormValues) => {
    try {
      const result = await createApiKey.mutateAsync({
        name: values.name,
        scopes,
        expires_at: expiryPresetToRFC3339(expiry),
      });
      setCreated(result);
    } catch (err) {
      toast.error(errorText(err, t('apiKeys.createDialog.createFailed')));
    }
  };

  const handleCopy = async () => {
    if (!created) return;
    await navigator.clipboard.writeText(created.key);
    toast.success(t('apiKeys.createdDialog.copied'));
  };

  return (
    <Dialog open={open} onOpenChange={(o) => (o ? onOpenChange(true) : handleClose())}>
      <DialogContent>
        {created ? (
          <>
            <DialogHeader>
              <DialogTitle>{t('apiKeys.createdDialog.title')}</DialogTitle>
              <DialogDescription>{t('apiKeys.createdDialog.description')}</DialogDescription>
            </DialogHeader>
            <div className="space-y-3">
              <Alert variant="destructive">
                <AlertTriangle className="h-4 w-4" />
                <AlertDescription>{t('apiKeys.createdDialog.warning')}</AlertDescription>
              </Alert>
              <div className="flex items-center gap-2">
                <code className="flex-1 break-all rounded-md border bg-muted/50 p-3 font-mono text-sm">
                  {created.key}
                </code>
                <Button
                  type="button"
                  variant="outline"
                  size="icon"
                  onClick={handleCopy}
                  aria-label={t('apiKeys.createdDialog.copy')}
                >
                  <Copy className="h-4 w-4" />
                </Button>
              </div>
            </div>
            <DialogFooter>
              <Button type="button" onClick={handleClose}>
                {t('apiKeys.createdDialog.done')}
              </Button>
            </DialogFooter>
          </>
        ) : (
          <form onSubmit={handleSubmit(onSubmit)}>
            <DialogHeader>
              <DialogTitle>{t('apiKeys.createDialog.title')}</DialogTitle>
              <DialogDescription>{t('apiKeys.createDialog.description')}</DialogDescription>
            </DialogHeader>
            <div className="space-y-4 py-2">
              <div>
                <Label htmlFor="api-key-name">{t('apiKeys.createDialog.name')}</Label>
                <Input
                  id="api-key-name"
                  className="mt-1"
                  placeholder={t('apiKeys.createDialog.namePlaceholder')}
                  {...nameField}
                />
                {errors.name && (
                  <p className="mt-1 text-sm text-destructive">{errors.name.message}</p>
                )}
              </div>
              <div>
                <Label htmlFor="api-key-scopes">{t('apiKeys.createDialog.scopes')}</Label>
                <Select value={scopes} onValueChange={(v) => setScopes(v as 'read' | 'write')}>
                  <SelectTrigger id="api-key-scopes" className="mt-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="write">{t('apiKeys.createDialog.scopeWrite')}</SelectItem>
                    <SelectItem value="read">{t('apiKeys.createDialog.scopeRead')}</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div>
                <Label htmlFor="api-key-expiry">{t('apiKeys.createDialog.expiry')}</Label>
                <Select value={expiry} onValueChange={(v) => setExpiry(v as ExpiryPreset)}>
                  <SelectTrigger id="api-key-expiry" className="mt-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {EXPIRY_PRESETS.map((preset) => (
                      <SelectItem key={preset} value={preset}>
                        {preset === 'never'
                          ? t('apiKeys.createDialog.expiryNever')
                          : t('apiKeys.createDialog.expiryDays', { count: Number(preset) })}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={handleClose}>
                {t('cancel', { ns: 'common' })}
              </Button>
              <Button type="submit" disabled={createApiKey.isPending}>
                {createApiKey.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                {t('apiKeys.createDialog.create')}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
