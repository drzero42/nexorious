//go:build crossversion

package backup_test

// Run by CI's "Backup across PostgreSQL versions" job:
//
//	go test -tags crossversion -run TestCrossVersion ./internal/backup

import (
	"context"
	"testing"

	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/testdb"
)

// A backup restores into any PostgreSQL version Nexorious runs on, whichever it
// was taken on: from the oldest into the newest, and back.
func TestCrossVersion(t *testing.T) {
	ctx := context.Background()
	ctr, err := testdb.StartOldest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := ctr.Close(); err != nil {
			t.Error(err)
		}
	})
	oldest := testdb.Connect(ctr.DSN)
	t.Cleanup(func() { _ = oldest.Close() })
	v, err := nexdb.ReadServerVersion(ctx, oldest)
	if err != nil {
		t.Fatal(err)
	}
	if v.Major() != nexdb.MinServerVersion.Major() {
		t.Fatalf("testdb's oldest image runs PostgreSQL %s, but the oldest version Nexorious runs on is %d", v, nexdb.MinServerVersion.Major())
	}

	t.Run("oldest into newest", func(t *testing.T) { roundTrip(t, oldest, ctr.DSN, testDB, testDSN) })
	t.Run("newest into oldest", func(t *testing.T) { roundTrip(t, testDB, testDSN, oldest, ctr.DSN) })
	t.Run("version 1 into oldest", func(t *testing.T) { restoreVersion1(t, oldest, ctr.DSN) })
}
