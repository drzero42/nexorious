package tasks

import (
	"context"

	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/joblifecycle"
)

// ImportItemArgs is the River job args type for "import_item", the kind a
// Nexorious export's items ran on before every Import ran through match and
// finalize. It is kept only so an import_item job queued before the upgrade
// is finished: remove it, its worker, its kind on the import Job kind and
// importer.ReadItem's older shapes one minor release after the release that
// added this adapter.
type ImportItemArgs struct {
	JobItemID string `json:"job_item_id"`
}

func (ImportItemArgs) Kind() string { return "import_item" }

// InsertOpts: several attempts, as for every lifecycle item kind.
func (ImportItemArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, Priority: 3}
}

// ImportItemWorker hands an import_item job queued before the upgrade to the
// match stage; internal/importer reads the item's older metadata. It goes
// with ImportItemArgs.
type ImportItemWorker struct {
	river.WorkerDefaults[ImportItemArgs]
	DB *bun.DB
	LC *joblifecycle.Module
}

func (w *ImportItemWorker) Work(ctx context.Context, job *river.Job[ImportItemArgs]) error {
	ctx, item, done, err := loadOwnedItem(ctx, w.DB, w.LC, job.Args.JobItemID, job.ID)
	if done || err != nil {
		return err
	}
	return exitOrRetry(ctx, w.LC.NextStage(ctx, item.ID, job.ID, joblifecycle.Stage{
		Args: ImportMatchArgs{JobItemID: item.ID},
	}))
}
