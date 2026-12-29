package tasks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/importer"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/notify"
)

// importDuplicateKey allows one active import per user and source.
func importDuplicateKey(j *models.Job) (joblifecycle.DupKey, bool) {
	return joblifecycle.DupKey{Source: j.Source, UserID: j.UserID}, true
}

// endingEffectsOnly: the kind has ending effects when its Job completes or
// fails, the only two ways a Job ends. The import kinds and sync use it.
func endingEffectsOnly(o joblifecycle.Outcome) bool {
	return o == joblifecycle.OutcomeCompleted || o == joblifecycle.OutcomeFailed
}

// RegisterLifecycleKinds registers the Job kinds that are on the lifecycle
// module.
func RegisterLifecycleKinds(m *joblifecycle.Module) {
	m.Register(syncKind())
	m.Register(priceCheckKind())
	m.Register(trackAllKind())
	m.Register(&joblifecycle.Kind{
		JobType: models.JobTypeMetadataRefresh,
		// Shared game metadata: no line names a user, not even the admin
		// that owns the Job.
		UserScope:          joblifecycle.UserScopeNone,
		DispatchRiverKinds: []string{MetadataRefreshDispatchArgs{}.Kind()},
		ItemRiverKinds:     []string{MetadataRefreshItemArgs{}.Kind()},
		ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
			return MetadataRefreshItemArgs{JobItemID: it.ID}, nil
		},
		DispatchArgs: func(j *models.Job) (river.JobArgs, error) {
			return MetadataRefreshDispatchArgs{JobID: j.ID}, nil
		},
		// One active metadata refresh in all.
		DuplicateKey: func(*models.Job) (joblifecycle.DupKey, bool) {
			return joblifecycle.DupKey{Source: models.JobSourceSystem}, true
		},
	})
	m.Register(&joblifecycle.Kind{
		JobType: models.JobTypeStoreLinkRefresh,
		// Each item is one user's store; the Job may span every user (and
		// is then owned by an admin), so its own lines name nobody.
		UserScope:          joblifecycle.UserScopeItems,
		DispatchRiverKinds: []string{StoreLinkRefreshDispatchArgs{}.Kind()},
		ItemRiverKinds:     []string{StoreLinkRefreshItemArgs{}.Kind()},
		ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
			return StoreLinkRefreshItemArgs{JobItemID: it.ID}, nil
		},
		// Source system is a forced, all-users refresh; a storefront source
		// is that user's storefront, not forced. Those are the only two
		// combinations ever created.
		DispatchArgs: func(j *models.Job) (river.JobArgs, error) {
			if j.Source == models.JobSourceSystem {
				return StoreLinkRefreshDispatchArgs{JobID: j.ID, Force: true}, nil
			}
			return StoreLinkRefreshDispatchArgs{JobID: j.ID, UserID: j.UserID, Storefront: j.Source}, nil
		},
		// Source system: one in all. A storefront source: one per user.
		DuplicateKey: func(j *models.Job) (joblifecycle.DupKey, bool) {
			if j.Source == models.JobSourceSystem {
				return joblifecycle.DupKey{Source: j.Source}, true
			}
			return joblifecycle.DupKey{Source: j.Source, UserID: j.UserID}, true
		},
	})
	m.Register(&joblifecycle.Kind{
		JobType:            models.JobTypeExport,
		UserScope:          joblifecycle.UserScopeJob,
		DispatchRiverKinds: []string{ExportJSONArgs{}.Kind(), ExportCSVArgs{}.Kind()},
		ItemArgs: func(*models.Job, *models.JobItem) (river.JobArgs, error) {
			return nil, errors.New("an export has no items")
		},
		DispatchArgs: func(j *models.Job) (river.JobArgs, error) {
			switch j.Source {
			case models.JobSourceNexorious:
				return ExportJSONArgs{JobID: j.ID}, nil
			case models.JobSourceCSV:
				return ExportCSVArgs{JobID: j.ID}, nil
			}
			return nil, fmt.Errorf("unknown export source %q", j.Source)
		},
		// Starting a second export is allowed.
		DuplicateKey: func(*models.Job) (joblifecycle.DupKey, bool) { return joblifecycle.DupKey{}, false },
		HasEffects: func(o joblifecycle.Outcome) bool {
			return o == joblifecycle.OutcomeCompleted || o == joblifecycle.OutcomeFailed
		},
		Effects: exportEffects,
	})
	// The import: every Import source, including ones that have since been
	// removed from the registry, so their Jobs are still completed,
	// cancelled and recovered. Match, then finalize; an export's games carry
	// their IGDB id, so match hands them straight to finalize.
	m.Register(&joblifecycle.Kind{
		JobType:   models.JobTypeImport,
		UserScope: joblifecycle.UserScopeJob,
		// import_item is the kind a Nexorious export's items ran on before
		// the upgrade; remove it with ImportItemArgs.
		ItemRiverKinds: []string{ImportMatchArgs{}.Kind(), ImportFinalizeArgs{}.Kind(), ImportItemArgs{}.Kind()},
		// An item that has its IGDB game (Resolved, or matched before it
		// failed) goes to finalize; one that failed in match goes to match.
		ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
			if it.ResolvedIGDBID != nil {
				return ImportFinalizeArgs{JobItemID: it.ID}, nil
			}
			return ImportMatchArgs{JobItemID: it.ID}, nil
		},
		// An import whose upload handler died before it had created every
		// item: its items are created with its Job, so its dispatch cannot be
		// run again.
		DispatchLost: jobfailure.ImportUploadLost,
		DuplicateKey: importDuplicateKey,
		HasEffects:   endingEffectsOnly,
		Effects: func(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
			return importEffects(ctx, db, m, e)
		},
	})
}

