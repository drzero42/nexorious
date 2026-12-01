import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Trans, useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useConnectHumble, useDisconnectHumble } from '@/hooks';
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
const SERVICE = 'Humble Bundle';

const humbleCredentialsSchema = z.object({
  sessionCookie: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.humble.cookieRequired', { ns: 'sync' }) }),
});

type HumbleCredentialsForm = z.infer<typeof humbleCredentialsSchema>;

interface HumbleConnectionCardProps {
  isConfigured: boolean;
  credentialsError: boolean;
  onConnectionChange: () => void;
}

export function HumbleConnectionCard({
  isConfigured,
  credentialsError,
  onConnectionChange,
}: HumbleConnectionCardProps) {
  const { t } = useTranslation('sync');
  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
  } = useForm<HumbleCredentialsForm>({
    resolver: zodResolver(humbleCredentialsSchema),
  });

  const connectMutation = useConnectHumble();
  const disconnectMutation = useDisconnectHumble();

  const isConnecting = connectMutation.isPending;
  const isDisconnecting = disconnectMutation.isPending;

  const onSubmit = async (data: HumbleCredentialsForm) => {
    try {
      const result = await connectMutation.mutateAsync(data.sessionCookie);
      if (!result.valid) {
        const errorMessage = result.error || t('cards.humble.connectionFailed');
        setError('sessionCookie', { message: errorMessage });
        toast.error(errorMessage);
        return;
      }
      toast.success(t('connection.connectedToast', { service: SERVICE }));
      onConnectionChange();
    } catch (err) {
      toast.error(errorText(err, t('connection.connectFailed', { service: SERVICE })));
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

  const showForm = !isConfigured || credentialsError;
  const markup = helpMarkup();
  const sessionCookieField = register('sessionCookie');

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t('connection.title', { service: SERVICE })}</CardTitle>
          <CardDescription>
            {isConfigured
              ? t('connection.connectedDescription', { service: SERVICE })
              : t('cards.humble.connectDescription')}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {showForm ? (
          <div className="space-y-4">
            {credentialsError && (
              <CredentialsErrorBanner
                title={t('cards.humble.sessionExpired')}
                description={t('cards.humble.pasteFresh')}
              />
            )}

            <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="sessionCookie">{t('cards.humble.cookieLabel')}</Label>
                <Input
                  id="sessionCookie"
                  type="text"
                  placeholder={t('cards.humble.cookiePlaceholder')}
                  autoComplete="off"
                  {...sessionCookieField}
                  disabled={isConnecting}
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
                  <div className="mt-2 rounded border border-yellow-200 bg-yellow-50 p-2 text-yellow-800 dark:border-yellow-800 dark:bg-yellow-900/20 dark:text-yellow-200">
                    <Trans t={t} i18nKey="cards.humble.securityNote" components={markup} />
                  </div>
                </CodeHelpAccordion>
              </div>

              <ConnectSubmitButton
                isPending={isConnecting}
                idleLabel={
                  credentialsError
                    ? t('connection.reconnect')
                    : t('connection.connect', { service: SERVICE })
                }
                pendingLabel={
                  credentialsError ? t('connection.reconnecting') : t('connection.connecting')
                }
              />
            </form>
          </div>
        ) : (
          <div className="space-y-4">
            <ConnectedSummary />
            <DisconnectDialog
              serviceLabel={SERVICE}
              isDisconnecting={isDisconnecting}
              onDisconnect={handleDisconnect}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}
