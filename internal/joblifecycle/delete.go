package joblifecycle

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
)

// Delete deletes the user's Job jobID once it has ended. A missing Job, or
// one of another user, is ErrGone; an active one is ErrJobActive. The check
// and the delete run under the Job's row lock.
func (m *Module) Delete(ctx context.Context, jobID, userID string) error {
	return m.run(ctx, "delete", func(ctx context.Context, tx bun.Tx, _ *txState) error {
		job, err := lockJob(ctx, tx, jobID)
		if err != nil {
			return err
		}
		if job.UserID != userID {
			return ErrGone
		}
		if job.IsActive() {
			return ErrJobActive
		}
		_, err = m.deleteJobs(ctx, tx, "id = ?", jobID)
		return err
	})
}

// DeleteEndedBefore deletes the ended Jobs completed before cutoff and
// returns how many it deleted.
func (m *Module) DeleteEndedBefore(ctx context.Context, cutoff time.Time) (int, error) {
	var n int
	err := m.run(ctx, "delete_ended_before", func(ctx context.Context, tx bun.Tx, _ *txState) error {
		var err error
		n, err = m.deleteJobs(ctx, tx, "status IN (?) AND completed_at < ?",
			bun.List(models.EndedJobStatuses()), cutoff)
		return err
	})
	return n, err
}

// DeleteForUser deletes every Job of the user, in the caller's transaction,
// after cancelling their dispatch and item River jobs.
func (m *Module) DeleteForUser(ctx context.Context, tx bun.Tx, userID string) error {
	_, err := m.deleteJobs(ctx, tx, "user_id = ?", userID)
	return err
}

// DeleteAll deletes every Job, in the caller's transaction, after cancelling
// their dispatch and item River jobs. River jobs that belong to no Job are
// left alone.
func (m *Module) DeleteAll(ctx context.Context, tx bun.Tx) error {
	_, err := m.deleteJobs(ctx, tx, "TRUE")
	return err
}

// deleteJobs locks the Jobs matching where, cancels their dispatch and item
// River jobs (queued ones at once, running ones signalled), and deletes them;
// job_items and changes go with them by cascade. Ending-effects River jobs
// are left alone, no ending effects are queued, and nothing is notified. It
// returns how many Jobs it deleted.
func (m *Module) deleteJobs(ctx context.Context, tx bun.Tx, where string, args ...any) (int, error) {
	var ids []string
	if err := tx.NewSelect().Table("jobs").Column("id").Where(where, args...).
		Order("id").For("UPDATE").Scan(ctx, &ids); err != nil {
		return 0, fmt.Errorf("lock jobs: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if err := m.cancelRiverJobsOf(ctx, tx, m.workRiverKinds(), ids, 0); err != nil {
		return 0, err
	}
	if _, err := tx.NewRaw(`DELETE FROM jobs WHERE id IN (?)`, bun.List(ids)).Exec(ctx); err != nil {
		return 0, fmt.Errorf("delete jobs: %w", err)
	}
	return len(ids), nil
}

// workRiverKinds returns the dispatch and item River kinds of every
// registered kind: the River jobs that do a Job's work.
func (m *Module) workRiverKinds() []string {
	var out []string
	for _, k := range m.kinds {
		for _, rk := range k.riverKinds() {
			if !slices.Contains(out, rk) {
				out = append(out, rk)
			}
		}
	}
	return out
}
