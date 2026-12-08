// Package epicgamesstore is the Epic Games Store storefront, driven through
// the legendary CLI as a subprocess (LEGENDARY_WORK_DIR; without it the
// client is not Configured).
//
// legendary keeps its sign-in in files. Nexorious stores a snapshot of them
// encrypted in user_sync_configs. A sign-in and a sync each run legendary in a
// fresh private session directory that is removed afterwards, so credential
// files never outlive the operation: a sign-in starts empty and captures the
// new snapshot, a sync restores the stored one and captures it again, since
// legendary may refresh it. A sync whose snapshot has no refresh token is a
// credentials failure, and such a snapshot captured by a sync is never stored,
// since storing it would lose the sign-in for good.
//
// legendary fetches every game whose metadata it finds out of date in one
// burst that Epic rate-limits, and has no option to bound it. So a sync lists
// the library in runs of at most metadataBatchSize fetches, giving every
// other game placeholder metadata for the run (batch.go). A placeholder lives
// only in the session directory: it is removed before the snapshot is
// captured, and a capture it could not be removed from is never stored. This
// relies on how legendary decides what to fetch; a run that fetches more than
// its batch logs a warning.
package epicgamesstore
