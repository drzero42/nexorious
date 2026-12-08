package notify

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	db, err := testdb.Open(context.Background(), testdb.WithRiver())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	testDB = db.DB
	return m.Run()
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	_, err := testDB.NewRaw(`TRUNCATE TABLE
		users, user_sessions, games, external_games, platforms, storefronts,
		platform_storefronts, tags, user_games, user_game_tags, user_game_platforms,
		jobs, job_items, river_job, backup_config, user_sync_configs, rate_limiter_tokens,
		events, notification_channels, notification_subscriptions
		RESTART IDENTITY CASCADE`).Exec(ctx)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}
