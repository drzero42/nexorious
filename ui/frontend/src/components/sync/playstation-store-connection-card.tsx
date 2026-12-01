import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useConfigurePlaystationStore, useDisconnectPlaystationStore } from '@/hooks';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  helpMarkup,
} from './connection';
import { errorText } from '@/api/error-text';

const playstationStoreCredentialsSchema = z.object({
  npssoToken: z
    .string()
    .length(64, { error: () => i18n.t('cards.psn.tokenLength', { ns: 'sync' }) })
    .regex(/^[A-Za-z0-9]+$/, { error: () => i18n.t('cards.psn.tokenFormat', { ns: 'sync' }) }),
});

type PlaystationStoreCredentialsForm = z.infer<typeof playstationStoreCredentialsSchema>;

interface PlaystationStoreConnectionCardProps {
  isConfigured: boolean;
  credentialsError: boolean;
  onlineId?: string;
  onConnectionChange: () => void;
}

export function PlaystationStoreConnectionCard({
  isConfigured,
  credentialsError,
  onlineId,
  onConnectionChange,
}: PlaystationStoreConnectionCardProps) {
  const { t } = useTranslation('sync');
  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
  } = useForm<PlaystationStoreCredentialsForm>({
    resolver: zodResolver(playstationStoreCredentialsSchema),
  });

  const configureMutation = useConfigurePlaystationStore();
  const disconnectMutation = useDisconnectPlaystationStore();

  const isConfiguring = configureMutation.isPending;
  const isDisconnecting = disconnectMutation.isPending;

  const onSubmit = async (data: PlaystationStoreCredentialsForm) => {
    try {
      const result = await configureMutation.mutateAsync(data.npssoToken);

      if (!result.valid) {
        const errorMessage = result.error || t('cards.psn.configurationFailed');
        setError('npssoToken', { message: errorMessage });
        toast.error(errorMessage);
        return;
      }

      toast.success(t('connection.connectedToast', { service: 'PlayStation Network' }));
      onConnectionChange();
    } catch (err) {
      toast.error(
        errorText(err, t('connection.connectFailed', { service: 'PlayStation Network' })),
      );
    }
  };

  const handleDisconnect = async () => {
    try {
      await disconnectMutation.mutateAsync();
      toast.success(t('connection.disconnectedToast', { service: 'PlayStation Network' }));
      onConnectionChange();
    } catch (err) {
      toast.error(
        errorText(err, t('connection.disconnectFailed', { service: 'PlayStation Network' })),
      );
    }
  };

  // Show form if not configured OR credentials error (e.g. token expired)
  const showForm = !isConfigured || credentialsError;
  const markup = helpMarkup();
  const npssoTokenField = register('npssoToken');

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: 'PlayStation Network' })}</CardTitle>
          <CardDescription>
            {isConfigured
              ? t('connection.connectedDescription', { service: 'PlayStation Network' })
              : t('connection.connectDescription', { service: 'PlayStation Network' })}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {showForm ? (
          <div className="space-y-4">
            {credentialsError && (
              <CredentialsErrorBanner
                title={t('cards.psn.tokenExpired')}
                description={t('cards.psn.enterNew')}
              />
            )}

            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="npssoToken">{t('cards.psn.tokenLabel')}</Label>
                <Input
                  id="npssoToken"
                  type="password"
                  placeholder={t('cards.psn.tokenPlaceholder')}
                  {...npssoTokenField}
                  disabled={isConfiguring}
                />
                {errors.npssoToken && (
                  <p className="text-sm text-destructive">{errors.npssoToken.message}</p>
                )}

                <CodeHelpAccordion value="npsso-help" trigger={t('cards.psn.help')}>
                  <p className="font-medium text-foreground">{t('cards.psn.helpIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="cards.psn.ssoPage"
                        components={helpMarkup('https://ca.account.sony.com/api/v1/ssocookie')}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: 'PlayStation Network' })}</li>
                    <li>{t('cards.psn.copyCode')}</li>
                    <li>{t('connection.pasteAbove')}</li>
                  </ol>
                  <div className="mt-2 space-y-2">
                    <div className="rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                      <Trans t={t} i18nKey="cards.psn.securityNote" components={markup} />
                    </div>
                    <div className="rounded border border-blue-200 bg-blue-50 p-2 text-blue-800 dark:border-blue-800 dark:bg-blue-900/20 dark:text-blue-200">
                      <Trans t={t} i18nKey="cards.psn.ps3Note" components={markup} />
                    </div>
                  </div>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConfiguring}
                idleLabel={
                  credentialsError ? t('connection.reconfigure') : t('cards.psn.configure')
                }
                pendingLabel={
                  credentialsError ? t('connection.reconfiguring') : t('cards.psn.configuring')
                }
              />
            </form>
          </div>
        ) : (
          <div className="space-y-4">
            <ConnectedSummary name={onlineId} />
            <DisconnectDialog
              serviceLabel="PlayStation Network"
              isDisconnecting={isDisconnecting}
              onDisconnect={handleDisconnect}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}
