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
import { useConnectEpicGamesStore } from '@/hooks';
import { EPIC_AUTH_URL, SyncStorefront } from '@/types';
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

const epicGamesStoreAuthCodeSchema = z.object({
  authCode: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.epic.codeRequired', { ns: 'sync' }) }),
});

type EpicGamesStoreAuthCodeForm = z.infer<typeof epicGamesStoreAuthCodeSchema>;

export function EpicGamesStoreConnectionCard({
  connected,
  credentialsError,
  disabled,
  account,
}: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const connectMutation = useConnectEpicGamesStore();
  const {
    name: service,
    connect,
    disconnect: handleDisconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.EPIC_GAMES_STORE);
  // A store this server cannot sync (no legendary) shows a notice instead.
  const { status, showForm } = connectionState({ connected, credentialsError, disabled });

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    reset,
  } = useForm<EpicGamesStoreAuthCodeForm>({
    resolver: zodResolver(epicGamesStoreAuthCodeSchema),
  });

  const isConnecting = connectMutation.isPending;

  const onSubmit = async (data: EpicGamesStoreAuthCodeForm) => {
    const ok = await connect(() => connectMutation.mutateAsync(data.authCode), {
      setError,
      fieldFor: () => 'authCode',
    });
    if (ok) reset();
  };

  const markup = helpMarkup();
  const authCodeField = register('authCode');

  // Offered wherever a sign-in is stored: connected, or with legendary
  // missing from the server.
  const disconnect = (
    <DisconnectDialog
      serviceLabel={service}
      isDisconnecting={isDisconnecting}
      onDisconnect={handleDisconnect}
    />
  );

  const playtimeNote = (
    <Alert>
      <Info className="h-4 w-4" />
      <AlertDescription>
        <Trans
          t={t}
          i18nKey="connection.noPlaytime"
          values={{ service: service }}
          components={markup}
        />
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
        {status === 'unavailable' ? (
          // A sign-in stored before legendary went away can still be removed.
          <div className="space-y-4">
            <Alert>
              <Info className="h-4 w-4" />
              <AlertDescription>{t('connection.disabled', { service: service })}</AlertDescription>
            </Alert>
            {connected && disconnect}
          </div>
        ) : !showForm ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {playtimeNote}
            {disconnect}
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
                <Label htmlFor="authCode">{t('connection.authCode.label')}</Label>
                <Input
                  id="authCode"
                  type="text"
                  placeholder={t('cards.epic.codePlaceholder')}
                  autoComplete="off"
                  {...authCodeField}
                  disabled={isConnecting}
                />
                {errors.authCode && (
                  <p className="text-sm text-destructive">{errors.authCode.message}</p>
                )}

                <CodeHelpAccordion value="epic-code-help" trigger={t('connection.authCode.help')}>
                  <p className="font-medium text-foreground">{t('cards.epic.helpIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="connection.authCode.openLogin"
                        values={{ service: service }}
                        components={helpMarkup(EPIC_AUTH_URL)}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: service })}</li>
                    <li>
                      <Trans t={t} i18nKey="cards.epic.jsonResponse" components={markup} />
                    </li>
                    <li>{t('cards.epic.copyCode')}</li>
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
