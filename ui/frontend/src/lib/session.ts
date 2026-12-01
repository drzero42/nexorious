// The signed-in session as the SPA sees it, and everything that must not
// outlive it in this browser tab.
//
// Ending the session (sign-out, or finding no session on load) drops what the
// browser keeps for the signed-in user, so the next user of the browser starts
// clean: the cached interface language, the library view, the expanded health
// checks and the game page's back link. A new per-user value kept in browser
// storage is dropped here too. The query cache is cleared by the sign-out
// itself (providers/auth-provider.tsx).
//
// A mutation that writes the signed-in user's data into the query cache when it
// succeeds can finish after the session ended and the cache was cleared. It
// records the session it starts in and writes only if that session is still
// current:
//
//   onMutate: currentSession,
//   onSuccess: (data, vars, session) => {
//     if (!isCurrentSession(session)) return;
//     queryClient.setQueryData(...);
//   },
//
// Writes keyed by an id the next user cannot reach (a game's or job's detail)
// do not need this.

import { followBrowserLanguage } from '@/i18n';
import { clearLibraryPrefs } from './library-prefs';
import { clearExpandedChecks } from './library-health-prefs';
import { clearGameReturn } from './game-return';

let session = 0;

/** The current session, for a mutation's `onMutate` to record. */
export function currentSession(): number {
  return session;
}

/** True while the session a mutation recorded in `onMutate` has not ended. */
export function isCurrentSession(recorded: number | undefined): boolean {
  return recorded === session;
}

/** Ends the signed-in session in this tab and drops what the browser kept for its user. */
export function endSession(): void {
  session += 1;
  followBrowserLanguage();
  clearLibraryPrefs();
  clearExpandedChecks();
  clearGameReturn();
}
