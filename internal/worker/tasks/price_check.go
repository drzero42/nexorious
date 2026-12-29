package tasks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/jobfailure"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/notify"
	"github.com/drzero42/nexorious/internal/pricetracking"
)

// priceCheckKind is the Price check: one Job per user and run, with an item
// per Seller. Its source says who started it: system on the user's schedule,
// manual when they look at the result, which is then not notified. The two are
// no duplicates of each other, so a manual check never joins one that
// notifies.
func priceCheckKind() *joblifecycle.Kind {
	return &joblifecycle.Kind{
		JobType:        models.JobTypePriceCheck,
		UserScope:      joblifecycle.UserScopeJob,
		ItemRiverKinds: []string{PriceCheckItemArgs{}.Kind()},
		ItemArgs: func(j *models.Job, it *models.JobItem) (river.JobArgs, error) {
			return PriceCheckItemArgs{JobItemID: it.ID, Quiet: priceCheckQuiet(j)}, nil
		},
		// Its items are created with it, so it has no dispatch to lose.
		DispatchLost: jobfailure.DispatchLost,
		DuplicateKey: func(j *models.Job) (joblifecycle.DupKey, bool) {
			return joblifecycle.DupKey{Source: j.Source, UserID: j.UserID}, true
		},
		HasEffects: func(o joblifecycle.Outcome) bool { return o == joblifecycle.OutcomeCompleted },
		Effects:    priceCheckEffects,
	}
}

// priceCheckQuiet: the user is looking at the result.
func priceCheckQuiet(j *models.Job) bool { return j.Source == models.JobSourceManual }

// StartPriceCheck starts a Price check of the user's Listings, with source
// system or manual. With no Listing to check it creates nothing and returns
// the zero Created.
func StartPriceCheck(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, userID, source string) (joblifecycle.Created, error) {
	sellers, err := pricetracking.SellersToCheck(ctx, db, userID)
	if err != nil || len(sellers) == 0 {
		return joblifecycle.Created{}, err
	}
	items := make([]joblifecycle.NewItem, 0, len(sellers))
	for _, s := range sellers {
		name, err := sellerDisplayName(ctx, db, s)
		if err != nil {
			return joblifecycle.Created{}, err
		}
		items = append(items, joblifecycle.NewItem{UserID: userID, ItemKey: s, SourceTitle: name})
	}
	priority := models.JobPriorityLow
	if source == models.JobSourceManual {
		priority = models.JobPriorityHigh
	}
	return lc.CreateWithItems(ctx, joblifecycle.NewJob{
		UserID: userID, JobType: models.JobTypePriceCheck, Source: source, Priority: priority,
	}, items, nil)
}

// RestartPriceCheck starts a manual Price check for a user whose Deal region
// changed. One still under way asks for the prices of the region they left, so
// it is cancelled instead of joined.
func RestartPriceCheck(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, userID string) error {
	if err := cancelActive(ctx, lc, db.NewSelect().Table("jobs").
		Where("job_type = ?", models.JobTypePriceCheck).Where("user_id = ?", userID).Where("source = ?", models.JobSourceManual)); err != nil {
		return err
	}
	_, err := StartPriceCheck(ctx, db, lc, userID, models.JobSourceManual)
	return err
}

// SwitchPriceTracking switches price tracking on or off for the server. Off,
// it cancels every Price check and Track all under way: one can wait on its
// Sellers' rate limits for hours.
func SwitchPriceTracking(ctx context.Context, db *bun.DB, lc *joblifecycle.Module, on bool) error {
	if err := pricetracking.SetEnabled(ctx, db, on); err != nil || on {
		return err
	}
	return cancelActive(ctx, lc, db.NewSelect().Table("jobs").Where("job_type IN (?)", bun.List(priceJobTypes)))
}

// priceJobTypes are the kinds of price tracking's Jobs.
var priceJobTypes = []string{models.JobTypePriceCheck, models.JobTypeTrackAllPrices}

