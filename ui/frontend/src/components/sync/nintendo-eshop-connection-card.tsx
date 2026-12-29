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
import { useConnectNintendoEShop, useStartNintendoEShopLogin } from '@/hooks';
import { SyncStorefront, type NintendoEShopLoginResponse } from '@/types';
import { useHandoff } from '@/lib/browser-helper';
import {
  BrowserHelperInstallLine,
  CodeHelpAccordion,
  ConnectSubmitButton,
  ConnectedSummary,
  CredentialsErrorBanner,
  DisconnectDialog,
  HandoffControls,
  UnofficialConnectionNote,
  helpMarkup,
  useStorefrontConnection,
  type ConnectionCardProps,
} from './connection';
import { errorText } from '@/api/error-text';

const nintendoLinkSchema = z.object({
  link: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.nintendoEShop.linkRequired', { ns: 'sync' }) }),
});

type NintendoLinkForm = z.infer<typeof nintendoLinkSchema>;

/**
 * The Nintendo eShop Connection: the user signs in at Nintendo, copies the
 * link of the "Select this person" button (which a browser cannot open), and
 * pastes it here, or the Browser helper takes the link of the button the user
 * clicks and fills the same field.
 */
export function NintendoEShopConnectionCard({ state, connected, account }: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const startMutation = useStartNintendoEShopLogin();
  const connectMutation = useConnectNintendoEShop();
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.NINTENDO_ESHOP);
  const { status, showForm, signInError } = state;
  const [login, setLogin] = useState<NintendoEShopLoginResponse | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    setValue,
    reset,
  } = useForm<NintendoLinkForm>({
    resolver: zodResolver(nintendoLinkSchema),
  });

  const isConnecting = connectMutation.isPending;
  const handoff = useHandoff(SyncStorefront.NINTENDO_ESHOP);

  /** Starts a sign-in attempt; resolves to it, or null when it could not start. */
  const startAttempt = async () => {
    try {
      const attempt = await startMutation.mutateAsync();
      setLogin(attempt);
      reset();
      return attempt;
    } catch (err) {
      toast.error(errorText(err, t('cards.nintendoEShop.startFailed')));
      return null;
    }
  };

  const handleStart = () => void startAttempt();

  const connectAttempt = async (attempt: NintendoEShopLoginResponse, link: string) => {
    const ok = await connect(
      () => connectMutation.mutateAsync({ attemptId: attempt.attemptId, link }),
      { setError, fieldFor: () => 'link' },
    );
    if (ok) {
      setLogin(null);
      reset();
    }
  };

  const onSubmit = async (data: NintendoLinkForm) => {
    if (login) await connectAttempt(login, data.link);
  };

  // The Handoff asks the helper for the link of an attempt, the one the user
  // started by hand or a new one, and connects with that attempt.
  const handoffFor = (attempt: NintendoEShopLoginResponse) =>
    handoff.start((value) => {
      setValue('link', value);
      void handleSubmit((data) => connectAttempt(attempt, data.link))();
    }, attempt.loginUrl);

  const startHandoff = async () => {
    const attempt = login ?? (await startAttempt());
    if (attempt) handoffFor(attempt);
  };

  const markup = helpMarkup();
  const linkField = register('link');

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
              : t('cards.nintendoEShop.connectDescription')}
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
                title={t('cards.nintendoEShop.signInInvalid')}
                description={t('cards.nintendoEShop.signInAgainDescription')}
              />
            )}
            {status === 'notConnected' && <UnofficialConnectionNote service={service} />}
            {notes}

            {!login ? (
              <div className="space-y-2">
                <Button
                  type="button"
                  className="w-full"
                  onClick={handleStart}
                  disabled={startMutation.isPending}
                >
                  {startMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                  {signInError
                    ? t('cards.nintendoEShop.signInAgain')
                    : t('cards.nintendoEShop.signIn')}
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
                      i18nKey="cards.nintendoEShop.openSignIn"
                      components={helpMarkup(login.loginUrl)}
                    />
                  </li>
                  <li>
                    <Trans t={t} i18nKey="cards.nintendoEShop.copyLink" components={markup} />
                  </li>
                  <li>{t('cards.nintendoEShop.pasteBelow')}</li>
                </ol>

                <div className="space-y-2">
                  <Label htmlFor="nintendoEShopLink">{t('cards.nintendoEShop.linkLabel')}</Label>
                  <Input
                    id="nintendoEShopLink"
                    type="text"
                    autoComplete="off"
                    {...linkField}
                    disabled={isConnecting || handoff.running}
                    aria-invalid={errors.link ? true : undefined}
                    aria-describedby={errors.link ? 'nintendoEShopLinkError' : undefined}
                    className={errors.link ? 'border-destructive' : undefined}
                  />
                  {errors.link && (
                    <p id="nintendoEShopLinkError" className="text-sm text-destructive">
                      {errors.link.message}
                    </p>
                  )}

                  <CodeHelpAccordion
                    value="nintendo-eshop-link-help"
                    trigger={t('cards.nintendoEShop.help')}
                  >
                    <p>
                      <Trans t={t} i18nKey="cards.nintendoEShop.helpBody" components={markup} />
                    </p>
                    <div className="mt-2 rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                      <Trans t={t} i18nKey="cards.nintendoEShop.expiry" components={markup} />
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
                  {t('cards.nintendoEShop.startNew')}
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
