package externalgame

import (
	"context"
	"slices"
	"testing"

	"github.com/drzero42/nexorious/internal/externalgame/egtest"
)

// A game IGDB lists only on a headset or regional variant belongs to the
// Platform that covers it, so the search has to ask for those IDs too.
func TestIGDBPlatformIDs_ReturnsEveryIDAPlatformCovers(t *testing.T) {
	truncateAllTables(t)
	egID := egtest.Insert(t, testDB, egtest.Game{
		UserID: seedUser(t), Storefront: "playstation-store", Title: "Test Game",
		Platforms: []string{"playstation-4", "playstation-5"},
	})

	ids, err := IGDBPlatformIDs(context.Background(), testDB, egID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids, []int{48, 165, 167, 390}) {
		t.Fatalf("got %v, want [48 165 167 390]", ids)
	}
}

func TestIGDBPlatformIDs_ReturnsIDsForOwnedPlatforms(t *testing.T) {
	truncateAllTables(t)
	egID := egtest.Insert(t, testDB, egtest.Game{
		UserID: seedUser(t), Title: "Test Game",
		Platforms: []string{"mac", "pc-linux"}, // IGDB IDs 14 and 3
	})

	ids, err := IGDBPlatformIDs(context.Background(), testDB, egID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids, []int{3, 14}) {
		t.Fatalf("got %v, want [3 14]", ids)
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
	// Insert a synthetic platform with no IGDB ID, attach the game to it.
	if _, err := testDB.NewRaw(
		`INSERT INTO platforms (name, display_name, platform_group, igdb_platform_id, default_storefront) VALUES ('test-null-platform', 'Test Null', 'other_consoles', NULL, 'physical') ON CONFLICT DO NOTHING`,
	).Exec(context.Background()); err != nil {
		t.Fatalf("insert null-id platform: %v", err)
	}
	egtest.InsertPlatform(t, testDB, egID, "test-null-platform", 0)
	egtest.InsertPlatform(t, testDB, egID, "playstation-2", 0) // IGDB ID 8

	ids, err := IGDBPlatformIDs(context.Background(), testDB, egID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids, []int{8}) {
		t.Fatalf("got %v, want [8] only (platform without an ID skipped)", ids)
	}
}
