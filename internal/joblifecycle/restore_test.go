package joblifecycle

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/jobfailure"
)

// After a restore every active Job is failed with its open items
// cancelled, with no owner left recorded and no ending effects queued;
// ended Jobs and their items are left alone, but for the file an export names.
func TestFailAllAfterRestore(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	user := insertUser(t)

	activeID, its := mustCreateWithItems(t, m, user, 3)
	if err := m.AwaitReview(ctx, its[1].ID, *its[1].RiverJobID, Review{}); err != nil {
		t.Fatal(err)
	}
	end(t, m, its[2], models.JobItemStatusCompleted)

	dispatched, err := m.CreateWithDispatch(ctx, NewJob{UserID: user, JobType: "fake", Source: "other"})
	if err != nil {
		t.Fatal(err)
	}
	doneID, done := mustCreateWithItems(t, m, insertUser(t), 1)
	end(t, m, done[0], models.JobItemStatusFailed)
	if _, err := testDB.NewRaw(`UPDATE jobs SET file_path = '/etc/passwd' WHERE id = ?`, doneID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	effectsBefore := countRiver(t, EffectsArgs{}.Kind())

	if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return FailAllAfterRestore(ctx, tx, jobfailure.InterruptedByRestore)
	}); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{activeID, dispatched.JobID} {
		j := loadJob(t, id)
		if j.Status != models.JobStatusFailed || j.CompletedAt == nil || j.RiverJobID != nil ||
			j.ErrorMessage == nil || *j.ErrorMessage != "interrupted by a restore" {
			t.Errorf("job %s = %+v, want failed with the restore message and no owner", id, j)
		}
		if j.ErrorCode == nil || *j.ErrorCode != jobfailure.InterruptedByRestore.Code.ID() {
			t.Errorf("job %s error code = %v, want %s", id, j.ErrorCode, jobfailure.InterruptedByRestore.Code.ID())
		}
	}
	want := []models.JobItemStatus{models.JobItemStatusCancelled, models.JobItemStatusCancelled, models.JobItemStatusCompleted}
	for i, it := range loadItems(t, activeID) {
		if it.Status != want[i] || it.ProcessedAt == nil || it.RiverJobID != nil {
			t.Errorf("item %d = %s (processed_at %v, owner %v), want %s, ended, no owner", i, it.Status, it.ProcessedAt, it.RiverJobID, want[i])
		}
	}
	j := loadJob(t, doneID)
	if j.Status != models.JobStatusCompleted {
		t.Errorf("ended job changed: %s", j.Status)
	}
	if j.FilePath != nil {
		t.Errorf("file_path after a restore = %q; a Backup holds no export files and its paths are not trusted", *j.FilePath)
	}
	if c := countRiver(t, EffectsArgs{}.Kind()); c != effectsBefore {
		t.Errorf("restore queued ending effects: %d, want %d", c, effectsBefore)
	}
}
