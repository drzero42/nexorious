import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Info, Loader2 } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import {
  useAmazonGamesConnection,
  useConnectAmazonGames,
  useDisconnectAmazonGames,
  useStartAmazonGamesLogin,
} from '@/hooks';
import type { AmazonGamesLoginResponse } from '@/types';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  helpMarkup,
} from './connection';
import { errorText } from '@/api/error-text';

// Storefront names shown in this card's text: the full name, and the short form
// some sentences use.
const SERVICE = 'Amazon Games';
const SERVICE_SHORT = 'Amazon';

const amazonRedirectSchema = z.object({
  redirectUrl: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.amazon.addressRequired', { ns: 'sync' }) }),
});

type AmazonRedirectForm = z.infer<typeof amazonRedirectSchema>;

// Placeholder showing the address's shape, not words.
const REDIRECT_URL_EXAMPLE = 'amazon.com/?…authorization_code=…';

interface AmazonGamesConnectionCardProps {
  isConfigured: boolean;
  credentialsError?: boolean;
  onConnectionChange: () => void;
}

export function AmazonGamesConnectionCard({
  isConfigured,
  credentialsError = false,
  onConnectionChange,
}: AmazonGamesConnectionCardProps) {
  const { t } = useTranslation('sync');
  const { data: connection } = useAmazonGamesConnection();
  const startMutation = useStartAmazonGamesLogin();
  const connectMutation = useConnectAmazonGames();
  const disconnectMutation = useDisconnectAmazonGames();
  const [login, setLogin] = useState<AmazonGamesLoginResponse | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    reset,
  } = useForm<AmazonRedirectForm>({
    resolver: zodResolver(amazonRedirectSchema),
  });

  const isConnecting = connectMutation.isPending;
  const isDisabled = connection?.disabled === true;
  const resolvedCredentialsError = connection?.credentialsError ?? credentialsError;

  const handleStart = async () => {
    try {
      setLogin(await startMutation.mutateAsync());
      reset();
    } catch (err) {
      toast.error(errorText(err, t('cards.amazon.startFailed')));
    }
  };

  const onSubmit = async (data: AmazonRedirectForm) => {
    if (!login) return;
    try {
      const result = await connectMutation.mutateAsync({
        attemptId: login.attemptId,
        redirectUrl: data.redirectUrl,
      });
      toast.success(
        result.username
          ? t('connection.connectedAsToast', { service: SERVICE, name: result.username })
          : t('connection.connectedShortToast', { service: SERVICE }),
      );
      setLogin(null);
      reset();
      onConnectionChange();
    } catch (err) {
      const message = errorText(err, t('connection.connectFailed', { service: SERVICE }));
      setError('redirectUrl', { message });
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
  const redirectUrlField = register('redirectUrl');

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

  // Offered wherever a sign-in is stored: connected, rejected, or with nile
  // missing from the server.
  const disconnect = (
    <DisconnectDialog
      serviceLabel={SERVICE}
      isDisconnecting={disconnectMutation.isPending}
      onDisconnect={handleDisconnect}
    />
  );

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: SERVICE })}</CardTitle>
          <CardDescription>
            {isConfigured
              ? t('connection.connectedDescription', { service: SERVICE_SHORT })
              : t('cards.amazon.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {isDisabled ? (
          <div className="space-y-4">
            <Alert>
              <Info className="h-4 w-4" />
              <AlertDescription>{t('connection.disabled', { service: SERVICE })}</AlertDescription>
            </Alert>
            {connection?.connected && disconnect}
          </div>
        ) : isConfigured && !resolvedCredentialsError ? (
          <div className="space-y-4">
            <ConnectedSummary name={connection?.username} />
            {playtimeNote}
            {disconnect}
          </div>
        ) : (
          <div className="space-y-4">
            {resolvedCredentialsError && (
              <CredentialsErrorBanner
                title={t('cards.amazon.signInInvalid')}
                description={t('cards.amazon.signInAgainDescription')}
              />
            )}
            {playtimeNote}

            {!login ? (
              <Button
                type="button"
                className="w-full"
                onClick={handleStart}
                disabled={startMutation.isPending}
              >
                {startMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                {resolvedCredentialsError
                  ? t('cards.amazon.signInAgain')
                  : t('cards.amazon.signIn')}
              </Button>
            ) : (
              <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
                <ol className="list-outside list-decimal pl-5 space-y-1 text-sm">
                  <li>
                    <Trans
                      t={t}
                      i18nKey="cards.amazon.openSignIn"
                      components={helpMarkup(login.loginUrl)}
                    />
                  </li>
                  <li>{t('cards.amazon.copyAddress')}</li>
                  <li>{t('cards.amazon.pasteBelow')}</li>
                </ol>

                <div className="space-y-2">
                  <Label htmlFor="amazonRedirectUrl">{t('cards.amazon.addressLabel')}</Label>
                  <Input
                    id="amazonRedirectUrl"
                    type="text"
                    placeholder={REDIRECT_URL_EXAMPLE}
                    autoComplete="off"
                    {...redirectUrlField}
                    disabled={isConnecting}
                    aria-invalid={errors.redirectUrl ? true : undefined}
                    aria-describedby={errors.redirectUrl ? 'amazonRedirectUrlError' : undefined}
                    className={errors.redirectUrl ? 'border-destructive' : undefined}
                  />
                  {errors.redirectUrl && (
                    <p id="amazonRedirectUrlError" className="text-sm text-destructive">
                      {errors.redirectUrl.message}
                    </p>
                  )}

                  <CodeHelpAccordion value="amazon-code-help" trigger={t('cards.amazon.help')}>
                    <p>
                      <Trans t={t} i18nKey="cards.amazon.helpBody" components={markup} />
                    </p>
                    <div className="mt-2 rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                      <Trans t={t} i18nKey="cards.amazon.expiry" components={markup} />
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
                <Button
                  type="button"
                  variant="ghost"
                  className="w-full"
                  onClick={handleStart}
                  disabled={startMutation.isPending || isConnecting}
                >
                  {t('cards.amazon.startNew')}
                </Button>
              </form>
            )}
            {resolvedCredentialsError && connection?.connected && disconnect}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
