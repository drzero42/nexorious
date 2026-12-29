import { useState } from 'react';
import { flushSync } from 'react-dom';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Trans, useTranslation } from 'react-i18next';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { PasswordInput } from '@/components/ui/password-input';
import { errorText } from '@/api/error-text';
import { useAddSteamStoreSignIn, useRemoveSteamStoreSignIn } from '@/hooks';
import { i18n } from '@/i18n';
import { useHandoff } from '@/lib/browser-helper';
import { SyncStorefront, type StoreSignIn } from '@/types';
import {
  BrowserHelperInstallLine,
  CodeHelpAccordion,
  ConnectSubmitButton,
  CredentialsErrorBanner,
  HandoffControls,
  helpMarkup,
} from './connection';

const storeSignInSchema = z.object({
  // The server reads the cookie's value, name=value or a whole Cookie header.
  refreshToken: z
    .string()
    .trim()
    .min(1, { error: () => i18n.t('cards.steam.store.required', { ns: 'sync' }) }),
});

type StoreSignInForm = z.infer<typeof storeSignInSchema>;

const TITLE_ID = 'steam-store-sign-in-title';

/**
 * Says that a connected Steam syncs without DLC, and leads to the store
 * sign-in in the connection section, which is closed while Steam is connected.
 */
export function SteamDlcHint({ onOpenConnection }: { onOpenConnection: () => void }) {
  const { t } = useTranslation('sync');

  const setUp = () => {
    // The section has to be on the page before it can be scrolled to.
    flushSync(onOpenConnection);
    const title = document.getElementById(TITLE_ID);
    title?.scrollIntoView();
    title?.focus({ preventScroll: true });
  };

  return (
    <p className="flex flex-wrap items-center gap-x-2 text-sm text-muted-foreground">
      {t('cards.steam.store.notSynced')}
      <Button
        type="button"
        variant="link"
        size="sm"
        className="h-auto p-0"
        aria-label={t('cards.steam.store.setUpLabel')}
        onClick={setUp}
      >
        {t('cards.steam.store.setUp')}
      </Button>
    </p>
  );
}

/**
 * The optional second sign-in of a connected Steam, which its DLC is read
 * with: adds, replaces and removes it, apart from the Web API key.
 */
export function SteamStoreSignIn({ storeSignIn }: { storeSignIn?: StoreSignIn }) {
  const { t } = useTranslation('sync');
  const [replacing, setReplacing] = useState(false);
  const addMutation = useAddSteamStoreSignIn();
  const removeMutation = useRemoveSteamStoreSignIn();
  const handoff = useHandoff(SyncStorefront.STEAM);
  const {
    register,
    handleSubmit,
    formState: { errors },
    setError,
    setValue,
    reset,
  } = useForm<StoreSignInForm>({ resolver: zodResolver(storeSignInSchema) });

  const isAdding = addMutation.isPending;
  const showForm = storeSignIn !== 'stored' || replacing;
  const markup = helpMarkup();
  const refreshTokenField = register('refreshToken');

  const onSubmit = async ({ refreshToken }: StoreSignInForm) => {
    try {
      await addMutation.mutateAsync(refreshToken);
      toast.success(t('cards.steam.store.addedToast'));
      reset();
      setReplacing(false);
    } catch (err) {
      const message = errorText(err, t('cards.steam.store.addFailed'));
      toast.error(message);
      setError('refreshToken', { message });
    }
  };

  const startHandoff = () =>
    handoff.start((value) => {
      setValue('refreshToken', value);
      void handleSubmit(onSubmit)();
    });

  const cancelReplacing = () => {
    handoff.cancel();
    reset();
    setReplacing(false);
  };

  const remove = async () => {
    try {
      await removeMutation.mutateAsync();
      toast.success(t('cards.steam.store.removedToast'));
      cancelReplacing();
    } catch (err) {
      toast.error(errorText(err, t('cards.steam.store.removeFailed')));
    }
  };

  const removeButton = (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button type="button" variant="outline" disabled={removeMutation.isPending || isAdding}>
          {removeMutation.isPending
            ? t('cards.steam.store.removing')
            : t('cards.steam.store.remove')}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('cards.steam.store.removeTitle')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('cards.steam.store.removeDescription')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
          <AlertDialogAction onClick={remove}>
            {t('cards.steam.store.removeConfirm')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );

  return (
    <section aria-labelledby={TITLE_ID} className="space-y-4 border-t pt-4">
      <div className="space-y-1">
        <h3 id={TITLE_ID} tabIndex={-1} className="scroll-mt-20 text-heading-md outline-none">
          {t('cards.steam.store.title')}
        </h3>
        <p className="text-sm text-muted-foreground">
          {storeSignIn === 'stored' ? t('cards.steam.store.stored') : t('cards.steam.store.intro')}
        </p>
      </div>

      {storeSignIn === 'refused' && (
        <CredentialsErrorBanner
          title={t('cards.steam.store.refusedTitle')}
          description={t('cards.steam.store.refusedDescription')}
        />
      )}

      {showForm ? (
        <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          <Alert variant="warning">
            <AlertDescription>
              <Trans t={t} i18nKey="cards.steam.store.warning" components={markup} />
            </AlertDescription>
          </Alert>

          <div className="space-y-2">
            <HandoffControls handoff={handoff} onStart={startHandoff} disabled={isAdding} />
            {handoff.available && (
              <p className="text-sm text-muted-foreground">
                <Trans t={t} i18nKey="cards.steam.store.staySignedIn" components={markup} />
              </p>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="steamStoreSignIn">{t('cards.steam.store.label')}</Label>
            <PasswordInput
              id="steamStoreSignIn"
              variant="secret"
              placeholder={t('cards.steam.store.placeholder')}
              {...refreshTokenField}
              disabled={isAdding || handoff.running}
            />
            {errors.refreshToken && (
              <p className="text-sm text-destructive">{errors.refreshToken.message}</p>
            )}

            <CodeHelpAccordion value="store-sign-in-help" trigger={t('cards.steam.store.help')}>
              <p>
                <Trans t={t} i18nKey="cards.steam.store.helpIntro" components={markup} />
              </p>
              <ol className="list-outside list-decimal pl-5 space-y-1">
                <li>
                  <Trans
                    t={t}
                    i18nKey="cards.steam.store.stepSignIn"
                    components={helpMarkup('https://store.steampowered.com/login/')}
                  />
                </li>
                <li>
                  <Trans t={t} i18nKey="cards.steam.store.stepNetwork" components={markup} />
                </li>
                <li>
                  <Trans t={t} i18nKey="cards.steam.store.stepOpen" components={markup} />
                </li>
                <li>
                  <Trans t={t} i18nKey="cards.steam.store.stepCopy" components={markup} />
                </li>
              </ol>
              <BrowserHelperInstallLine handoff={handoff} />
            </CodeHelpAccordion>
          </div>

          <ConnectSubmitButton
            isPending={isAdding}
            disabled={handoff.running}
            idleLabel={
              storeSignIn ? t('cards.steam.store.replaceSubmit') : t('cards.steam.store.add')
            }
            pendingLabel={t('cards.steam.store.adding')}
          />
          {replacing && (
            <Button type="button" variant="outline" onClick={cancelReplacing} disabled={isAdding}>
              {t('cards.steam.store.cancel')}
            </Button>
          )}
          {storeSignIn === 'refused' && removeButton}
        </form>
      ) : (
        <div className="flex gap-2">
          <Button type="button" variant="outline" onClick={() => setReplacing(true)}>
            {t('cards.steam.store.replace')}
          </Button>
          {removeButton}
        </div>
      )}
    </section>
  );
}
