import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useConnectHumble } from '@/hooks';
import { SyncStorefront } from '@/types';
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

const humbleCredentialsSchema = z.object({
  sessionCookie: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.humble.cookieRequired', { ns: 'sync' }) }),
});

type HumbleCredentialsForm = z.infer<typeof humbleCredentialsSchema>;

export function HumbleConnectionCard({ state, connected }: Omit<ConnectionCardProps, 'account'>) {
  const { t } = useTranslation('sync');
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.HUMBLE);
  const { status, showForm, signInError } = state;
  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    setValue,
  } = useForm<HumbleCredentialsForm>({
    resolver: zodResolver(humbleCredentialsSchema),
  });

  const connectMutation = useConnectHumble();

  const isConnecting = connectMutation.isPending;
  const handoff = useHandoff(SyncStorefront.HUMBLE);

  const onSubmit = (data: HumbleCredentialsForm) =>
    connect(() => connectMutation.mutateAsync(data.sessionCookie), {
      setError,
      fieldFor: () => 'sessionCookie',
    });

  const startHandoff = () =>
    handoff.start((value) => {
      setValue('sessionCookie', value);
      void handleSubmit(onSubmit)();
    });

  const markup = helpMarkup();
  const sessionCookieField = register('sessionCookie');

  // Offered wherever a sign-in is stored.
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
              : t('cards.humble.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {status === 'unavailable' ? (
          // A sign-in stored before the store became unavailable can still be removed.
          <UnavailableNotice service={service}>{connected && disconnectButton}</UnavailableNotice>
        ) : showForm ? (
          <div className="space-y-4">
            {signInError && (
              <CredentialsErrorBanner
                title={t('cards.humble.sessionExpired')}
                description={t('cards.humble.pasteFresh')}
              />
            )}
            {status === 'notConnected' && <UnofficialConnectionNote service={service} />}

            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <HandoffControls handoff={handoff} onStart={startHandoff} disabled={isConnecting} />

              <div className="space-y-2">
                <Label htmlFor="sessionCookie">{t('cards.humble.cookieLabel')}</Label>
                <Input
                  id="sessionCookie"
                  type="text"
                  placeholder={t('cards.humble.cookiePlaceholder')}
                  autoComplete="off"
                  {...sessionCookieField}
                  disabled={isConnecting || handoff.running}
                />
                {errors.sessionCookie && (
                  <p className="text-sm text-destructive">{errors.sessionCookie.message}</p>
                )}

                <CodeHelpAccordion value="humble-help" trigger={t('cards.humble.help')}>
                  <p className="font-medium text-foreground">{t('cards.humble.helpIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="cards.humble.signIn"
                        components={helpMarkup('https://www.humblebundle.com')}
                      />
                    </li>
                    <li>
                      <Trans t={t} i18nKey="cards.humble.devTools" components={markup} />
                    </li>
                    <li>
                      <Trans t={t} i18nKey="cards.humble.findCookie" components={markup} />
                    </li>
                    <li>{t('cards.humble.copyValue')}</li>
                  </ol>
                  <div className="mt-2 rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                    <Trans t={t} i18nKey="cards.humble.securityNote" components={markup} />
                  </div>
                  <BrowserHelperInstallLine handoff={handoff} />
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                disabled={handoff.running}
                idleLabel={
                  signInError ? t('connection.reconnect') : t('connection.connect', { service })
                }
                pendingLabel={
                  signInError ? t('connection.reconnecting') : t('connection.connecting')
                }
              />
            </form>
          </div>
        ) : (
          <div className="space-y-4">
            <ConnectedSummary />
            {disconnectButton}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