// importEffects sends the import notification and, on its Job's first
// ending, applies the pools the Import carried (a Nexorious export's). The
// notification goes first so a pools error that never goes away cannot hold
// it back. Pools are applied on the first ending only: applying the file's
// pools again after a Retry would recreate pools the user deleted since. Last,
// whether or not that worked, it starts a Price check when the Import restored
// Listings.
func importEffects(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, e joblifecycle.Effect) error {
	p := notify.EmitParams{Scope: notify.ScopeUser, ActorUserID: e.Job.UserID}
	switch e.Outcome {
	case joblifecycle.OutcomeCompleted:
		failed, err := joblifecycle.FailedItemCount(ctx, db, e.Job.ID)
		if err != nil {
			return err
		}
		if failed > 0 {
			p.Type = notify.TypeImportFailed
			p.Payload = notify.ImportFailedPayload{JobID: e.Job.ID, Failed: failed, Error: fmt.Sprintf("%d item(s) failed to import", failed)}
		} else {
			p.Type = notify.TypeImportCompleted
			p.Payload = notify.ImportCompletedPayload{JobID: e.Job.ID}
		}
	case joblifecycle.OutcomeFailed:
		f := jobFailure(e.Job)
		p.Type = notify.TypeImportFailed
		p.Payload = notify.ImportFailedPayload{JobID: e.Job.ID, Error: f.Message, Code: f.Code, Params: f.Params}
	default:
		return nil
	}
	p.DedupKey = e.Job.ID + ":" + p.Type
	if err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return notify.EmitTx(ctx, tx, p)
	}); err != nil {
		return fmt.Errorf("emit %s: %w", p.Type, err)
	}
	if e.Outcome != joblifecycle.OutcomeCompleted {
		return nil
	}
	var poolsErr error
	if e.FirstEnd {
		poolsErr = importer.ApplyPools(ctx, db, e.Job.ID, e.Job.UserID)
	}
	return errors.Join(poolsErr, checkRestoredPrices(ctx, db, lc, e.Job))
}

// checkRestoredPrices starts a Price check when an Import restored Listings,
// which have no price yet. Its source is system: a manual check would keep news
// of the user's other Listings from them. It runs on every completion, as a
// Retry can restore more; one check too many does no harm.
func checkRestoredPrices(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, job *models.Job) error {
	restored, err := db.NewSelect().Model((*models.JobItem)(nil)).
		Where("job_id = ?", job.ID).Where("(result->>?)::int > 0", restoredListingsKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("look for restored listings: %w", err)
	}
	if !restored {
		return nil
	}
	if _, err := StartPriceCheck(ctx, db, lc, job.UserID, models.JobSourceSystem); err != nil {
		return fmt.Errorf("check restored prices: %w", err)
	}
	return nil
}

