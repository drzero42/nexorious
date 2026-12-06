import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Trans, useTranslation } from 'react-i18next';
import { useConnectSteam, useDisconnect } from '@/hooks';
import { SyncStorefront } from '@/types';
import { ApiErrorException } from '@/api/client';
import { i18n } from '@/i18n';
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

// Storefront name shown in this card's text.
const SERVICE = 'Steam';

const steamCredentialsSchema = z.object({
  steamId: z
    .string()
    .min(17, { error: () => i18n.t('cards.steam.steamIdLength', { ns: 'sync' }) })
    .max(17, { error: () => i18n.t('cards.steam.steamIdLength', { ns: 'sync' }) })
    .regex(/^7656119\d{10}$/, { error: () => i18n.t('cards.steam.steamIdFormat', { ns: 'sync' }) }),
  webApiKey: z
    .string()
    .length(32, { error: () => i18n.t('cards.steam.apiKeyLength', { ns: 'sync' }) })
    .regex(/^[A-Fa-f0-9]{32}$/, {
      error: () => i18n.t('cards.steam.apiKeyFormat', { ns: 'sync' }),
    }),
});

type SteamCredentialsForm = z.infer<typeof steamCredentialsSchema>;

// Placeholders that show the value's shape, not words.
const STEAM_ID_EXAMPLE = '76561198012345678';
const API_KEY_MASK = '*'.repeat(32);

// The refusal codes that mark the form field that was wrong; any other
// refusal is shown as a toast.
const FIELD_ERRORS = {
  invalid_steam_id: 'steamId',
  invalid_steam_api_key: 'webApiKey',
} as const;

function fieldOf(err: unknown): (typeof FIELD_ERRORS)[keyof typeof FIELD_ERRORS] | undefined {
  if (!(err instanceof ApiErrorException) || !err.code) return undefined;
  return FIELD_ERRORS[err.code as keyof typeof FIELD_ERRORS];
}

export function SteamConnectionCard({
  connected,
  credentialsError,
  account,
  onConnectionChange,
}: ConnectionCardProps) {
  const { t } = useTranslation('sync');

  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
  } = useForm<SteamCredentialsForm>({
    resolver: zodResolver(steamCredentialsSchema),
  });

  const connectMutation = useConnectSteam();
  const disconnectMutation = useDisconnect(SyncStorefront.STEAM);

  const isConnecting = connectMutation.isPending;
  const isDisconnecting = disconnectMutation.isPending;

  const onSubmit = async (data: SteamCredentialsForm) => {
    try {
      // The server verifies the sign-in with Steam and stores it.
      await connectMutation.mutateAsync({
        steamId: data.steamId,
        webApiKey: data.webApiKey,
      });
      toast.success(t('connection.connectedToast', { service: SERVICE }));
      onConnectionChange();
    } catch (err) {
      const message = errorText(err, t('connection.connectFailed', { service: SERVICE }));
      const field = fieldOf(err);
      if (field) {
        setError(field, { message });
      } else {
        toast.error(message);
      }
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
  const steamIdField = register('steamId');
  const webApiKeyField = register('webApiKey');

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
        {connected && !credentialsError ? (
          <div className="space-y-4">
            <ConnectedSummary name={account || undefined} />
            <DisconnectDialog
              serviceLabel={SERVICE}
              isDisconnecting={isDisconnecting}
              onDisconnect={handleDisconnect}
            />
          </div>
        ) : (
          <div className="space-y-4">
            {credentialsError && (
              <CredentialsErrorBanner
                title={t('connection.credentialsInvalid', { service: SERVICE })}
                description={t('cards.steam.reenter')}
              />
            )}
            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="steamId">{t('cards.steam.steamId')}</Label>
                <Input
                  id="steamId"
                  placeholder={STEAM_ID_EXAMPLE}
                  {...steamIdField}
                  disabled={isConnecting}
                />
                {errors.steamId && (
                  <p className="text-sm text-destructive">{errors.steamId.message}</p>
                )}

                <CodeHelpAccordion value="steam-id-help" trigger={t('cards.steam.steamIdHelp')}>
                  <p className="font-medium text-foreground">{t('cards.steam.steamIdIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans t={t} i18nKey="cards.steam.openProfile" components={markup} />
                    </li>
                    <li>
                      {t('cards.steam.lookAtUrl')}
                      <ul className="ml-4 list-outside list-disc pl-5">
                        <li>
                          <Trans t={t} i18nKey="cards.steam.profilesUrl" components={markup} />
                        </li>
                        <li>
                          <Trans t={t} i18nKey="cards.steam.customUrl" components={markup} />
                        </li>
                      </ul>
                    </li>
                    <li>
                      <Trans
                        t={t}
                        i18nKey="cards.steam.customUrlSteps"
                        components={helpMarkup('https://steamid.io')}
                      />
                    </li>
                  </ol>
                  <div className="mt-2 rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                    <Trans t={t} i18nKey="cards.steam.publicRequired" components={markup} />
                    <ol className="ml-4 mt-1 list-outside list-decimal pl-5">
                      <li>{t('cards.steam.privacySettings')}</li>
                      <li>{t('cards.steam.profilePublic')}</li>
                      <li>{t('cards.steam.gameDetailsPublic')}</li>
                    </ol>
                  </div>
                </CodeHelpAccordion>
              </div>

              <div className="space-y-2">
                <Label htmlFor="webApiKey">{t('cards.steam.apiKey')}</Label>
                <Input
                  id="webApiKey"
                  type="password"
                  placeholder={API_KEY_MASK}
                  {...webApiKeyField}
                  disabled={isConnecting}
                />
                {errors.webApiKey && (
                  <p className="text-sm text-destructive">{errors.webApiKey.message}</p>
                )}

                <CodeHelpAccordion value="api-key-help" trigger={t('cards.steam.apiKeyHelp')}>
                  <p className="font-medium text-foreground">{t('cards.steam.apiKeyIntro')}</p>
                  <ol className="list-outside list-decimal pl-5 space-y-1">
                    <li>
                      <Trans
                        t={t}
                        i18nKey="cards.steam.apiKeyRegistration"
                        components={helpMarkup('https://steamcommunity.com/dev/apikey')}
                      />
                    </li>
                    <li>{t('connection.signInIfPrompted', { service: SERVICE })}</li>
                    <li>
                      <Trans t={t} i18nKey="cards.steam.domain" components={markup} />
                    </li>
                    <li>
                      <Trans t={t} i18nKey="cards.steam.register" components={markup} />
                    </li>
                  </ol>
                  <p className="mt-2 text-xs">
                    <Trans t={t} i18nKey="cards.steam.keepPrivate" components={markup} />
                  </p>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                idleLabel={
                  credentialsError ? t('connection.reconfigure') : t('cards.steam.verifyAndConnect')
                }
                pendingLabel={
                  credentialsError ? t('connection.reconfiguring') : t('cards.steam.verifying')
                }
              />
            </form>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
