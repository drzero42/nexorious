import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { codeOptions } from '@/api/error-text';
import type { Job } from '@/types';

type Failure = Pick<Job, 'errorMessage' | 'errorCode' | 'errorParams'>;

/**
 * Display text for a job's or item's failure, in the language shown: the
 * `errors` catalog's text for the failure's code, filled with its params, or
 * the server's message for a failure without a code (or with one the catalogs
 * do not know). Null when there is no failure.
 */
export function useFailureText() {
  const { t, i18n } = useTranslation('errors');
  return useCallback(
    (failure: Failure): string | null => {
      if (!failure.errorMessage) return null;
      if (failure.errorCode) {
        const options = codeOptions(failure.errorParams);
        if (i18n.exists(failure.errorCode, options)) {
          return t(failure.errorCode as never, options) as string;
        }
      }
      return failure.errorMessage;
    },
    [t, i18n],
  );
}
