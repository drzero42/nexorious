package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/pricetracking"
)

// trackAllKind is Track all: one Job per user, with an item per game it is to
// start tracking.
func trackAllKind() *joblifecycle.Kind {
	return &joblifecycle.Kind{
		JobType:        models.JobTypeTrackAllPrices,
		UserScope:      joblifecycle.UserScopeJob,
		ItemRiverKinds: []string{TrackAllItemArgs{}.Kind()},
		ItemArgs: func(_ *models.Job, it *models.JobItem) (river.JobArgs, error) {
			return TrackAllItemArgs{JobItemID: it.ID}, nil
		},
		// Its items are created with it, so it has no dispatch to lose.
		DispatchLost: jobfailure.DispatchLost,
		DuplicateKey: func(j *models.Job) (joblifecycle.DupKey, bool) {
			return joblifecycle.DupKey{Source: j.Source, UserID: j.UserID}, true
		},
		HasEffects: func(o joblifecycle.Outcome) bool { return o == joblifecycle.OutcomeCompleted },
		Effects:    trackAllEffects,
	}
}

// StartTrackAll starts tracking every game on the user's Wishlist that isn't
// tracked. With none it creates nothing and returns the zero Created.
func StartTrackAll(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, userID string) (joblifecycle.Created, error) {
	games, err := pricetracking.UntrackedGames(ctx, db, userID)
	if err != nil || len(games) == 0 {
		return joblifecycle.Created{}, err
	}
	items := make([]joblifecycle.NewItem, 0, len(games))
	for _, g := range games {
		items = append(items, joblifecycle.NewItem{UserID: userID, ItemKey: g.UserGameID, SourceTitle: g.Title})
	}
	return lc.CreateWithItems(ctx, joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypeTrackAllPrices, Source: models.JobSourceManual, Priority: models.JobPriorityLow,
	}, items, nil)
}

// QueueTrackAll is the River queue of Track all's items. Like the Price check's
// they wait on the Sellers' rate limits, and a long Wishlist must not hold up
// the checks.
const QueueTrackAll = "track_all_prices"

// trackAllAttempts are for errors of the server: a Seller that doesn't answer
// fails nothing.
const trackAllAttempts = 3

// TrackAllItemArgs starts tracking one game.
type TrackAllItemArgs struct {
	JobItemID string `json:"job_item_id"`
}

func (TrackAllItemArgs) Kind() string { return "track_all_item" }

func (TrackAllItemArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: trackAllAttempts, Priority: 3, Queue: QueueTrackAll}
}

type TrackAllItemWorker struct {
	river.WorkerDefaults[TrackAllItemArgs]
	DB     *bun.DB
	LC     *joblifecycle.Module
	Prices *pricetracking.Module
}

// Timeout leaves time to wait for the Sellers' hourly rate limits.
func (w *TrackAllItemWorker) Timeout(*river.Job[TrackAllItemArgs]) time.Duration {
	return 2 * time.Hour
}

// Work starts tracking the item's game (its item_key). One that is tracked by
// now, or no longer on the Wishlist, needs nothing more.
func (w *TrackAllItemWorker) Work(ctx context.Context, job *river.Job[TrackAllItemArgs]) error {
	ctx, item, done, err := loadOwnedItem(ctx, w.DB, w.LC, job.Args.JobItemID, job.ID)
	if done || err != nil {
		return err
	}
	err = w.Prices.TrackUnattended(ctx, item.UserID, item.ItemKey)
	if err == nil || errors.Is(err, pricetracking.ErrNotFound) || errors.Is(err, pricetracking.ErrNotWishlisted) {
		return exitOrRetry(ctx, w.LC.EndItem(ctx, item.ID, job.ID, joblifecycle.ItemResult{Status: models.JobItemStatusCompleted}))
	}
	if ctx.Err() != nil || !lastAttempt(job.JobRow) {
		return exitOrRetry(ctx, fmt.Errorf("track a game's prices: %w", err))
	}
	return failItem(ctx, w.LC, item.ID, job.ID, jobfailure.Raw(err.Error()))
}

// trackAllEffects tells of the games that were on target when the Job started
// tracking them. As for a Price check, taking them is what keeps them from
// being sent twice.
func trackAllEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	var games []string
	if err := db.NewSelect().Model((*models.JobItem)(nil)).Column("item_key").Where("job_id = ?", e.Job.ID).Scan(ctx, &games); err != nil {
		return fmt.Errorf("load track all items: %w", err)
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		notices, err := pricetracking.TakeStarted(ctx, tx, e.Job.UserID, games)
		if err != nil {
			return err
		}
		events, err := noticeEvents(ctx, tx, e.Job, notices)
		if err != nil {
			return err
		}
		return emitWishlistEvents(ctx, tx, e.Job, events)
	})
}
