// Package usergame owns every user-game mutation (#1056): Acquire (the
// keystone), adding, updating and removing platforms, setting the status,
// setting and removing a Custom cover, recording progress, deleting a game, clearing the library and deleting every
// user's games for the admin reset (DeleteForAllUsers). The API, sync and
// import all go through it.
//
// It also owns tag definitions, because a user game's tags are resolved by
// name inside those operations: the one tag-name rule (NormalizeTagName:
// trimmed, 1–MaxTagNameLen characters, unique per user ignoring case through
// the tags_user_id_lower_name_key index), and creating, renaming, recolouring
// and deleting a tag (CreateTag, UpdateTag, DeleteTag). These, the admin
// reset's DeleteForAllUsers and DeleteAllTags, the write of a Custom cover
// (SetCustomCover, RemoveCustomCover) and a sync's lowering of the subscription
// Copies of a game its storefront stopped listing (LowerLostSubscription, ADR
// 0026) are single statements on the database
// they are given rather than RunInTx operations.
//
// Each operation is a free function that runs in a transaction (RunInTx on the
// database or transaction it is given), so the invariant tail (clear the
// wishlist flag and end the game's price tracking through
// internal/pricetracking, promote a Not Started game whose playtime the write raised,
// take a game that becomes Finished out of its pools through internal/pool,
// reconcile tags) commits with the change. Only a raise in playtime promotes:
// setting a status never does, so a Not Started the user chose on a played
// game sticks until new playtime arrives.
// The helpers for that tail are unexported: callers ask for the operation,
// never chain platform inserts and invariants themselves.
//
// Boundary errors are ErrNotFound, ErrConflict, ErrValidation and
// ErrUnprocessable, which the API maps to HTTP statuses (httpError). A
// not-found, conflict or unprocessable error a user can act on is an *apierror.Error
// that wraps the sentinel: this package picks its code, and the API answers
// with it as it is.
//
// Nullable PATCH fields use Clear* bool sentinels to tell "omitted" from
// "clear it".
package usergame