// exportEffects sends the export completed / failed notification. The event
// and its delivery are written in one transaction, so a retried effect never
// finds the event without its delivery; the dedup key makes it idempotent.
func exportEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	p := notify.EmitParams{Scope: notify.ScopeUser, ActorUserID: e.Job.UserID}
	switch e.Outcome {
	case joblifecycle.OutcomeCompleted:
		var path string
		if e.Job.FilePath != nil {
			path = *e.Job.FilePath
		}
		p.Type = notify.TypeExportCompleted
		p.Payload = notify.ExportCompletedPayload{JobID: e.Job.ID, FilePath: path}
	case joblifecycle.OutcomeFailed:
		f := jobFailure(e.Job)
		p.Type = notify.TypeExportFailed
		p.Payload = notify.ExportFailedPayload{JobID: e.Job.ID, Error: f.Message, Code: f.Code, Params: f.Params}
	default:
		return nil
	}
	p.DedupKey = e.Job.ID + ":" + p.Type
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return notify.EmitTx(ctx, tx, p)
	})
}

// storedFailure is a failure as a failed Job stores it: its English
// message, and for a known cause its failure code id and params.
type storedFailure struct {
	Message string
	Code    string
	Params  map[string]any
}

// storedFailureOf is r as a Job stores it.
func storedFailureOf(r jobfailure.Reason) storedFailure {
	return storedFailure{Message: r.Message, Code: r.Code.ID(), Params: r.Params}
}

// jobFailure is the failure the failed job stored.
func jobFailure(job *models.Job) storedFailure {
	var f storedFailure
	if job.ErrorMessage != nil {
		f.Message = *job.ErrorMessage
	}
	if job.ErrorCode != nil {
		f.Code = *job.ErrorCode
		f.Params = job.ErrorParams
	}
	return f
}

// exitOrRetry turns the error of a lifecycle call into what a worker
// returns: its own cancelled context first (River puts the job back or ends
// it), nil for a refusal (nothing left to do), else the error, so River
// retries.
func exitOrRetry(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if joblifecycle.IsRefusal(err) {
		slog.InfoContext(ctx, "job lifecycle: refused, nothing to do", logging.KeyErr, err)
		return nil
	}
	return err
}

// lastAttempt reports whether River will not run this job again on error.
func lastAttempt(rj *rivertype.JobRow) bool { return rj.Attempt >= rj.MaxAttempts }

// loadOwnedItem loads the item a lifecycle item worker was queued for and
// checks the worker still owns it. It returns ctx carrying the item's log
// fields (job_id, and user_id when the kind's UserScope says so; see
// joblifecycle.Owns). done=true means it has nothing to do (the item is gone
// or owned by someone else); err is a database error to return.
func loadOwnedItem(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, itemID string, riverJobID int64) (_ context.Context, item *models.JobItem, done bool, err error) {
	var it models.JobItem
	if err := db.NewSelect().Model(&it).Where("id = ?", itemID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ctx, nil, true, nil
		}
		return ctx, nil, false, exitOrRetry(ctx, fmt.Errorf("load job_item: %w", err))
	}
	ctx, err = lc.Owns(ctx, itemID, riverJobID)
	if err != nil {
		return ctx, nil, true, exitOrRetry(ctx, err)
	}
	return ctx, &it, false, nil
}

// failItem fails an item its worker owns, with failure.
func failItem(ctx context.Context, lc *joblifecycle.Module, itemID string, riverJobID int64, failure jobfailure.Reason) error {
	return exitOrRetry(ctx, lc.EndItem(ctx, itemID, riverJobID, joblifecycle.ItemResult{
		Status: models.JobItemStatusFailed, Reason: failure,
	}))
}

// maintDedupKey keys an admin maintenance notification so a dispatch that is
// run again does not send it twice. Keys are unique across all events.
func maintDedupKey(id any, typ string) string { return fmt.Sprintf("%v:%s", id, typ) }
