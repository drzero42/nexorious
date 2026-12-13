package tasks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river/rivertype"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
)

// refreshDispatch is the dispatch the metadata and store-link refresh
// dispatchers share. A refresh dispatch either fills a Job an admin created
// (fill) or runs before any Job exists and creates its Job with all its
// items (create). action is the dispatch's River kind: it starts each log
// line and names the dispatch in the admin's notifications.
type refreshDispatch struct {
	action string
	db     *bun.DB
	lc     *joblifecycle.Module
}

// refreshFill is what a refresh fills its Job with.
type refreshFill struct {
	dispatched joblifecycle.Dispatched
	// logAttrs are added to the "dispatched" log line.
	logAttrs []any
}

// dispatchRefused is a plan's error that fails the Job at once, without the
// retries an ordinary error gets.
type dispatchRefused struct{ reason jobfailure.Reason }

func (e dispatchRefused) Error() string { return e.reason.Message }

// fill fills the Job jobID an admin created, with rj as its dispatch owner.
// plan selects the work for the Job. An error from plan or from marking the
// Job dispatched is retried, and fails the Job on the last attempt; a
// dispatchRefused from plan fails the Job at once.
func (d refreshDispatch) fill(ctx context.Context, rj *rivertype.JobRow, jobID string, plan func(ctx context.Context, job *models.Job) (refreshFill, error)) error {
	ctx, job, err := d.lc.StartDispatch(ctx, jobID, rj.ID)
	if err != nil {
		return exitOrRetry(ctx, err)
	}
	p, err := plan(ctx, job)
	if err != nil {
		if refused, ok := errors.AsType[dispatchRefused](err); ok {
			return failMaintDispatch(ctx, d.lc, jobID, rj, d.action, refused.reason)
		}
		if ctx.Err() == nil && lastAttempt(rj) {
			return failMaintDispatch(ctx, d.lc, jobID, rj, d.action, jobfailure.Raw(err.Error()))
		}
		return exitOrRetry(ctx, err)
	}
	if err := d.lc.MarkDispatched(ctx, jobID, rj.ID, p.dispatched); err != nil {
		if ctx.Err() == nil && !joblifecycle.IsRefusal(err) && lastAttempt(rj) {
			return failMaintDispatch(ctx, d.lc, jobID, rj, d.action, jobfailure.Raw(err.Error()))
		}
		return exitOrRetry(ctx, err)
	}
	slog.InfoContext(ctx, d.action+": dispatched", p.logAttrs...)
	return nil
}

// create creates the Job nj with items, or nothing when there are no items
// or an equivalent Job is active. own runs in the creating transaction.
// logAttrs are added to the "job created" log line. An error is returned to
// River, and on the last attempt the admin is told.
func (d refreshDispatch) create(ctx context.Context, rj *rivertype.JobRow, nj joblifecycle.NewJob, items []joblifecycle.NewItem, own joblifecycle.OwnWrite, logAttrs ...any) error {
	if len(items) == 0 {
		return nil
	}
	nj.TotalItems = len(items)
	c, err := d.lc.CreateWithItems(ctx, nj, items, own)
	if err != nil {
		return d.fail(ctx, rj, err)
	}
	if !c.Created {
		slog.InfoContext(ctx, d.action+": equivalent job active, skipping", "existing_job_id", c.JobID)
		return nil
	}
	slog.InfoContext(logging.WithJobID(ctx, c.JobID), d.action+": job created", logAttrs...)
	return nil
}

// firstAdmin returns the user who owns a refresh Job that no user started:
// the first admin. It returns "" and a nil error when there is no admin; the
// dispatch then skips, and firstAdmin has logged why.
func (d refreshDispatch) firstAdmin(ctx context.Context, rj *rivertype.JobRow) (string, error) {
	var userID string
	err := d.db.NewRaw(`SELECT id FROM users WHERE is_admin = true ORDER BY created_at LIMIT 1`).Scan(ctx, &userID)
	if errors.Is(err, sql.ErrNoRows) {
		slog.WarnContext(ctx, d.action+": no admin user found, skipping")
		return "", nil
	}
	if err != nil {
		return "", d.fail(ctx, rj, fmt.Errorf("query admin user: %w", err))
	}
	return userID, nil
}

// fail handles an error of a dispatch that has no Job yet.
func (d refreshDispatch) fail(ctx context.Context, rj *rivertype.JobRow, err error) error {
	return maintDispatchError(ctx, d.db, rj, d.action, err)
}
