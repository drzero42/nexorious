import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { PasswordInput } from '@/components/ui/password-input';
import { Label } from '@/components/ui/label';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { useConnectPlaystationStore } from '@/hooks';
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

const playstationStoreCredentialsSchema = z.object({
  npssoToken: z
    .string()
    .length(64, { error: () => i18n.t('cards.psn.tokenLength', { ns: 'sync' }) })
    .regex(/^[A-Za-z0-9]+$/, { error: () => i18n.t('cards.psn.tokenFormat', { ns: 'sync' }) }),
});

type PlaystationStoreCredentialsForm = z.infer<typeof playstationStoreCredentialsSchema>;

export function PlaystationStoreConnectionCard({ state, connected, account }: ConnectionCardProps) {
  const { t } = useTranslation('sync');
  const {
    name: service,
    connect,
    disconnect,
    isDisconnecting,
  } = useStorefrontConnection(SyncStorefront.PLAYSTATION_STORE);
  const { status, showForm, signInError } = state;
  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    setValue,
  } = useForm<PlaystationStoreCredentialsForm>({
    resolver: zodResolver(playstationStoreCredentialsSchema),
  });

  const connectMutation = useConnectPlaystationStore();

  const isConnecting = connectMutation.isPending;
  const handoff = useHandoff(SyncStorefront.PLAYSTATION_STORE);

  const onSubmit = (data: PlaystationStoreCredentialsForm) =>
    connect(() => connectMutation.mutateAsync(data.npssoToken), {
      setError,
      fieldFor: () => 'npssoToken',
    });

  const startHandoff = () =>
    handoff.start((value) => {
      setValue('npssoToken', value);
      void handleSubmit(onSubmit)();
    });

  const markup = helpMarkup();
  const npssoTokenField = register('npssoToken');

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
              : t('connection.connectDescription', { service })}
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
                title={t('cards.psn.tokenExpired')}
                description={t('cards.psn.enterNew')}
              />
            )}
            {status === 'notConnected' && <UnofficialConnectionNote service={service} />}

            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <HandoffControls handoff={handoff} onStart={startHandoff} disabled={isConnecting} />

              <div className="space-y-2">
                <Label htmlFor="npssoToken">{t('cards.psn.tokenLabel')}</Label>
                <PasswordInput
                  id="npssoToken"
                  variant="secret"
                  placeholder={t('cards.psn.tokenPlaceholder')}
                  {...npssoTokenField}
                  disabled={isConnecting || handoff.running}
                />
                {errors.npssoToken && (
                  <p className="text-sm text-destructive">{errors.npssoToken.message}</p>
                )}

                <CodeHelpAccordion value="npsso-help" trigger={t('cards.psn.help')}>
                  <p className="font-medium text-foreground">{t('cards.psn.helpIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="cards.psn.ssoPage"
                        components={helpMarkup('https://ca.account.sony.com/api/v1/ssocookie')}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service })}</li>
                    <li>{t('cards.psn.copyCode')}</li>
                    <li>{t('connection.pasteAbove')}</li>
                  </ol>
                  <div className="mt-2 space-y-2">
                    <div className="rounded-md border border-warning/40 bg-warning-muted p-2 text-foreground">
                      <Trans t={t} i18nKey="cards.psn.securityNote" components={markup} />
                    </div>
                    <div className="rounded-md border border-info/40 bg-info-muted p-2 text-foreground">
                      <Trans t={t} i18nKey="cards.psn.ps3Note" components={markup} />
                    </div>
                  </div>
                  <BrowserHelperInstallLine handoff={handoff} />
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                disabled={handoff.running}
                idleLabel={signInError ? t('connection.reconfigure') : t('cards.psn.configure')}
                pendingLabel={
                  signInError ? t('connection.reconfiguring') : t('cards.psn.configuring')
                }
              />
            </form>
          </div>
        ) : (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            {disconnectButton}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
