package externalgame

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

func TestIGDBPlatformIDs_ReturnsIDsForOwnedPlatforms(t *testing.T) {
	truncateAllTables(t)
	egID := egtest.Insert(t, testDB, egtest.Game{
		UserID: seedUser(t), Title: "Test Game",
		Platforms: []string{"pc-windows", "pc-linux"}, // igdb_platform_id 6 and 3
	})

	ids, err := IGDBPlatformIDs(context.Background(), testDB, egID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids, []int{3, 6}) {
		t.Fatalf("got %v, want [3 6]", ids)
	}
}

func TestIGDBPlatformIDs_MissingGameReturnsEmpty(t *testing.T) {
	truncateAllTables(t)

	ids, err := IGDBPlatformIDs(context.Background(), testDB, "does-not-exist")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("got %v, want empty", ids)
	}
}

func TestIGDBPlatformIDs_NullIDsAreSkipped(t *testing.T) {
	truncateAllTables(t)
	egID := egtest.Insert(t, testDB, egtest.Game{UserID: seedUser(t), Storefront: "physical", Title: "Old Game"})
	// Insert a synthetic platform with NULL igdb_platform_id, attach the game to it.
	if _, err := testDB.NewRaw(
		`INSERT INTO platforms (name, display_name, igdb_platform_id, default_storefront) VALUES ('test-null-platform', 'Test Null', NULL, 'physical') ON CONFLICT DO NOTHING`,
	).Exec(context.Background()); err != nil {
		t.Fatalf("insert null-id platform: %v", err)
	}
	egtest.InsertPlatform(t, testDB, egID, "test-null-platform", 0)
	egtest.InsertPlatform(t, testDB, egID, "playstation-2", 0) // igdb_platform_id = 8

	ids, err := IGDBPlatformIDs(context.Background(), testDB, egID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids, []int{8}) {
		t.Fatalf("got %v, want [8] only (NULL id skipped)", ids)
	}
}
