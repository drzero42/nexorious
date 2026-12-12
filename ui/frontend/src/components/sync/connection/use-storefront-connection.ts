import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import type { FieldPath, FieldValues, UseFormSetError } from 'react-hook-form';
import { useDisconnect, useStorefront } from '@/hooks';
import { errorText } from '@/api/error-text';
import type { StorefrontConnection, SyncStorefront } from '@/types';

/** Where a connect error is shown on a card's form. */
export interface ConnectForm<TForm extends FieldValues> {
  setError: UseFormSetError<TForm>;
  /** The form field a connect error belongs to, or undefined for none. */
  fieldFor: (err: unknown) => FieldPath<TForm> | undefined;
}

/**
 * Connect and disconnect for any storefront, the same way on every connection
 * card: the toasts, the error on the form field, and the storefront's name
 * from the storefronts API. The refresh after a change is the connection
 * mutation's (see useConnectionMutation).
 */
export function useStorefrontConnection(storefront: SyncStorefront) {
  const { t } = useTranslation('sync');
  const { data: info } = useStorefront(storefront);
  const name = info?.display_name ?? storefront;
  const disconnectMutation = useDisconnect(storefront);

  /**
   * Runs a card's connect request. On an error it toasts, and sets the error
   * on the field the card names, keeping what was typed. Resolves to whether
   * the store connected.
   */
  const connect = async <TForm extends FieldValues>(
    request: () => Promise<StorefrontConnection>,
    form: ConnectForm<TForm>,
  ): Promise<boolean> => {
    try {
      const result = await request();
      toast.success(
        result.account
          ? t('connection.connectedAsToast', { service: name, name: result.account })
          : t('connection.connectedToast', { service: name }),
      );
      return true;
    } catch (err) {
      const message = errorText(err, t('connection.connectFailed', { service: name }));
      toast.error(message);
      const field = form.fieldFor(err);
      if (field) form.setError(field, { message });
      return false;
    }
  };

  const disconnect = async () => {
    try {
      await disconnectMutation.mutateAsync();
      toast.success(t('connection.disconnectedToast', { service: name }));
    } catch (err) {
      toast.error(errorText(err, t('connection.disconnectFailed', { service: name })));
    }
  };

  return { name, connect, disconnect, isDisconnecting: disconnectMutation.isPending };
}
