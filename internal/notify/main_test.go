package notify

import (
	"context"
	"testing"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/testdb"
)

var testDB *bun.DB

func TestMain(m *testing.M) {
	testdb.Main(m, func(db *testdb.DB) error {
		testDB = db.DB
		return nil
	}, testdb.WithRiver())
}

func truncateAllTables(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	err := testdb.Empty(ctx, testDB,
		"users", "user_sessions", "games", "external_games", "platforms",
		"storefronts", "platform_storefronts", "tags", "user_games",
		"user_game_tags", "user_game_platforms", "jobs", "job_items",
		"river_job", "backup_config", "user_sync_configs",
		"rate_limiter_tokens", "events", "notification_channels",
		"notification_subscriptions", "push_channels", "vapid_keys",
	)
	if err != nil {
		t.Fatalf("empty tables: %v", err)
	}
}
