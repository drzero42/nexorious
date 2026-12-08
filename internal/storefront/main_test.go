package storefront

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/db/models"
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
	// CASCADE from users clears user_sync_configs.
	if _, err := testDB.ExecContext(context.Background(), `TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func seedUser(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	now := time.Now().UTC()
	if _, err := testDB.NewRaw(
		`INSERT INTO users (id, username, password_hash, is_admin, created_at, updated_at)
		 VALUES (?, ?, 'x', false, ?, ?)`,
		id, "u_"+id[:8], now, now).Exec(context.Background()); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return id
}

func testEncrypter(t *testing.T) *crypto.Encrypter {
	t.Helper()
	enc, err := crypto.NewEncrypter(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

func seedStoredSignIn(t *testing.T, userID, storefront, ciphertext string) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(),
		`INSERT INTO user_sync_configs (id, user_id, storefront, frequency, storefront_credentials) VALUES (gen_random_uuid(), ?, ?, 'daily', ?)`,
		userID, storefront, ciphertext,
	); err != nil {
		t.Fatalf("seed config: %v", err)
	}
}

func storedSignIn(t *testing.T, userID, storefront string) string {
	t.Helper()
	var ct string
	if err := testDB.NewRaw(`SELECT storefront_credentials FROM user_sync_configs WHERE user_id = ? AND storefront = ?`, userID, storefront).
		Scan(context.Background(), &ct); err != nil {
		t.Fatalf("read config: %v", err)
	}
	return ct
}

// syncConfig reads the user's Connection row as the sync worker loads it.
func syncConfig(t *testing.T, userID, storefront string) models.UserSyncConfig {
	t.Helper()
	var cfg models.UserSyncConfig
	if err := testDB.NewSelect().Model(&cfg).Where("user_id = ? AND storefront = ?", userID, storefront).
		Scan(context.Background()); err != nil {
		t.Fatalf("load config: %v", err)
	}
	return cfg
}
