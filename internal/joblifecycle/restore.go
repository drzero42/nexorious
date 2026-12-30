package joblifecycle

import (
	"context"
	"fmt"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/jobfailure"
)

// FailAllAfterRestore fails every active Job, of every kind, in a database a
// backup restore has just put in place (docs/job-lifecycle.md, "Outside the
// lifecycle"): nothing that was in flight when the backup was taken can be
// resumed, because the River queue is emptied with it. Each active Job is
// failed with failure, its open items are cancelled, and every owner
// recorded on them is cleared. No ending effects are queued, so a restore
// sends no notifications. Every Job's file_path is cleared too: a Backup
// holds no export files, and the paths in it are not trusted
// (internal/exportfile).
//
// It runs in the caller's transaction (the restore marker's, which also
// empties the queue) and needs no River client and no registered kinds: it
// may run in a process that has neither, such as `nexorious migrate`. Run it
// only before River starts.
func FailAllAfterRestore(ctx context.Context, tx bun.Tx, failure jobfailure.Reason) error {
	rc, err := columnsOf(failure)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if _, err := tx.NewRaw(`
		UPDATE job_items SET status = ?, processed_at = ?, river_job_id = NULL
		WHERE status IN (?)
		  AND job_id IN (SELECT id FROM jobs WHERE status IN (?))`,
		models.JobItemStatusCancelled, now,
		bun.List(models.OpenJobItemStatuses()),
		bun.List(models.ActiveJobStatuses()),
	).Exec(ctx); err != nil {
		return fmt.Errorf("cancel open items: %w", err)
	}
	if _, err := tx.NewRaw(`
		UPDATE jobs SET status = ?, error_message = ?, error_code = ?, error_params = ?, completed_at = ?, river_job_id = NULL
		WHERE status IN (?)`,
		models.JobStatusFailed, scrub(failure.Message), rc.code, rc.params, now, bun.List(models.ActiveJobStatuses()),
	).Exec(ctx); err != nil {
		return fmt.Errorf("fail active jobs: %w", err)
	}
	// A Backup holds no export files, and a path it names is not one this
	// server wrote.
	if _, err := tx.NewRaw(`UPDATE jobs SET file_path = NULL WHERE file_path IS NOT NULL`).Exec(ctx); err != nil {
		return fmt.Errorf("clear export file paths: %w", err)
	}
	return nil
}
