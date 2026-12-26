package api_test

import (
	"context"
	"testing"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/services/csvmap"
)

// TestPlatformsSeed_IGDBPlatformIDsPopulated verifies the baseline migration
// seeds platforms.igdb_platform_id for every known platform. This is the data
// half of the IGDB platform-filter feature (issue #615): the filter reads
// platform_igdb_ids, which is seeded from these values, and silently does
// nothing for a platform without one.
func TestPlatformsSeed_IGDBPlatformIDsPopulated(t *testing.T) {
	tests := []struct {
		name       string
		wantIGDBID int32
	}{
		{"pc-windows", 6},
		{"mac", 14},
		{"pc-linux", 3},
		{"playstation-5", 167},
		{"playstation-4", 48},
		{"playstation-3", 9},
		{"playstation-vita", 46},
		{"playstation-psp", 38},
		{"xbox-series", 169},
		{"xbox-one", 49},
		{"xbox-360", 12},
		{"nintendo-switch", 130},
		{"nintendo-wii", 5},
		{"ios", 39},
		{"android", 34},
		{"playstation-2", 8},
		{"playstation", 7},
		{"nintendo-wii-u", 41},
		{"nintendo-switch-2", 508},
	}

	// Register the m2m join model so that bun can resolve the Platform<->Storefront
	// relation when constructing the model query. Without this, bun panics when
	// the Platform struct's m2m tag is processed.
	testDB.RegisterModel((*models.PlatformStorefront)(nil))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p models.Platform
			if err := testDB.NewSelect().Model(&p).Where("\"platform\".name = ?", tt.name).Scan(context.Background()); err != nil {
				t.Fatalf("query platform %q: %v", tt.name, err)
			}
			if p.IgdbPlatformID == nil {
				t.Fatalf("platform %q has NULL igdb_platform_id; want %d", tt.name, tt.wantIGDBID)
			}
			if *p.IgdbPlatformID != tt.wantIGDBID {
				t.Fatalf("platform %q igdb_platform_id = %d; want %d", tt.name, *p.IgdbPlatformID, tt.wantIGDBID)
			}
		})
	}
}

// TestPlatformsSeed_MainIGDBIDIsCovered guards the two places a Platform's IGDB
// IDs are seeded: its main ID must also be among the ones it covers, or games on
// it match nothing.
func TestPlatformsSeed_MainIGDBIDIsCovered(t *testing.T) {
	var missing []string
	if err := testDB.NewRaw(
		`SELECT p.name FROM platforms p
		 WHERE p.igdb_platform_id IS NOT NULL
		   AND NOT EXISTS (SELECT 1 FROM platform_igdb_ids i
		                   WHERE i.platform = p.name AND i.igdb_platform_id = p.igdb_platform_id)`,
	).Scan(context.Background(), &missing); err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(missing) > 0 {
		t.Errorf("platforms whose main IGDB ID is not in platform_igdb_ids: %v", missing)
	}
}

// TestPlatformsSeed_GrouveeMapCoversEveryIGDBPlatform fails when a Platform or
// one of its IGDB platforms is seeded without its name in the Grouvee preset,
// which would leave those Copies out of an import. Each IGDB platform has one
// name, so the counts match.
func TestPlatformsSeed_GrouveeMapCoversEveryIGDBPlatform(t *testing.T) {
	names := map[string]int{}
	for _, slug := range csvmap.Grouvee().Platform.Simple.PlatformMap {
		names[slug]++
	}
	var rows []struct {
		Platform string `bun:"platform"`
		IDs      int    `bun:"ids"`
	}
	if err := testDB.NewRaw(
		`SELECT platform, count(*) AS ids FROM platform_igdb_ids GROUP BY platform`,
	).Scan(context.Background(), &rows); err != nil {
		t.Fatalf("query: %v", err)
	}
	for _, r := range rows {
		if names[r.Platform] != r.IDs {
			t.Errorf("%s covers %d IGDB platforms, the Grouvee preset maps %d names to it", r.Platform, r.IDs, names[r.Platform])
		}
		delete(names, r.Platform)
	}
	if len(names) > 0 {
		t.Errorf("the Grouvee preset maps names to platforms that are not seeded: %v", names)
	}
}
