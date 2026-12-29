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
import { useHandoff } from '@/lib/browser-helper';
import {
  BrowserHelperInstallLine,
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  HandoffControls,
  helpMarkup,
  UnavailableNotice,
  UnofficialConnectionNote,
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

export function AmazonGamesConnectionCard({ state, connected, account }: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const startMutation = useStartAmazonGamesLogin();
  const connectMutation = useConnectAmazonGames();
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.AMAZON_GAMES);
  // A store this server cannot sync (no nile) shows a notice instead.
  const { status, showForm, signInError } = state;
  const [login, setLogin] = useState<AmazonGamesLoginResponse | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    setValue,
    reset,
  } = useForm<AmazonRedirectForm>({
    resolver: zodResolver(amazonRedirectSchema),
  });

  const isConnecting = connectMutation.isPending;
  const handoff = useHandoff(SyncStorefront.AMAZON_GAMES);

  /** Starts a sign-in attempt; resolves to it, or null when it could not start. */
  const startAttempt = async () => {
    try {
      const attempt = await startMutation.mutateAsync();
      setLogin(attempt);
      reset();
      return attempt;
    } catch (err) {
      toast.error(errorText(err, t('cards.amazon.startFailed')));
      return null;
    }
  };

  const handleStart = () => void startAttempt();

  const connectAttempt = async (attempt: AmazonGamesLoginResponse, redirectUrl: string) => {
    const ok = await connect(
      () => connectMutation.mutateAsync({ attemptId: attempt.attemptId, redirectUrl }),
      { setError, fieldFor: () => 'redirectUrl' },
    );
    if (ok) {
      setLogin(null);
      reset();
    }
  };

  const onSubmit = async (data: AmazonRedirectForm) => {
    if (login) await connectAttempt(login, data.redirectUrl);
  };

  // The Handoff asks the helper for the sign-in of an attempt, the one the
  // user started by hand or a new one, and connects with that attempt.
  const handoffFor = (attempt: AmazonGamesLoginResponse) =>
    handoff.start((value) => {
      setValue('redirectUrl', value);
      void handleSubmit((data) => connectAttempt(attempt, data.redirectUrl))();
    }, attempt.loginUrl);

  const startHandoff = async () => {
    const attempt = login ?? (await startAttempt());
    if (attempt) handoffFor(attempt);
  };

  const markup = helpMarkup();
  const redirectUrlField = register('redirectUrl');

  const playtimeNote = (
    <Alert>
      <Info className="h-4 w-4" />
      <AlertDescription>
        <Trans t={t} i18nKey="connection.noPlaytime" values={{ service }} components={markup} />
      </AlertDescription>
    </Alert>
  );

  // Offered wherever a sign-in is stored: connected, rejected, or with nile
  // missing from the server.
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
              : t('cards.amazon.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {status === 'unavailable' ? (
          // A sign-in stored before the store became unavailable can still be removed.
          <UnavailableNotice service={service}>{connected && disconnectButton}</UnavailableNotice>
        ) : !showForm ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {playtimeNote}
            {disconnectButton}
          </div>
        ) : (
          <div className="space-y-4">
            {signInError && (
              <CredentialsErrorBanner
                title={t('cards.amazon.signInInvalid')}
                description={t('cards.amazon.signInAgainDescription')}
              />
            )}
            {status === 'notConnected' && <UnofficialConnectionNote service={service} />}
            {playtimeNote}

            {!login ? (
              <div className="space-y-2">
                <Button
                  type="button"
                  className="w-full"
                  onClick={handleStart}
                  disabled={startMutation.isPending}
                >
                  {startMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                  {signInError ? t('cards.amazon.signInAgain') : t('cards.amazon.signIn')}
                </Button>
                <HandoffControls
                  handoff={handoff}
                  onStart={() => void startHandoff()}
                  disabled={startMutation.isPending}
                />
                <div className="text-sm text-muted-foreground">
                  <BrowserHelperInstallLine handoff={handoff} />
                </div>
              </div>
            ) : (
              <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
                <HandoffControls
                  handoff={handoff}
                  onStart={() => void startHandoff()}
                  disabled={isConnecting}
                />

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
                    disabled={isConnecting || handoff.running}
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
                  disabled={handoff.running}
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
                  onClick={handleStart}
                  disabled={startMutation.isPending || isConnecting || handoff.running}
                >
                  {t('cards.amazon.startNew')}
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
