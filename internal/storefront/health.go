package storefront

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// The health of a Connection: whether a sync flagged its stored sign-in
// (credentials_error), whether the store is in an outage, and whether its
// scheduled syncs back off. Health is derived from the store's failed sync
// Jobs since its last successful fetch (last_fetched_at), not stored: there is
// no outage or back-off state of its own. Each operation takes a bun.IDB, so
// it runs inside the caller's transaction.

// outageFailure is the outage rule that the sync.failed and sync.recovered
// notifications share (#1344, #1385): a sync of the store, previous_job, that
// failed for anything but its credentials since the store's last successful
// fetch (cfg's last_fetched_at, which Reset sync data leaves alone, unlike
// last_synced_at: #1405). The error text need not match: messages often carry
// varying details, so matching would notify on every attempt again.
// Credentials failures do not count, since they send their own notice. The
// caller joins previous_job (with the store's user_id and source) and cfg.
var outageFailure = `previous_job.job_type = '` + models.JobTypeSync + `'
	AND previous_job.status = '` + string(models.JobStatusFailed) + `'
	AND previous_job.error_code IS DISTINCT FROM '` + jobfailure.StorefrontCredentialsRejected.Code.ID() + `'
	AND (cfg.last_fetched_at IS NULL OR previous_job.completed_at > cfg.last_fetched_at)`

// RecordFetch records a successful library fetch by the sync Job jobID: it
// sets last_synced_at and last_fetched_at to at and clears credentials_error.
// It reports whether the fetch ended an outage (outageFailure), decided before
// last_fetched_at moves past it, so the caller can send sync.recovered in the
// same transaction. A store that failed only for its credentials sent no
// sync.failed, so its recovery is no outage's end.
func RecordFetch(ctx context.Context, db bun.IDB, userID, storefront, jobID string, at time.Time) (endedOutage bool, err error) {
	if err := db.NewRaw(`
		SELECT EXISTS (
			SELECT 1
			FROM jobs AS previous_job
			LEFT JOIN user_sync_configs AS cfg ON cfg.user_id = previous_job.user_id
				AND cfg.storefront = previous_job.source
			WHERE previous_job.user_id = ? AND previous_job.source = ?
				AND previous_job.id <> ?
				AND `+outageFailure+`
		)`, userID, storefront, jobID).Scan(ctx, &endedOutage); err != nil {
		return false, fmt.Errorf("record %s fetch: check outage: %w", storefront, err)
	}
	if _, err := db.NewRaw(
		`UPDATE user_sync_configs SET last_synced_at = ?, last_fetched_at = ?, credentials_error = false, updated_at = now() WHERE user_id = ? AND storefront = ?`,
		at, at, userID, storefront,
	).Exec(ctx); err != nil {
		return false, fmt.Errorf("record %s fetch: %w", storefront, err)
	}
	return endedOutage, nil
}

// RecordCredentialsFailure sets credentials_error for the user's store after a
// sync failed for its credentials. A failure bound to the stored sign-in the
// sync loaded (bound non-nil, #1347) flags the store only while that sign-in
// is still stored, checked in the same UPDATE, so a reconnect or disconnect
// during the sync wins; stillStored is false when it is not. A failure bound
// to no sign-in flags the store unconditionally and reports true.
//
// stillStored does not say whether the flag went from unset to set: the
// caller decides whether the store was healthy from the flag it read when the
// sync started.
func RecordCredentialsFailure(ctx context.Context, db bun.IDB, userID, storefront string, bound *storefrontadapter.CredentialsErrorFor) (stillStored bool, err error) {
	query := `UPDATE user_sync_configs SET credentials_error = true, updated_at = now() WHERE user_id = ? AND storefront = ?`
	args := []any{userID, storefront}
	if bound != nil {
		if bound.Credentials == nil {
			query += ` AND storefront_credentials IS NULL`
		} else {
			query += ` AND storefront_credentials = ?`
			args = append(args, *bound.Credentials)
		}
	}
	res, err := db.NewRaw(query, args...).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("record %s credentials failure: %w", storefront, err)
	}
	if bound != nil {
		if n, _ := res.RowsAffected(); n == 0 { //nolint:errcheck // RowsAffected never errors for this driver; 0 also reads as "replaced"
			return false, nil
		}
	}
	return true, nil
}

// OutageAlreadyNotified reports whether, for the failed sync Job jobID, an
// earlier sync of the same store failed in the same outage (outageFailure),
// which means sync.failed was already sent for it. Comparing completion times
// ignores newer Jobs.
func OutageAlreadyNotified(ctx context.Context, db bun.IDB, jobID string) (bool, error) {
	var repeated bool
	if err := db.NewRaw(`
		SELECT EXISTS (
			SELECT 1
			FROM jobs AS current_job
			JOIN jobs AS previous_job ON previous_job.user_id = current_job.user_id
				AND previous_job.source = current_job.source
			LEFT JOIN user_sync_configs AS cfg ON cfg.user_id = current_job.user_id
				AND cfg.storefront = current_job.source
			WHERE current_job.id = ?
				AND previous_job.completed_at < current_job.completed_at
				AND `+outageFailure+`
		)`, jobID).Scan(ctx, &repeated); err != nil {
		return false, fmt.Errorf("check previous sync failure: %w", err)
	}
	return repeated, nil
}

// syncRetryBase is the wait after a store's first failed sync. Each further
// failure doubles it, up to the store's sync interval (#1344).
const syncRetryBase = 15 * time.Minute

// syncRetryDelay is how long to wait after the newest of failures consecutive
// failed syncs: syncRetryBase doubled per earlier failure, capped at interval.
func syncRetryDelay(failures int, interval time.Duration) time.Duration {
	d := syncRetryBase
	for i := 1; i < failures && d < interval; i++ {
		d *= 2
	}
	return min(d, interval)
}

// Backoff reports whether the store of cfg, whose syncs have been failing,
// should wait before its next scheduled sync, and for how long, given its sync
// interval. The failures counted are the store's failed syncs since its last
// successful fetch (cfg.LastFetchedAt, which Reset sync data leaves alone:
// #1405), manual or scheduled, credentials failures included, unlike the
// outage rule. It returns no error: a failed lookup is logged and reports no
// wait, so it never holds a sync back.
func Backoff(ctx context.Context, db bun.IDB, cfg models.UserSyncConfig, interval time.Duration, now time.Time) (time.Duration, bool) {
	var row struct {
		Failures   int        `bun:"failures"`
		LastFailed *time.Time `bun:"last_failed"`
	}
	if err := db.NewRaw(
		`SELECT COUNT(*) AS failures, MAX(completed_at) AS last_failed FROM jobs
		 WHERE user_id = ? AND source = ? AND job_type = ? AND status = ?
		   AND completed_at IS NOT NULL
		   AND (?::timestamptz IS NULL OR completed_at > ?::timestamptz)`,
		cfg.UserID, cfg.Storefront, models.JobTypeSync, models.JobStatusFailed, cfg.LastFetchedAt, cfg.LastFetchedAt,
	).Scan(ctx, &row); err != nil {
		slog.WarnContext(ctx, "storefront health: count failed syncs", logging.Cat(logging.CategoryDB), logging.KeyErr, err, logging.KeySource, cfg.Storefront)
		return 0, false
	}
	if row.Failures == 0 || row.LastFailed == nil {
		return 0, false
	}
	wait := row.LastFailed.Add(syncRetryDelay(row.Failures, interval)).Sub(now)
	return wait, wait > 0
}
