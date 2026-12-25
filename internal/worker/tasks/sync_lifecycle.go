package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/externalgame"
	"github.com/drzero42/nexorious/internal/jobdiff"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/storefront"
)

// syncKind is the sync Job kind on the lifecycle module (#1268): a dispatch
// that adds the storefront library's games in batches, then match and write
// per game. Whatever the module queues by itself for a sync item (Retry,
// recovery) is an igdb_match, whose fast paths
// send an already matched or skipped game on to the write stage.
func syncKind() *joblifecycle.Kind {
	return &joblifecycle.Kind{
		JobType:            models.JobTypeSync,
		UserScope:          joblifecycle.UserScopeJob,
		DispatchRiverKinds: []string{DispatchSyncArgs{}.Kind()},
		ItemRiverKinds:     []string{IGDBMatchArgs{}.Kind(), UserGameArgs{}.Kind()},
		ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
			return IGDBMatchArgs{JobItemID: it.ID}, nil
		},
		DispatchArgs: func(j *models.Job) (river.JobArgs, error) {
			return DispatchSyncArgs{JobID: j.ID, UserID: j.UserID, Storefront: j.Source}, nil
		},
		// One active sync per user and storefront.
		DuplicateKey: func(j *models.Job) (joblifecycle.DupKey, bool) {
			return joblifecycle.DupKey{Source: j.Source, UserID: j.UserID}, true
		},
		HasEffects: endingEffectsOnly,
		Effects:    syncEffects,
		// A failed item fails its game (#2101), whoever failed it.
		ItemFailed: func(ctx context.Context, tx bun.Tx, _ *models.Job, it *models.JobItem) error {
			if it.ExternalGameID == nil {
				return nil
			}
			return externalgame.MarkFailed(ctx, tx, *it.ExternalGameID)
		},
		Observer: syncObserver{},
	}
}

// syncFailure is the kind data of a failed sync. A Job failed by recovery
// carries none.
type syncFailure struct {
	// Credentials: the sync failed for its credentials.
	Credentials bool `json:"credentials,omitempty"`
	// Notify: this failure set credentials_error on a store that was
	// healthy, so the user is told. A repeat, or a failure bound to a
	// sign-in the user has since replaced (#1347), notifies nobody.
	Notify bool `json:"notify,omitempty"`
}

// syncObserver records the sync metrics: items as they end, and a Job's
// outcome on its first ending. A cancelled sync records no outcome.
type syncObserver struct{}

func (syncObserver) ItemEnded(ctx context.Context, job models.Job, status models.JobItemStatus) {
	observability.RecordSyncItems(ctx, job.Source, string(status), 1)
}

func (syncObserver) JobEnded(ctx context.Context, job models.Job, outcome models.JobStatus, failedItems int) {
	switch outcome {
	case models.JobStatusFailed:
		observability.RecordSyncOutcome(ctx, job.Source, "failed")
	case models.JobStatusCompleted:
		if failedItems > 0 {
			observability.RecordSyncOutcome(ctx, job.Source, "completed_with_errors")
		} else {
			observability.RecordSyncOutcome(ctx, job.Source, "completed")
		}
	}
}

// syncEffects are the sync kind's ending effects. Each is idempotent for
// its Job: notifications carry a dedup key per Job and type.
func syncEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	switch e.Outcome {
	case joblifecycle.OutcomeCompleted:
		return syncCompletedEffects(ctx, db, e)
	case joblifecycle.OutcomeFailed:
		return syncFailedEffects(ctx, db, e)
	}
	return nil
}

// newlyUnmatched counts the sets of editions (externalgame.EditionKey) with a
// game the Job left Unmatched (unmatchedResult) that is still Unmatched and
// that no earlier sync left Unmatched: a game that stays Unmatched across
// syncs is reported once (#2101).
func newlyUnmatched(ctx context.Context, db bun.IDB, jobID string) (int, error) {
	var n int
	if err := db.NewRaw(`
		SELECT count(DISTINCT (`+externalgame.EditionKey("eg")+`))
		FROM job_items ji
		JOIN external_games eg ON eg.id = ji.external_game_id
		WHERE ji.job_id = ? AND ji.result @> ?::jsonb AND eg.state = ?
		  AND NOT EXISTS (
			SELECT 1 FROM job_items p
			WHERE p.external_game_id = ji.external_game_id AND p.job_id <> ji.job_id
			  AND p.created_at < ji.created_at AND p.result @> ?::jsonb)`,
		jobID, string(unmatchedResult), models.ExternalGameUnmatched, string(unmatchedResult),
	).Scan(ctx, &n); err != nil {
		return 0, fmt.Errorf("count newly unmatched games: %w", err)
	}
	return n, nil
}

