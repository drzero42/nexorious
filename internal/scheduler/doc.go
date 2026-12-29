// Package scheduler holds the server's periodic River jobs. BuildPeriodicJobs
// lists them with their schedules: cleanups (old Jobs, expired exports,
// sessions and login attempt counts, unreferenced games and Custom covers, old sync changes, old
// notification events), starting due storefront syncs (CheckPendingSyncs, with
// backoff for a store that keeps failing, skipping one that cannot be synced),
// the Job lifecycle's recovery, metadata refresh, the scheduled backup and,
// when enabled, the update check. cmd/nexorious registers the workers.
//
// A sync it starts is created through internal/joblifecycle, like a manual one,
// so an active sync for the same store is left alone. MaintenanceJobKinds names
// the routine kinds whose successful runs are logged at Debug.
package scheduler
