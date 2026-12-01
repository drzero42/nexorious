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
import { useConnectGOG, useDisconnectGOG, useGOGConnection } from '@/hooks';
import { GOG_AUTH_URL } from '@/types';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  helpMarkup,
} from './connection';
import { errorText } from '@/api/error-text';

// Storefront name shown in this card's text.
const SERVICE = 'GOG';

const gogAuthCodeSchema = z.object({
  authCode: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.gog.codeRequired', { ns: 'sync' }) }),
});

type GOGAuthCodeForm = z.infer<typeof gogAuthCodeSchema>;

interface GOGConnectionCardProps {
  isConfigured: boolean;
  credentialsError?: boolean;
  onConnectionChange: () => void;
}

export function GOGConnectionCard({
  isConfigured,
  credentialsError = false,
  onConnectionChange,
}: GOGConnectionCardProps) {
  const { t } = useTranslation('sync');
  const { data: connection } = useGOGConnection();
  const connectMutation = useConnectGOG();
  const disconnectMutation = useDisconnectGOG();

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
  const isDisconnecting = disconnectMutation.isPending;
  const username = connection?.username;
  const resolvedCredentialsError = connection?.credentialsError ?? credentialsError;

  const onSubmit = async (data: GOGAuthCodeForm) => {
    try {
      const result = await connectMutation.mutateAsync(data.authCode);
      toast.success(t('connection.connectedAsToast', { service: SERVICE, name: result.username }));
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
          <CardTitle>{t('connection.title', { service: SERVICE })}</CardTitle>
          <CardDescription>
            {isConfigured
              ? t('connection.connectedDescription', { service: SERVICE })
              : t('connection.connectDescription', { service: SERVICE })}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {isConfigured && !resolvedCredentialsError ? (
          <div className="space-y-4">
            <ConnectedSummary name={username} />
            {playtimeNote}
            <DisconnectDialog
              serviceLabel={SERVICE}
              isDisconnecting={isDisconnecting}
              onDisconnect={handleDisconnect}
            />
          </div>
        ) : (
          <div className="space-y-4">
            {resolvedCredentialsError && (
              <CredentialsErrorBanner
                title={t('connection.credentialsInvalid', { service: SERVICE })}
                description={t('connection.reauthorize', { service: SERVICE })}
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
                        values={{ service: SERVICE }}
                        components={helpMarkup(GOG_AUTH_URL)}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: SERVICE })}</li>
                    <li>
                      <Trans t={t} i18nKey="cards.gog.copyUrl" components={markup} />
                    </li>
                    <li>
                      <Trans t={t} i18nKey="cards.gog.pasteUrl" components={markup} />
                    </li>
                  </ol>
                  <div className="mt-2 rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                    <Trans t={t} i18nKey="connection.authCode.singleUse" components={markup} />
                  </div>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                idleLabel={
                  resolvedCredentialsError
                    ? t('connection.reconfigure')
                    : t('connection.connect', { service: SERVICE })
                }
                pendingLabel={
                  resolvedCredentialsError
                    ? t('connection.reconfiguring')
                    : t('connection.connecting')
                }
              />
            </form>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
