package joblifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/uptrace/bun"
)

func jobExists(t *testing.T, id string) bool {
	t.Helper()
	n, err := testDB.NewSelect().Table("jobs").Where("id = ?", id).Count(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestDeleteForUserCancelsTheUsersRiverJobsOnly(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	user, other := insertUser(t), insertUser(t)

	// A Job whose dispatch has not started, and one with queued items.
	nj := newJob(user)
	nj.Source = "other-src"
	c, err := m.CreateWithDispatch(ctx, nj)
	if err != nil || !c.Created {
		t.Fatalf("CreateWithDispatch: %+v, %v", c, err)
	}
	dispatch := *loadJob(t, c.JobID).RiverJobID
	withItems, its := mustCreateWithItems(t, m, user, 2)
	otherJob, otherItems := mustCreateWithItems(t, m, other, 1)

	if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return m.DeleteForUser(ctx, tx, user)
	}); err != nil {
		t.Fatalf("DeleteForUser: %v", err)
	}

	if jobExists(t, c.JobID) || jobExists(t, withItems) {
		t.Error("the user's Jobs were not deleted")
	}
	if s := riverState(t, dispatch); s != riverCancelled {
		t.Errorf("dispatch river job = %s, want cancelled", s)
	}
	for _, it := range its {
		if s := riverState(t, *it.RiverJobID); s != riverCancelled {
			t.Errorf("item river job = %s, want cancelled", s)
		}
	}
	if !jobExists(t, otherJob) {
		t.Error("another user's Job was deleted")
	}
	if s := riverState(t, *otherItems[0].RiverJobID); s != riverAvailable {
		t.Errorf("another user's item river job = %s, want available", s)
	}
}

type notifyArgs struct{}

func (notifyArgs) Kind() string { return "notify" }

func TestDeleteAllLeavesRiverJobsOfNoJobAlone(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	a, b := insertUser(t), insertUser(t)
	_, aItems := mustCreateWithItems(t, m, a, 1)
	_, bItems := mustCreateWithItems(t, m, b, 1)
	notify, err := testRC.Insert(ctx, notifyArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return m.DeleteAll(ctx, tx)
	}); err != nil {
		t.Fatalf("DeleteAll: %v", err)
	}

	if n, err := testDB.NewSelect().Table("jobs").Count(ctx); err != nil || n != 0 {
		t.Errorf("jobs left = %d, %v; want 0", n, err)
	}
	for _, it := range []int64{*aItems[0].RiverJobID, *bItems[0].RiverJobID} {
		if s := riverState(t, it); s != riverCancelled {
			t.Errorf("item river job = %s, want cancelled", s)
		}
	}
	if s := riverState(t, notify.Job.ID); s != riverAvailable {
		t.Errorf("notify river job = %s, want available", s)
	}
}

func TestDeleteRefusesAnActiveJobAndDeletesAnEndedOne(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	user, other := insertUser(t), insertUser(t)
	jobID, _ := mustCreateWithItems(t, m, user, 1)

	if err := m.Delete(ctx, jobID, user); !errors.Is(err, ErrJobActive) {
		t.Fatalf("Delete of an active Job = %v, want ErrJobActive", err)
	}
	if !jobExists(t, jobID) {
		t.Fatal("the active Job was deleted")
	}

	if err := m.Cancel(ctx, jobID); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(ctx, jobID, other); !errors.Is(err, ErrGone) {
		t.Fatalf("Delete of another user's Job = %v, want ErrGone", err)
	}
	if err := m.Delete(ctx, jobID, user); err != nil {
		t.Fatalf("Delete of an ended Job: %v", err)
	}
	if jobExists(t, jobID) {
		t.Error("the ended Job was not deleted")
	}
	if err := m.Delete(ctx, jobID, user); !errors.Is(err, ErrGone) {
		t.Errorf("Delete of a deleted Job = %v, want ErrGone", err)
	}
}

func TestDeleteEndedBeforeDeletesOnlyEndedJobsCompletedBeforeTheCutoff(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	user := insertUser(t)
	cutoff := time.Now().Add(-30 * 24 * time.Hour)

	newJobWithSource := func(src string) string {
		nj := newJob(user)
		nj.Source = src
		c, err := m.CreateWithItems(ctx, nj, items(user, 1), nil)
		if err != nil || !c.Created {
			t.Fatalf("CreateWithItems: %+v, %v", c, err)
		}
		return c.JobID
	}
	setCompletedAt := func(id string, at time.Time) {
		if _, err := testDB.NewRaw(`UPDATE jobs SET completed_at = ? WHERE id = ?`, at, id).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	old := newJobWithSource("old")
	recent := newJobWithSource("recent")
	active := newJobWithSource("active")
	for _, id := range []string{old, recent} {
		if err := m.Cancel(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	setCompletedAt(old, cutoff.Add(-time.Hour))
	setCompletedAt(recent, cutoff.Add(time.Hour))
	// An active Job is kept even with an old completed_at.
	setCompletedAt(active, cutoff.Add(-time.Hour))

	n, err := m.DeleteEndedBefore(ctx, cutoff)
	if err != nil {
		t.Fatalf("DeleteEndedBefore: %v", err)
	}
	if n != 1 || jobExists(t, old) {
		t.Errorf("deleted %d, old Job exists=%v; want the old ended Job only", n, jobExists(t, old))
	}
	if !jobExists(t, recent) || !jobExists(t, active) {
		t.Error("a recent or active Job was deleted")
	}
}

func TestDeleteForUserRollsBackWithTheCallersTransaction(t *testing.T) {
	m, _ := newTestModule(t)
	ctx := context.Background()
	user := insertUser(t)
	jobID, its := mustCreateWithItems(t, m, user, 1)

	boom := errors.New("boom")
	err := testDB.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := m.DeleteForUser(ctx, tx, user); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RunInTx = %v, want boom", err)
	}
	if !jobExists(t, jobID) {
		t.Error("the Job delete was not rolled back")
	}
	if s := riverState(t, *its[0].RiverJobID); s != riverAvailable {
		t.Errorf("item river job = %s after rollback, want available", s)
	}
}
