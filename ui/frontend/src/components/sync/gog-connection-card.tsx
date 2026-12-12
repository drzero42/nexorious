import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Info } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useConnectGOG } from '@/hooks';
import { GOG_AUTH_URL, SyncStorefront } from '@/types';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  connectionState,
  helpMarkup,
  useStorefrontConnection,
  type ConnectionCardProps,
} from './connection';

const gogAuthCodeSchema = z.object({
  authCode: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.gog.codeRequired', { ns: 'sync' }) }),
});

type GOGAuthCodeForm = z.infer<typeof gogAuthCodeSchema>;

export function GOGConnectionCard({
  connected,
  credentialsError,
  disabled,
  account,
}: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const connectMutation = useConnectGOG();
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.GOG);
  const { showForm } = connectionState({ connected, credentialsError, disabled });

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    reset,
  } = useForm<GOGAuthCodeForm>({
    resolver: zodResolver(gogAuthCodeSchema),
  });

  const isConnecting = connectMutation.isPending;

  const onSubmit = async (data: GOGAuthCodeForm) => {
    const ok = await connect(() => connectMutation.mutateAsync(data.authCode), {
      setError,
      fieldFor: () => 'authCode',
    });
    if (ok) reset();
  };

  const markup = helpMarkup();
  const authCodeField = register('authCode');

  const playtimeNote = (
    <Alert>
      <Info className="h-4 w-4" />
      <AlertDescription>
        <Trans t={t} i18nKey="cards.gog.noPlaytime" components={markup} />
      </AlertDescription>
    </Alert>
  );

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: service })}</CardTitle>
          <CardDescription>
            {connected
              ? t('connection.connectedDescription', { service: service })
              : t('connection.connectDescription', { service: service })}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {!showForm ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {playtimeNote}
            <DisconnectDialog
              serviceLabel={service}
              isDisconnecting={isDisconnecting}
              onDisconnect={disconnect}
            />
          </div>
        ) : (
          <div className="space-y-4">
            {credentialsError && (
              <CredentialsErrorBanner
                title={t('connection.credentialsInvalid', { service: service })}
                description={t('connection.reauthorize', { service: service })}
              />
            )}
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              {playtimeNote}

              <div className="space-y-2">
                <Label htmlFor="authCode">{t('cards.gog.codeLabel')}</Label>
                <Input
                  id="authCode"
                  type="text"
                  placeholder={t('cards.gog.codePlaceholder')}
                  autoComplete="off"
                  {...authCodeField}
                  disabled={isConnecting}
                />
                {errors.authCode && (
                  <p className="text-sm text-destructive">{errors.authCode.message}</p>
                )}

                <CodeHelpAccordion value="gog-code-help" trigger={t('connection.authCode.help')}>
                  <p className="font-medium text-foreground">{t('cards.gog.helpIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="connection.authCode.openLogin"
                        values={{ service: service }}
                        components={helpMarkup(GOG_AUTH_URL)}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: service })}</li>
                    <li>
                      <Trans t={t} i18nKey="cards.gog.copyUrl" components={markup} />
                    </li>
                    <li>
                      <Trans t={t} i18nKey="cards.gog.pasteUrl" components={markup} />
                    </li>
                  </ol>
                  <div className="mt-2 rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                    <Trans t={t} i18nKey="connection.authCode.singleUse" components={markup} />
                  </div>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                idleLabel={
                  credentialsError
                    ? t('connection.reconfigure')
                    : t('connection.connect', { service: service })
                }
                pendingLabel={
                  credentialsError ? t('connection.reconfiguring') : t('connection.connecting')
                }
              />
            </form>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
