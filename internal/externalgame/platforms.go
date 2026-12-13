package externalgame

import (
	"context"

	"github.com/uptrace/bun"
)

// IGDBPlatformIDs returns the IGDB platform IDs of the platforms attached to
// the External game externalGameID, sorted ascending, so an IGDB search for
// its match, automatic or manual, is scoped to the platforms the storefront
// reports (#615). Platforms with no IGDB ID are skipped; a game with no
// platforms, or none IGDB knows, gives an empty slice. It errors only when the
// read fails.
//
// The order keeps the IGDB query built from the IDs, and the SPA's query cache
// key derived from it, stable across calls.
func IGDBPlatformIDs(ctx context.Context, db bun.IDB, externalGameID string) ([]int, error) {
	var ids []int
	err := db.NewRaw(
		`SELECT DISTINCT p.igdb_platform_id
		 FROM external_game_platforms egp
		 JOIN platforms p ON p.name = egp.platform
		 WHERE egp.external_game_id = ? AND p.igdb_platform_id IS NOT NULL
		 ORDER BY p.igdb_platform_id`,
		externalGameID,
	).Scan(ctx, &ids)
	if err != nil {
		return nil, err
	}
	return ids, nil
}
