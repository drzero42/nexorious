package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

type CheckPendingPriceChecksArgs struct{}

func (CheckPendingPriceChecksArgs) Kind() string { return "check_pending_price_checks" }

// CheckPendingPriceChecksWorker starts the Price checks that are due by their
// user's frequency, counted from the user's latest Price check of any source.
type CheckPendingPriceChecksWorker struct {
	river.WorkerDefaults[CheckPendingPriceChecksArgs]
	DB *bun.DB
	LC *joblifecycle.Module
}

// priceCheckSlack is less than the time between two ticks. Without it a check
// started moments after its tick would not be due at the same tick of the next
// hour, day or week.
const priceCheckSlack = 5 * time.Minute

func (w *CheckPendingPriceChecksWorker) Work(ctx context.Context, _ *river.Job[CheckPendingPriceChecksArgs]) error {
	schedules, err := pricetracking.Schedules(ctx, w.DB)
	if err != nil {
		slog.ErrorContext(ctx, "price checks: load schedules", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return nil
	}
	var latest []struct {
		UserID string    `bun:"user_id"`
		At     time.Time `bun:"at"`
	}
	if err := w.DB.NewRaw(
		`SELECT user_id, max(created_at) AS at FROM jobs WHERE job_type = ? GROUP BY user_id`, models.JobTypePriceCheck,
	).Scan(ctx, &latest); err != nil {
		slog.ErrorContext(ctx, "price checks: load latest checks", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		return nil
	}
	last := make(map[string]time.Time, len(latest))
	for _, l := range latest {
		last[l.UserID] = l.At
	}
	now := time.Now()
	for _, s := range schedules {
		ctx := logging.WithUserID(ctx, s.UserID)
		interval, known := s.Frequency.Interval()
		if !known {
			continue
		}
		if at, ok := last[s.UserID]; ok && now.Sub(at) < interval-priceCheckSlack {
			continue
		}
		if _, err := tasks.StartPriceCheck(ctx, w.DB, w.LC, s.UserID, models.JobSourceSystem); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.ErrorContext(ctx, "price checks: start", logging.Cat(logging.CategoryDB), logging.KeyErr, err)
		}
	}
	return nil
}