// syncCompletedEffects sends sync completed (or completed with errors), the
// sync diff and sync.needs_review when the sync newly left games Unmatched,
// then queues the store-link refresh for the storefront: the Unmatched list
// shows each game's store link.
func syncCompletedEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	job := e.Job
	failed, err := joblifecycle.FailedItemCount(ctx, db, job.ID)
	if err != nil {
		return err
	}
	events := make([]notify.EmitParams, 0, 3)
	if failed > 0 {
		events = append(events, notify.EmitParams{
			Type: notify.TypeSyncCompletedWithErrors, Scope: notify.ScopeUser, ActorUserID: job.UserID,
			Payload:  notify.SyncCompletedWithErrorsPayload{Storefront: job.Source, Failed: failed, JobID: job.ID},
			DedupKey: job.ID + ":" + notify.TypeSyncCompletedWithErrors,
		})
	} else {
		events = append(events, notify.EmitParams{
			Type: notify.TypeSyncCompleted, Scope: notify.ScopeUser, ActorUserID: job.UserID,
			Payload:  notify.SyncCompletedPayload{Storefront: job.Source, JobID: job.ID},
			DedupKey: job.ID + ":" + notify.TypeSyncCompleted,
		})
	}
	unmatched, err := newlyUnmatched(ctx, db, job.ID)
	if err != nil {
		return err
	}
	if unmatched > 0 {
		events = append(events, notify.EmitParams{
			Type: notify.TypeSyncNeedsReview, Scope: notify.ScopeUser, ActorUserID: job.UserID,
			Payload:  notify.SyncNeedsReviewPayload{Storefront: job.Source, Count: unmatched, JobID: job.ID},
			DedupKey: job.ID + ":" + notify.TypeSyncNeedsReview,
		})
	}
	diff, err := syncDiff(ctx, db, job)
	if err != nil {
		return err
	}
	if diff != nil {
		events = append(events, *diff)
	}
	if err := emitAll(ctx, db, events...); err != nil {
		return err
	}
	return queueStoreLinkRefresh(ctx, e)
}

// queueStoreLinkRefresh queues the scoped, incremental store-link enrichment
// for the sync's user and storefront. Its dispatch creates its own Job, skips
// while an equivalent one is active, and run again finds nothing new to do.
func queueStoreLinkRefresh(ctx context.Context, e joblifecycle.Effect) error {
	if err := e.Insert(ctx, StoreLinkRefreshDispatchArgs{UserID: e.Job.UserID, Storefront: e.Job.Source}); err != nil {
		return fmt.Errorf("queue store-link refresh: %w", err)
	}
	return nil
}

// syncFailedEffects sends sync.failed or sync.auth_expired. A credentials
// failure notifies only when it set the flag on a healthy store. Any other
// failure (also one failed by recovery, which carries no kind data) notifies
// once per outage: only the first failure since the store's last successful
// sync (#1344).
func syncFailedEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	job := e.Job
	var data syncFailure
	if len(e.KindData) > 0 {
		if err := json.Unmarshal(e.KindData, &data); err != nil {
			return fmt.Errorf("decode kind data: %w", err)
		}
	}
	if data.Credentials {
		if !data.Notify {
			return nil
		}
		subscribed, err := userSubscribed(ctx, db, job.UserID, notify.TypeSyncAuthExpired)
		if err != nil {
			return err
		}
		if subscribed {
			return emitAll(ctx, db, authExpiredEvent(job.UserID, job.Source, job.ID))
		}
		// Not subscribed to the actionable event: sync.failed, so nobody is
		// left silent.
		return emitAll(ctx, db, syncFailedEvent(job, storedFailureOf(jobfailure.StorefrontCredentialsRejected)))
	}
	repeated, err := storefront.OutageAlreadyNotified(ctx, db, job.ID)
	if err != nil {
		return err
	}
	if repeated {
		slog.InfoContext(ctx, "sync: store is still failing; sync.failed already sent for this outage", logging.KeySource, job.Source)
		return nil
	}
	return emitAll(ctx, db, syncFailedEvent(job, jobFailure(job)))
}

