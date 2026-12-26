package externalgame

import (
	"context"

	"github.com/uptrace/bun"
)

// IGDBPlatformIDs returns every IGDB platform ID covered by the platforms
// attached to the External game externalGameID (PlayStation 4 covers PlayStation
// VR too), sorted ascending, so an IGDB search for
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
		`SELECT DISTINCT i.igdb_platform_id
		 FROM external_game_platforms egp
		 JOIN platform_igdb_ids i ON i.platform = egp.platform
		 WHERE egp.external_game_id = ?
		 ORDER BY i.igdb_platform_id`,
		externalGameID,
	).Scan(ctx, &ids)
	if err != nil {
		return nil, err
	}
	return ids, nil
}