// NeedsPriceTracking reports whether a Job of jobType may only run while price
// tracking is switched on.
func NeedsPriceTracking(jobType string) bool { return slices.Contains(priceJobTypes, jobType) }

// cancelActive cancels the active ones among jobs.
func cancelActive(ctx context.Context, lc *joblifecycle.Module, jobs *bun.SelectQuery) error {
	var active []string
	if err := jobs.Column("id").Where("status IN (?, ?)", models.JobStatusPending, models.JobStatusProcessing).Scan(ctx, &active); err != nil {
		return fmt.Errorf("load active price tracking jobs: %w", err)
	}
	for _, id := range active {
		if err := lc.Cancel(ctx, id); err != nil && !joblifecycle.IsRefusal(err) {
			return fmt.Errorf("cancel price tracking job: %w", err)
		}
	}
	return nil
}

// sellerDisplayName is the name a user knows a Seller by: its Storefront's.
func sellerDisplayName(ctx context.Context, db bun.IDB, name string) (string, error) {
	display, err := storefrontDisplayName(ctx, db, name)
	if display == "" {
		display = name
	}
	return display, err
}

// QueuePriceCheck is the River queue of the Price check's items. They wait on
// their Seller's rate limit, for GOG up to hours, so they have workers of
// their own.
const QueuePriceCheck = "price_check"

const (
	// priceCheckAttempts give a Seller about six minutes to answer again.
	priceCheckAttempts = 5
	// quietPriceCheckAttempts: the user is waiting for the result.
	quietPriceCheckAttempts = 2
)

// PriceCheckItemArgs checks the user's prices at one Seller.
type PriceCheckItemArgs struct {
	JobItemID string `json:"job_item_id"`
	Quiet     bool   `json:"quiet,omitempty"`
}

func (PriceCheckItemArgs) Kind() string { return "price_check_item" }

func (a PriceCheckItemArgs) InsertOpts() river.InsertOpts {
	if a.Quiet {
		return river.InsertOpts{MaxAttempts: quietPriceCheckAttempts, Priority: 1, Queue: QueuePriceCheck}
	}
	return river.InsertOpts{MaxAttempts: priceCheckAttempts, Priority: 3, Queue: QueuePriceCheck}
}

type PriceCheckItemWorker struct {
	river.WorkerDefaults[PriceCheckItemArgs]
	DB     *bun.DB
	LC     *joblifecycle.Module
	Prices *pricetracking.Module
}

// Timeout leaves time to wait for a Seller's hourly rate limit.
func (w *PriceCheckItemWorker) Timeout(*river.Job[PriceCheckItemArgs]) time.Duration {
	return 2 * time.Hour
}

// Work checks the prices at the item's Seller (its item_key). The prices are
// stored apart from the item's transition: a check that runs twice finds
// nothing more to tell.
func (w *PriceCheckItemWorker) Work(ctx context.Context, job *river.Job[PriceCheckItemArgs]) error {
	ctx, item, done, err := loadOwnedItem(ctx, w.DB, w.LC, job.Args.JobItemID, job.ID)
	if done || err != nil {
		return err
	}
	err = w.Prices.Check(ctx, item.UserID, item.ItemKey, job.Args.Quiet)
	if err == nil {
		return exitOrRetry(ctx, w.LC.EndItem(ctx, item.ID, job.ID, joblifecycle.ItemResult{Status: models.JobItemStatusCompleted}))
	}
	if ctx.Err() != nil || !lastAttempt(job.JobRow) {
		return exitOrRetry(ctx, fmt.Errorf("check prices at %s: %w", item.ItemKey, err))
	}
	reason := jobfailure.Raw(err.Error())
	if errors.Is(err, pricetracking.ErrNoAnswer) {
		reason = jobfailure.SellerDidNotAnswer(item.SourceTitle, err)
	}
	return failItem(ctx, w.LC, item.ID, job.ID, reason)
}