// authExpiredEvent tells the user the storefront refused a sign-in and it must
// be entered again.
func authExpiredEvent(userID, storefront, jobID string) notify.EmitParams {
	return notify.EmitParams{
		Type: notify.TypeSyncAuthExpired, Scope: notify.ScopeUser, ActorUserID: userID,
		Payload:  notify.SyncAuthExpiredPayload{Storefront: storefront},
		DedupKey: jobID + ":" + notify.TypeSyncAuthExpired,
	}
}

func syncFailedEvent(job *models.Job, f storedFailure) notify.EmitParams {
	return notify.EmitParams{
		Type: notify.TypeSyncFailed, Scope: notify.ScopeUser, ActorUserID: job.UserID,
		Payload:  notify.SyncFailedPayload{Storefront: job.Source, Error: f.Message, Code: f.Code, Params: f.Params, JobID: job.ID},
		DedupKey: job.ID + ":" + notify.TypeSyncFailed,
	}
}

// emitAll writes the events and their deliveries in one transaction, so a
// retried effect never finds an event without its delivery.
func emitAll(ctx context.Context, db *bun.DB, events ...notify.EmitParams) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, p := range events {
			if err := notify.EmitTx(ctx, tx, p); err != nil {
				return fmt.Errorf("emit %s: %w", p.Type, err)
			}
		}
		return nil
	})
}

// emitSyncRecovered sends sync.recovered for a fetch that ended an outage
// which sent sync.failed (storefront.RecordFetch), in the transaction that
// records the fetch (#1385).
func emitSyncRecovered(ctx context.Context, tx bun.Tx, p DispatchSyncArgs) error {
	if err := notify.EmitTx(ctx, tx, notify.EmitParams{
		Type: notify.TypeSyncRecovered, Scope: notify.ScopeUser, ActorUserID: p.UserID,
		Payload:  notify.SyncRecoveredPayload{Storefront: p.Storefront, JobID: p.JobID},
		DedupKey: p.JobID + ":" + notify.TypeSyncRecovered,
	}); err != nil {
		return fmt.Errorf("emit %s: %w", notify.TypeSyncRecovered, err)
	}
	return nil
}

// userSubscribed reports whether the user is subscribed to eventType.
func userSubscribed(ctx context.Context, db bun.IDB, userID, eventType string) (bool, error) {
	var subscribed bool
	if err := db.NewRaw(
		`SELECT EXISTS(SELECT 1 FROM notification_subscriptions WHERE user_id = ? AND event_type = ?)`,
		userID, eventType,
	).Scan(ctx, &subscribed); err != nil {
		return false, fmt.Errorf("subscription check: %w", err)
	}
	return subscribed, nil
}

// storefrontDisplayName resolves a storefront slug (e.g. "steam",
// "playstation-store") to its display name from the storefronts reference
// table, or "" when the slug is unknown.
func storefrontDisplayName(ctx context.Context, db bun.IDB, slug string) (string, error) {
	if slug == "" {
		return "", nil
	}
	var name string
	if err := db.NewRaw(`SELECT display_name FROM storefronts WHERE name = ?`, slug).Scan(ctx, &name); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("lookup storefront display_name: %w", err)
	}
	return name, nil
}

// syncDiff returns the sync.diff event for the Job's added and removed
// lines, with their platforms, or nil when there are none.
func syncDiff(ctx context.Context, db bun.IDB, job *models.Job) (*notify.EmitParams, error) {
	lines, err := jobdiff.Lines(ctx, db, job.ID)
	if err != nil {
		return nil, fmt.Errorf("sync diff: %w", err)
	}
	added := []notify.DiffGame{}
	removed := []notify.DiffGame{}
	for _, l := range lines {
		switch l.List {
		case enum.ChangeAdded:
			added = append(added, notify.DiffGame{Title: l.Title, Platforms: l.Platforms})
		case enum.ChangeRemoved:
			removed = append(removed, notify.DiffGame{Title: l.Title, Platforms: l.Platforms})
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil, nil
	}
	name, err := storefrontDisplayName(ctx, db, job.Source)
	if err != nil {
		return nil, err
	}
	return &notify.EmitParams{
		Type: notify.TypeSyncDiff, Scope: notify.ScopeUser, ActorUserID: job.UserID,
		Payload:  notify.SyncDiffPayload{Storefront: name, Added: added, Removed: removed, JobID: job.ID},
		DedupKey: job.ID + ":" + notify.TypeSyncDiff,
	}, nil
}
