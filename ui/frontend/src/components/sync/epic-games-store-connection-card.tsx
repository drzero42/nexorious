import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Info } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useConnectEpicGamesStore, useDisconnect } from '@/hooks';
import { EPIC_AUTH_URL, SyncStorefront } from '@/types';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  helpMarkup,
  type ConnectionCardProps,
} from './connection';
import { errorText } from '@/api/error-text';

// Storefront names shown in this card's text: the full name, and the short form
// some sentences use.
const SERVICE = 'Epic Games Store';
const SERVICE_SHORT = 'Epic Games';

const epicGamesStoreAuthCodeSchema = z.object({
  authCode: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.epic.codeRequired', { ns: 'sync' }) }),
});

type EpicGamesStoreAuthCodeForm = z.infer<typeof epicGamesStoreAuthCodeSchema>;

interface EpicGamesStoreConnectionCardProps extends ConnectionCardProps {
  /** This server cannot sign in to or sync Epic Games Store (no legendary). */
  disabled: boolean;
}

export function EpicGamesStoreConnectionCard({
  connected,
  credentialsError,
  account,
  disabled,
  onConnectionChange,
}: EpicGamesStoreConnectionCardProps) {
  const { t } = useTranslation('sync');
  const connectMutation = useConnectEpicGamesStore();
  const disconnectMutation = useDisconnect(SyncStorefront.EPIC_GAMES_STORE);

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
  const isDisconnecting = disconnectMutation.isPending;

  const onSubmit = async (data: EpicGamesStoreAuthCodeForm) => {
    try {
      const result = await connectMutation.mutateAsync(data.authCode);
      toast.success(
        result.account
          ? t('connection.connectedAsToast', { service: SERVICE_SHORT, name: result.account })
          : t('connection.connectedShortToast', { service: SERVICE_SHORT }),
      );
      reset();
      onConnectionChange();
    } catch (err) {
      const message = errorText(err, t('connection.connectFailed', { service: SERVICE }));
      setError('authCode', { message });
      toast.error(message);
    }
  };

  const handleDisconnect = async () => {
    try {
      await disconnectMutation.mutateAsync();
      toast.success(t('connection.disconnectedToast', { service: SERVICE }));
      onConnectionChange();
    } catch (err) {
      toast.error(errorText(err, t('connection.disconnectFailed', { service: SERVICE })));
    }
  };

  const markup = helpMarkup();
  const authCodeField = register('authCode');

  // Offered wherever a sign-in is stored: connected, or with legendary
  // missing from the server.
  const disconnect = (
    <DisconnectDialog
      serviceLabel={SERVICE}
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
          values={{ service: SERVICE }}
          components={markup}
        />
      </AlertDescription>
    </Alert>
  );

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: SERVICE })}</CardTitle>
          <CardDescription>
            {connected
              ? t('connection.connectedDescription', { service: SERVICE })
              : t('connection.connectDescription', { service: SERVICE })}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {disabled ? (
          // A sign-in stored before legendary went away can still be removed.
          <div className="space-y-4">
            <Alert>
              <Info className="h-4 w-4" />
              <AlertDescription>{t('connection.disabled', { service: SERVICE })}</AlertDescription>
            </Alert>
            {connected && disconnect}
          </div>
        ) : connected && !credentialsError ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {playtimeNote}
            {disconnect}
          </div>
        ) : (
          <div className="space-y-4">
            {credentialsError && (
              <CredentialsErrorBanner
                title={t('connection.credentialsInvalid', { service: SERVICE_SHORT })}
                description={t('connection.reauthorize', { service: SERVICE_SHORT })}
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
                        values={{ service: SERVICE_SHORT }}
                        components={helpMarkup(EPIC_AUTH_URL)}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: SERVICE_SHORT })}</li>
                    <li>
                      <Trans t={t} i18nKey="cards.epic.jsonResponse" components={markup} />
                    </li>
                    <li>{t('cards.epic.copyCode')}</li>
                  </ol>
                  <div className="mt-2 rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                    <Trans t={t} i18nKey="connection.authCode.singleUse" components={markup} />
                  </div>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                idleLabel={
                  credentialsError
                    ? t('connection.reconfigure')
                    : t('connection.connect', { service: SERVICE })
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
