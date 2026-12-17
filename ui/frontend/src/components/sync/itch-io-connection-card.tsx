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
import { useConnectItchIO, useStartItchIOLogin } from '@/hooks';
import { SyncStorefront, type ItchIOLoginResponse } from '@/types';
import {
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  helpMarkup,
  useStorefrontConnection,
  type ConnectionCardProps,
} from './connection';
import { errorText } from '@/api/error-text';

// Where a user removes Nexorious's access on itch.io. Disconnecting here does
// not revoke the token: every Nexorious connected to the same itch.io account
// holds the same one.
const ITCH_IO_API_KEYS_URL = 'https://itch.io/user/settings/api-keys';

const itchIOCodeSchema = z.object({
  authCode: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.itchIo.codeRequired', { ns: 'sync' }) }),
});

type ItchIOCodeForm = z.infer<typeof itchIOCodeSchema>;

export function ItchIOConnectionCard({ state, connected, account }: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const startMutation = useStartItchIOLogin();
  const connectMutation = useConnectItchIO();
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.ITCH_IO);
  const { showForm, signInError } = state;
  const [login, setLogin] = useState<ItchIOLoginResponse | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    reset,
  } = useForm<ItchIOCodeForm>({
    resolver: zodResolver(itchIOCodeSchema),
  });

  const isConnecting = connectMutation.isPending;

  const handleStart = async () => {
    try {
      setLogin(await startMutation.mutateAsync());
      reset();
    } catch (err) {
      toast.error(errorText(err, t('cards.itchIo.startFailed')));
    }
  };

  const onSubmit = async (data: ItchIOCodeForm) => {
    if (!login) return;
    const ok = await connect(
      () => connectMutation.mutateAsync({ attemptId: login.attemptId, authCode: data.authCode }),
      { setError, fieldFor: () => 'authCode' },
    );
    if (ok) {
      setLogin(null);
      reset();
    }
  };

  const markup = helpMarkup();
  const authCodeField = register('authCode');

  const notes = (
    <Alert>
      <Info className="h-4 w-4" />
      <AlertDescription>
        <Trans t={t} i18nKey="connection.noPlaytime" values={{ service }} components={markup} />
      </AlertDescription>
    </Alert>
  );

  const disconnectButton = (
    <DisconnectDialog
      serviceLabel={service}
      isDisconnecting={isDisconnecting}
      onDisconnect={disconnect}
    />
  );

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service })}</CardTitle>
          <CardDescription>
            {connected
              ? t('connection.connectedDescription', { service })
              : t('cards.itchIo.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {!showForm ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {notes}
            <p className="text-sm text-muted-foreground">
              <Trans
                t={t}
                i18nKey="cards.itchIo.revokeNote"
                components={helpMarkup(ITCH_IO_API_KEYS_URL)}
              />
            </p>
            {disconnectButton}
          </div>
        ) : (
          <div className="space-y-4">
            {signInError && (
              <CredentialsErrorBanner
                title={t('cards.itchIo.signInInvalid')}
                description={t('cards.itchIo.signInAgainDescription')}
              />
            )}
            {notes}

            {!login ? (
              <Button
                type="button"
                className="w-full"
                onClick={() => void handleStart()}
                disabled={startMutation.isPending}
              >
                {startMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                {signInError ? t('cards.itchIo.signInAgain') : t('cards.itchIo.signIn')}
              </Button>
            ) : (
              <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
                <ol className="list-outside list-decimal pl-5 space-y-1 text-sm">
                  <li>
                    <Trans
                      t={t}
                      i18nKey="cards.itchIo.openSignIn"
                      components={helpMarkup(login.loginUrl)}
                    />
                  </li>
                  <li>{t('cards.itchIo.copyCode')}</li>
                  <li>{t('cards.itchIo.pasteBelow')}</li>
                </ol>

                <div className="space-y-2">
                  <Label htmlFor="itchIOAuthCode">{t('cards.itchIo.codeLabel')}</Label>
                  <Input
                    id="itchIOAuthCode"
                    type="text"
                    autoComplete="off"
                    {...authCodeField}
                    disabled={isConnecting}
                    aria-invalid={errors.authCode ? true : undefined}
                    aria-describedby={errors.authCode ? 'itchIOAuthCodeError' : undefined}
                    className={errors.authCode ? 'border-destructive' : undefined}
                  />
                  {errors.authCode && (
                    <p id="itchIOAuthCodeError" className="text-sm text-destructive">
                      {errors.authCode.message}
                    </p>
                  )}

                  <CodeHelpAccordion value="itch-io-code-help" trigger={t('cards.itchIo.help')}>
                    <p>
                      <Trans t={t} i18nKey="cards.itchIo.helpBody" components={markup} />
                    </p>
                    <div className="mt-2 rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                      <Trans t={t} i18nKey="cards.itchIo.expiry" components={markup} />
                    </div>
                  </CodeHelpAccordion>
                </div>

                <ConnectSubmitButton
                  isPending={isConnecting}
                  idleLabel={
                    signInError ? t('connection.reconfigure') : t('connection.connect', { service })
                  }
                  pendingLabel={
                    signInError ? t('connection.reconfiguring') : t('connection.connecting')
                  }
                />
                <Button
                  type="button"
                  variant="ghost"
                  className="w-full"
                  onClick={() => void handleStart()}
                  disabled={startMutation.isPending || isConnecting}
                >
                  {t('cards.itchIo.startNew')}
                </Button>
              </form>
            )}
            {signInError && connected && disconnectButton}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
