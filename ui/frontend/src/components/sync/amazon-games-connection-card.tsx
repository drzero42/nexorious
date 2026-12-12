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
import { useConnectAmazonGames, useStartAmazonGamesLogin } from '@/hooks';
import { SyncStorefront, type AmazonGamesLoginResponse } from '@/types';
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
import { errorText } from '@/api/error-text';

const amazonRedirectSchema = z.object({
  redirectUrl: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.amazon.addressRequired', { ns: 'sync' }) }),
});

type AmazonRedirectForm = z.infer<typeof amazonRedirectSchema>;

// Placeholder showing the address's shape, not words.
const REDIRECT_URL_EXAMPLE = 'amazon.com/?…authorization_code=…';

export function AmazonGamesConnectionCard({
  connected,
  credentialsError,
  disabled,
  account,
}: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const startMutation = useStartAmazonGamesLogin();
  const connectMutation = useConnectAmazonGames();
  const {
    name: service,
    connect,
    disconnect: handleDisconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.AMAZON_GAMES);
  // A store this server cannot sync (no nile) shows a notice instead.
  const { status, showForm } = connectionState({ connected, credentialsError, disabled });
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
    const ok = await connect(
      () =>
        connectMutation.mutateAsync({ attemptId: login.attemptId, redirectUrl: data.redirectUrl }),
      { setError, fieldFor: () => 'redirectUrl' },
    );
    if (ok) {
      setLogin(null);
      reset();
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
          values={{ service: service }}
          components={markup}
        />
      </AlertDescription>
    </Alert>
  );

  // Offered wherever a sign-in is stored: connected, rejected, or with nile
  // missing from the server.
  const disconnect = (
    <DisconnectDialog
      serviceLabel={service}
      isDisconnecting={isDisconnecting}
      onDisconnect={handleDisconnect}
    />
  );

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: service })}</CardTitle>
          <CardDescription>
            {connected
              ? t('connection.connectedDescription', { service: service })
              : t('cards.amazon.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {status === 'unavailable' ? (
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
                {credentialsError ? t('cards.amazon.signInAgain') : t('cards.amazon.signIn')}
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
                    <div className="mt-2 rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                      <Trans t={t} i18nKey="cards.amazon.expiry" components={markup} />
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
            {credentialsError && connected && disconnect}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
