// Package usergame owns every user-game mutation (#1056): Acquire (the
// keystone), adding, updating and removing platforms, setting the status,
// recording progress, deleting a game and clearing the library. The API, sync
// and import all go through it.
//
// Each operation is a free function that runs in a transaction (RunInTx on the
// database or transaction it is given), so the invariant tail (clear the
// wishlist flag, promote a played game, take a game that becomes Finished out
// of its pools through internal/pool, reconcile tags) commits with the change.
// The helpers for that tail are unexported: callers ask for the operation,
// never chain platform inserts and invariants themselves.
//
// Boundary errors are ErrNotFound, ErrConflict, ErrValidation and
// ErrUnprocessable, which the API maps to HTTP statuses (httpError). A
// conflict or unprocessable error a user can act on is an *apierror.Error
// that wraps the sentinel: this package picks its code, and the API answers
// with it as it is.
//
// Nullable PATCH fields use Clear* bool sentinels to tell "omitted" from
// "clear it".
package usergame
