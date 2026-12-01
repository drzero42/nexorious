// Package epicgamesstore is the Epic Games Store storefront, driven through
// the legendary CLI as a subprocess (LEGENDARY_WORK_DIR; without it the
// client is not Configured).
//
// legendary keeps its sign-in in files. Nexorious stores a snapshot of them
// encrypted in user_sync_configs; every sign-in and sync runs legendary in a
// fresh private session directory, restores the snapshot there, captures the
// possibly refreshed snapshot afterwards and removes the directory, so
// credential files never outlive the operation. A snapshot without a refresh
// token is a credentials failure and is never stored, since storing it would
// lose the sign-in for good.
package epicgamesstore