// priceCheckEffects records which Sellers answered and sends what the user is
// to be told, unless they are looking at it. What is taken from
// internal/pricetracking is sent in the same transaction, so the events need
// no dedup key; one per Job would drop what a Retry of the Job finds.
func priceCheckEffects(ctx context.Context, db *bun.DB, e joblifecycle.Effect) error {
	var items []models.JobItem
	if err := db.NewSelect().Model(&items).Where("job_id = ?", e.Job.ID).Order("item_key").Scan(ctx); err != nil {
		return fmt.Errorf("load price check items: %w", err)
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var events []wishlistEvent
		for _, it := range items {
			answered := it.Status == models.JobItemStatusCompleted
			if !answered && (it.ErrorCode == nil || *it.ErrorCode != jobfailure.SellerNoAnswer.ID()) {
				continue // failed for another reason, which says nothing about the Seller
			}
			news, err := pricetracking.RecordAnswer(ctx, tx, e.Job.UserID, it.ItemKey, answered)
			if err != nil {
				return err
			}
			if news {
				events = append(events, wishlistEvent{notify.TypeWishlistSellerStatus,
					notify.WishlistSellerStatusPayload{Seller: it.SourceTitle, Answering: answered, JobID: e.Job.ID}})
			}
		}
		if priceCheckQuiet(e.Job) {
			return nil
		}
		notices, err := pricetracking.TakeNotices(ctx, tx, e.Job.UserID)
		if err != nil {
			return err
		}
		listed, err := noticeEvents(ctx, tx, e.Job, notices)
		if err != nil {
			return err
		}
		return emitWishlistEvents(ctx, tx, e.Job, append(events, listed...))
	})
}

// emitWishlistEvents sends the Job's user the events.
func emitWishlistEvents(ctx context.Context, tx bun.Tx, job *models.Job, events []wishlistEvent) error {
	for _, ev := range events {
		if err := notify.EmitTx(ctx, tx, notify.EmitParams{
			Type: ev.eventType, Scope: notify.ScopeUser, ActorUserID: job.UserID, Payload: ev.payload,
		}); err != nil {
			return fmt.Errorf("emit %s: %w", ev.eventType, err)
		}
	}
	return nil
}

type wishlistEvent struct {
	eventType string
	payload   any
}

// noticeEvents returns one event for each kind there are notices of.
func noticeEvents(ctx context.Context, tx bun.Tx, job *models.Job, notices []pricetracking.Notice) ([]wishlistEvent, error) {
	byKind := map[pricetracking.NoticeKind][]notify.WishlistListing{}
	names := map[string]string{}
	for _, n := range notices {
		if _, ok := names[n.Seller]; !ok {
			name, err := sellerDisplayName(ctx, tx, n.Seller)
			if err != nil {
				return nil, err
			}
			names[n.Seller] = name
		}
		l := notify.WishlistListing{Game: n.GameTitle, Edition: n.Edition, Seller: names[n.Seller], URL: n.Listing.URL}
		if n.Kind == pricetracking.NoticeOnTarget {
			l.Free = n.Listing.State == enum.ListingFree
			l.Discount = n.Listing.Discount
			if p := n.Listing.Price; p != nil {
				l.Price, l.Currency = &p.Current, p.Currency
			}
		}
		byKind[n.Kind] = append(byKind[n.Kind], l)
	}
	var out []wishlistEvent
	if l := byKind[pricetracking.NoticeOnTarget]; len(l) > 0 {
		out = append(out, wishlistEvent{notify.TypeWishlistTargetMet, notify.WishlistTargetMetPayload{Listings: l, JobID: job.ID}})
	}
	if l := byKind[pricetracking.NoticeGone]; len(l) > 0 {
		out = append(out, wishlistEvent{notify.TypeWishlistListingGone, notify.WishlistListingGonePayload{Listings: l, JobID: job.ID}})
	}
	return out, nil
}
