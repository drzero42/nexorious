package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

func TestHandleAdminReset(t *testing.T) {
	truncateAllTables(t)
	cfg := testCfg()
	e := newTestEcho(t, testDB, cfg)

	// Seed admin and two regular users.
	adminID, adminTok := loginNewUser(t, e, "reset", true)
	user1ID, _ := loginNewUser(t, e, "reset-u1", false)
	user2ID, _ := loginNewUser(t, e, "reset-u2", false)

	// Seed games (catalog — must survive reset).
	g1 := insertTestGame(t, testDB, "Catalog Game 1")
	g2 := insertTestGame(t, testDB, "Catalog Game 2")

	// Seed user games for all three users.
	insertTestUserGame(t, testDB, "ug-r-admin", adminID, int(g1))
	insertTestUserGame(t, testDB, "ug-r-u1", user1ID, int(g1))
	insertTestUserGame(t, testDB, "ug-r-u2", user2ID, int(g2))

	// Seed jobs + job items + river jobs.
	insertJob(t, testDB, "job-r-admin", adminID, "sync", "steam", "processing")
	insertJobItem(t, testDB, "ji-r-admin", "job-r-admin", adminID, "k1", "t1", "pending")
	riverID := insertRiverJob(t, testDB, "igdb_match", "available", "ji-r-admin")

	insertJob(t, testDB, "job-r-u1", user1ID, "import", "csv", "completed")

	// Seed sync configs.
	for _, row := range []struct{ id, uid string }{
		{"sc-r-admin", adminID},
		{"sc-r-u1", user1ID},
	} {
		if _, err := testDB.ExecContext(context.Background(),
			`INSERT INTO user_sync_configs (id, user_id, storefront) VALUES (?, ?, 'steam')`,
			row.id, row.uid,
		); err != nil {
			t.Fatalf("seed sync_config: %v", err)
		}
	}

	// Seed tags.
	insertTag(t, testDB, "tag-r-admin", adminID, "Admin Tag", nil)
	insertTag(t, testDB, "tag-r-u1", user1ID, "User1 Tag", nil)

	// Seed external games + a platform row (cascades from external_games).
	// Admin's rows must be cleared even though the admin account is preserved.
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-r-admin", UserID: adminID, Storefront: "steam", ExternalID: "730", Title: "CS2"})
	egtest.Insert(t, testDB, egtest.Game{ID: "eg-r-u1", UserID: user1ID, Storefront: "steam", ExternalID: "440", Title: "TF2"})
	egtest.InsertPlatform(t, testDB, "eg-r-admin", "pc-windows", 0)

	// Seed a change row (cascades from jobs).
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO changes (id, job_id, user_id, title, change_type, created_at)
		 VALUES ('sc-chg-r', 'job-r-admin', ?, 'CS2', 'added', now())`,
		adminID,
	); err != nil {
		t.Fatalf("seed changes: %v", err)
	}

	// Seed the admin's Epic metadata cache: the admin account survives, so
	// its rows must be cleared explicitly.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO epic_metadata_cache (user_id, file_name, content) VALUES (?, 'a.json', '{}')`, adminID,
	); err != nil {
		t.Fatalf("seed epic metadata cache: %v", err)
	}

	// Seed the admin's Owned extras: the admin account survives, so its rows
	// must be cleared explicitly.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO owned_extras (user_id, storefront, external_id, title, platforms, ownership_status, parent_external_id, parent_title)
		 VALUES (?, 'playstation-store', 'EP-X', 'X', '{playstation-5}', 'owned', 'PPSA00001_00', 'P')`, adminID,
	); err != nil {
		t.Fatalf("seed owned extras: %v", err)
	}

	// Seed an admin pool with a filter and a member: a reset deletes every
	// pool, the admin's too, not only its memberships.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO pools (id, user_id, name, position, filter) VALUES ('pool-r-admin', ?, 'Admin Pool', 0, '{"status":["backlog"]}')`,
		adminID,
	); err != nil {
		t.Fatalf("seed pool: %v", err)
	}
	insertPoolGame(t, testDB, "pool-r-admin", "ug-r-admin", nil)

	// Seed the admin's notification channel and subscription: account
	// configuration, which a reset keeps.
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO notification_channels (id, user_id, name, encrypted_url) VALUES ('nc-r-admin', ?, 'Admin Channel', 'x')`,
		adminID,
	); err != nil {
		t.Fatalf("seed notification channel: %v", err)
	}
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO notification_subscriptions (user_id, event_type) VALUES (?, 'sync_recovered') ON CONFLICT DO NOTHING`,
		adminID,
	); err != nil {
		t.Fatalf("seed notification subscription: %v", err)
	}

	t.Run("admin can reset", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/auth/admin/reset", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
		}
		var resp map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		// 3 user_games were seeded (admin + user1 + user2).
		if resp["deleted"] != float64(3) {
			t.Errorf("deleted = %v, want 3", resp["deleted"])
		}
	})

	t.Run("non-admin users are deleted", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM users WHERE NOT is_admin`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("non-admin user count = %d, want 0", count)
		}
	})

	t.Run("admin account is preserved", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM users WHERE id = ?`, adminID).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 1 {
			t.Errorf("admin count = %d, want 1", count)
		}
	})

	t.Run("all user_games are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_games`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("user_games count = %d, want 0", count)
		}
	})

	t.Run("all jobs are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM jobs`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("jobs count = %d, want 0", count)
		}
	})

	t.Run("all job_items are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM job_items`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("job_items count = %d, want 0", count)
		}
	})

	t.Run("all sync configs are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM user_sync_configs`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("sync_configs count = %d, want 0", count)
		}
	})

	t.Run("all tags are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM tags`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("tags count = %d, want 0", count)
		}
	})

	t.Run("all pools are cleared, the admin's too", func(t *testing.T) {
		var pools, members int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM pools`).
			Scan(context.Background(), &pools); err != nil {
			t.Fatalf("count pools: %v", err)
		}
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM pool_games`).
			Scan(context.Background(), &members); err != nil {
			t.Fatalf("count pool_games: %v", err)
		}
		if pools != 0 || members != 0 {
			t.Errorf("pools = %d, pool_games = %d, want 0 and 0", pools, members)
		}
	})

	t.Run("admin notification channel and subscription are preserved", func(t *testing.T) {
		var channels, subs int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM notification_channels WHERE id = 'nc-r-admin'`).
			Scan(context.Background(), &channels); err != nil {
			t.Fatalf("count channels: %v", err)
		}
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM notification_subscriptions WHERE user_id = ? AND event_type = 'sync_recovered'`, adminID).
			Scan(context.Background(), &subs); err != nil {
			t.Fatalf("count subscriptions: %v", err)
		}
		if channels != 1 || subs != 1 {
			t.Errorf("channels = %d, subscriptions = %d, want 1 and 1", channels, subs)
		}
	})

	t.Run("all external_games are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM external_games`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("external_games count = %d, want 0 (admin rows must be cleared explicitly)", count)
		}
	})

	t.Run("all Owned extras are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM owned_extras`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("owned_extras count = %d, want 0 (admin rows must be cleared explicitly)", count)
		}
	})

	t.Run("all Epic metadata caches are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM epic_metadata_cache`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("epic_metadata_cache count = %d, want 0 (admin rows must be cleared explicitly)", count)
		}
	})

	t.Run("all external_game_platforms are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM external_game_platforms`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("external_game_platforms count = %d, want 0", count)
		}
	})

	t.Run("all changes are cleared", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM changes`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 0 {
			t.Errorf("changes count = %d, want 0", count)
		}
	})

	t.Run("active river job is cancelled", func(t *testing.T) {
		var state string
		if err := testDB.NewRaw(`SELECT state FROM river_job WHERE id = ?`, riverID).
			Scan(context.Background(), &state); err != nil {
			t.Fatalf("river state: %v", err)
		}
		if state != "cancelled" {
			t.Errorf("river state = %q, want cancelled", state)
		}
	})

	t.Run("catalog games are preserved", func(t *testing.T) {
		var count int
		if err := testDB.NewRaw(`SELECT COUNT(*) FROM games`).
			Scan(context.Background(), &count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count != 2 {
			t.Errorf("games count = %d, want 2", count)
		}
	})

	t.Run("idempotent on empty state", func(t *testing.T) {
		rec := sessionRequest(t, e, http.MethodPost, "/api/auth/admin/reset", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body)
		}
		var resp map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp["deleted"] != float64(0) {
			t.Errorf("deleted = %v, want 0", resp["deleted"])
		}
	})

	t.Run("non-admin gets 403", func(t *testing.T) {
		truncateAllTables(t)
		e2 := newTestEcho(t, testDB, cfg)
		_, regTok := loginNewUser(t, e2, "reset-403", false)

		rec := sessionRequest(t, e2, http.MethodPost, "/api/auth/admin/reset", regTok, nil)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rec.Code)
		}
	})
}
