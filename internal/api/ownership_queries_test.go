package api_test

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/api"
)

// The member query names the pool's owner: run for another user, it returns nothing.
func TestPoolMembers_QueryNamesTheOwner(t *testing.T) {
	truncateAllTables(t)
	e := newTestEchoPool(t, testDB, testCfg())
	owner, _ := loginNewUser(t, e, "pool-mem-owner", false)
	other, _ := loginNewUser(t, e, "pool-mem-other", false)
	insertPool(t, testDB, "pool-owned", owner, "Backlog", 0)
	ctx := context.Background()
	insertTestGameWithID(t, testDB, 730, "CS2")
	insertTestUserGame(t, testDB, "ug-owned", owner, 730)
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
