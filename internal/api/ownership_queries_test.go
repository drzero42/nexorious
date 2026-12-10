package api_test

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
)

// The delete names the owner: run for another user, it removes nothing.
func TestDeleteJob_QueryNamesTheOwner(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoWithPool(t, testDB)
	owner, _ := setupTagUser(t, testDB, e, "jobs-del-owner")
	other, _ := setupTagUser(t, testDB, e, "jobs-del-other")
	insertJob(t, testDB, "job-owned", owner, "import", "steam", "completed")
	ctx := context.Background()

	jobCount := func() int {
		t.Helper()
		var n int
		if err := testDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE id = 'job-owned'`).Scan(&n); err != nil {
			t.Fatalf("count jobs: %v", err)
		}
		return n
	}

	if err := api.DeleteJobForTest(ctx, testDB, "job-owned", other); err != nil {
		t.Fatalf("delete as another user: %v", err)
	}
	if n := jobCount(); n != 1 {
		t.Fatalf("another user's delete removed the job (count=%d)", n)
	}
	if err := api.DeleteJobForTest(ctx, testDB, "job-owned", owner); err != nil {
		t.Fatalf("delete as owner: %v", err)
	}
	if n := jobCount(); n != 0 {
		t.Fatalf("owner's delete left the job (count=%d)", n)
	}
}

// The member query names the pool's owner: run for another user, it returns nothing.
func TestPoolMembers_QueryNamesTheOwner(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoWithPool(t, testDB)
	owner, _ := setupTagUser(t, testDB, e, "pool-mem-owner")
	other, _ := setupTagUser(t, testDB, e, "pool-mem-other")
	insertPool(t, testDB, "pool-owned", owner, "Backlog", 0)
	ctx := context.Background()
	insertGame(t, testDB, 730, "CS2")
	insertUserGame(t, testDB, "ug-owned", owner, 730)
	insertPoolGame(t, testDB, "pool-owned", "ug-owned", nil)

	got, err := api.PoolMemberIDsForTest(ctx, testDB, "pool-owned", other)
	if err != nil {
		t.Fatalf("members as another user: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("another user got the pool's members: %v", got)
	}
	got, err = api.PoolMemberIDsForTest(ctx, testDB, "pool-owned", owner)
	if err != nil {
		t.Fatalf("members as owner: %v", err)
	}
	if !slices.Equal(got, []string{"ug-owned"}) {
		t.Errorf("owner's members = %v, want [ug-owned]", got)
	}
}
