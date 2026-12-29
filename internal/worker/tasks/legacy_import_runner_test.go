package tasks_test

import (
	"context"
	"testing"

	"github.com/riverqueue/river"

	"github.com/drzero42/nexorious/internal/config"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/pricetracking"
	"github.com/drzero42/nexorious/internal/pricetracking/seller"
	"github.com/drzero42/nexorious/internal/ratelimit"
	"github.com/drzero42/nexorious/internal/services/igdb"
	"github.com/drzero42/nexorious/internal/worker/tasks"
)

// workImportItem works an import item, as an upload creates it, through
// match and finalize.
func workImportItem(t *testing.T, lc *joblifecycle.Module, id string) error {
	t.Helper()
	return newLegacyImportRunner(t, lc).finish(context.Background(), id)
}

// legacyImportRunner works an import_item job queued before the upgrade to
// its end: the adapter hands it to match, and match to finalize, each run as
// River would.
type legacyImportRunner struct {
	t        *testing.T
	adapter  *tasks.ImportItemWorker
	match    *tasks.ImportMatchWorker
	finalize *tasks.ImportFinalizeWorker
}

func newLegacyImportRunner(t *testing.T, lc *joblifecycle.Module) *legacyImportRunner {
	t.Helper()
	client := igdb.NewClient(&config.Config{}, ratelimit.NewLocal(100, 100))
	return &legacyImportRunner{
		t:        t,
		adapter:  &tasks.ImportItemWorker{DB: testDB, LC: lc},
		match:    &tasks.ImportMatchWorker{DB: testDB, LC: lc, IGDBClient: client},
		finalize: &tasks.ImportFinalizeWorker{DB: testDB, LC: lc, IGDBClient: client, Prices: restorePrices()},
	}
}

// restorePrices is price tracking for an import to restore into, on Steam and
// GOG. Asking IGDB or a Seller for anything panics.
func restorePrices() *pricetracking.Module {
	return pricetracking.New(testDB, nil, []seller.Seller{
		unaskedSeller{Seller: &shelfSeller{name: "steam", source: 1}}, unaskedSeller{Seller: &shelfSeller{name: "gog", source: 5}},
	}, func(string, float64, int) ratelimit.Limiter { return ratelimit.NewLocal(1000, 1000) })
}

type unaskedSeller struct{ seller.Seller }

func (unaskedSeller) Search(context.Context, *seller.Client, string, string) ([]seller.Product, error) {
	panic("an import searched a Seller")
}

func (unaskedSeller) Prices(context.Context, *seller.Client, []string, string) ([]seller.Product, error) {
	panic("an import asked a Seller for prices")
}

func (r *legacyImportRunner) Work(ctx context.Context, job *river.Job[tasks.ImportItemArgs]) error {
	r.t.Helper()
	if err := r.adapter.Work(ctx, job); err != nil {
		return err
	}
	return r.finish(ctx, job.Args.JobItemID)
}

// finish works a pending import item through match and finalize.
func (r *legacyImportRunner) finish(ctx context.Context, id string) error {
	r.t.Helper()
	if !r.pending(ctx, id) {
		return nil
	}
	if err := r.match.Work(ctx, ownedJob(r.t, id, tasks.ImportMatchArgs{JobItemID: id})); err != nil {
		return err
	}
	if !r.pending(ctx, id) {
		return nil
	}
	return r.finalize.Work(ctx, ownedJob(r.t, id, tasks.ImportFinalizeArgs{JobItemID: id}))
}

// pending reports whether the item exists and still waits on a stage.
func (r *legacyImportRunner) pending(ctx context.Context, id string) bool {
	r.t.Helper()
	var it models.JobItem
	if err := testDB.NewSelect().Model(&it).Where("id = ?", id).Scan(ctx); err != nil {
		return false
	}
	return it.Status == models.JobItemStatusPending
}
