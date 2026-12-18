import { useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Copy, Info, Loader2 } from 'lucide-react';
import { Trans, useTranslation } from 'react-i18next';
import { useConnectMicrosoftStore, useStartMicrosoftStoreLogin } from '@/hooks';
import { SyncStorefront, type MicrosoftStoreLoginResponse } from '@/types';
import {
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  UnofficialConnectionNote,
  helpMarkup,
  useStorefrontConnection,
  type ConnectionCardProps,
} from './connection';
import { errorText } from '@/api/error-text';

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

/**
 * The Microsoft Store connection card. Signing in takes no pasting: the card
 * shows a code, the user enters it at Microsoft in any browser, and the card
 * asks the server until Microsoft says they have.
 */
export function MicrosoftStoreConnectionCard({ state, connected, account }: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const startMutation = useStartMicrosoftStoreLogin();
  const connectMutation = useConnectMicrosoftStore();
  const {
    name: service,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.MICROSOFT_STORE);
  const { status, showForm, signInError } = state;
  const [login, setLogin] = useState<MicrosoftStoreLoginResponse | null>(null);
  const [expired, setExpired] = useState(false);

  // The sign-in being waited on. A newer sign-in, or the card going away,
  // replaces it, and the older wait stops at its next turn.
  const waitingFor = useRef<string | null>(null);
  useEffect(
    () => () => {
      waitingFor.current = null;
    },
    [],
  );

  const waitForCode = async (signIn: MicrosoftStoreLoginResponse) => {
    const deadline = Date.now() + signIn.expiresIn * 1000;
    while (waitingFor.current === signIn.attemptId) {
      await sleep(signIn.interval * 1000);
      if (waitingFor.current !== signIn.attemptId) return;
      if (Date.now() > deadline) {
        setExpired(true);
        break;
      }
      try {
        const connection = await connectMutation.mutateAsync(signIn.attemptId);
        if (!connection) continue;
        if (waitingFor.current !== signIn.attemptId) return;
        toast.success(
          connection.account
            ? t('connection.connectedAsToast', { service, name: connection.account })
            : t('connection.connectedToast', { service }),
        );
      } catch (err) {
        if (waitingFor.current !== signIn.attemptId) return;
        toast.error(errorText(err, t('connection.connectFailed', { service })));
      }
      break;
    }
    if (waitingFor.current === signIn.attemptId) {
      waitingFor.current = null;
      setLogin(null);
    }
  };

  const handleStart = async () => {
    waitingFor.current = null;
    setExpired(false);
    try {
      const signIn = await startMutation.mutateAsync();
      waitingFor.current = signIn.attemptId;
      setLogin(signIn);
      void waitForCode(signIn);
    } catch (err) {
      setLogin(null);
      toast.error(errorText(err, t('cards.microsoftStore.startFailed')));
    }
  };

  const copyCode = async (code: string) => {
    try {
      await navigator.clipboard.writeText(code);
      toast.success(t('cards.microsoftStore.codeCopied'));
    } catch {
      // The code is on screen; a browser that refuses the clipboard loses nothing.
    }
  };

  const markup = helpMarkup();

  const notes = (
    <Alert>
      <Info className="h-4 w-4" />
      <AlertDescription>
        <Trans t={t} i18nKey="cards.microsoftStore.scope" components={markup} />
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
              : t('cards.microsoftStore.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {!showForm ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {notes}
            {disconnectButton}
          </div>
        ) : (
          <div className="space-y-4">
            {signInError && (
              <CredentialsErrorBanner
                title={t('cards.microsoftStore.signInInvalid')}
                description={t('cards.microsoftStore.signInAgainDescription')}
              />
            )}
            {status === 'notConnected' && <UnofficialConnectionNote service={service} />}
            {notes}
            {expired && (
              <p role="alert" className="text-sm text-destructive">
                {t('cards.microsoftStore.expired')}
              </p>
            )}

            {!login ? (
              <Button
                type="button"
                className="w-full"
                onClick={() => void handleStart()}
                disabled={startMutation.isPending}
              >
                {startMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                {signInError
                  ? t('cards.microsoftStore.signInAgain')
                  : t('cards.microsoftStore.signIn')}
              </Button>
            ) : (
              <div className="space-y-4">
                <ol className="list-outside list-decimal pl-5 space-y-2 text-sm">
                  <li>
                    <Trans
                      t={t}
                      i18nKey="cards.microsoftStore.openLink"
                      components={helpMarkup(login.verificationUri)}
                    />
                  </li>
                  <li>
                    {t('cards.microsoftStore.enterCode')}
                    <div className="mt-2 flex items-center gap-2">
                      <code
                        data-testid="microsoft-store-code"
                        className="rounded-md border bg-muted px-3 py-2 font-mono text-lg tracking-widest"
                      >
                        {login.userCode}
                      </code>
                      <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        aria-label={t('cards.microsoftStore.copyCode')}
                        onClick={() => void copyCode(login.userCode)}
                      >
                        <Copy className="h-4 w-4" />
                      </Button>
                    </div>
                  </li>
                  <li>{t('cards.microsoftStore.approve')}</li>
                </ol>

                <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                  {t('cards.microsoftStore.waiting')}
                </p>

                <Button
                  type="button"
                  variant="ghost"
                  className="w-full"
                  onClick={() => void handleStart()}
                  disabled={startMutation.isPending}
                >
                  {t('cards.microsoftStore.startNew')}
                </Button>
              </div>
            )}
            {signInError && connected && disconnectButton}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
