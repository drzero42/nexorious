package storefront

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
)

// legendary's per-game metadata cache for a user's Epic Connection is kept in
// epic_metadata_cache (models.EpicMetadataCacheFile), one row per file, apart
// from the stored sign-in (#1722). It is public catalog data, so it is not
// encrypted. This file is its only writer.

// Each insert writes at most cacheBatchFiles files and, beyond its first
// file, at most cacheBatchBytes of content, so no statement carries the whole
// cache. A delete names at most cacheDeleteBatch files: names are short, so
// only the count bounds it.
const (
	cacheBatchFiles  = 25
	cacheBatchBytes  = 1 << 20
	cacheDeleteBatch = 500
)

// loadEpicMetadataCache returns the user's stored metadata cache: file name →
// content.
func loadEpicMetadataCache(ctx context.Context, db bun.IDB, userID string) (map[string]string, error) {
	var rows []models.EpicMetadataCacheFile
	if err := db.NewSelect().Model(&rows).Column("file_name", "content").
		Where("user_id = ?", userID).Scan(ctx); err != nil {
		return nil, fmt.Errorf("load epic metadata cache: %w", err)
	}
	cache := make(map[string]string, len(rows))
	for _, r := range rows {
		cache[r.FileName] = r.Content
	}
	return cache, nil
}

// saveEpicMetadataCache writes the files changes added or rewrote and deletes
// those it removed, in bounded statements. The writes are not conditional on
// the stored sign-in: a sync that outlives a disconnect may leave rows behind,
// which the next disconnect removes.
func saveEpicMetadataCache(ctx context.Context, db bun.IDB, userID string, changes epicgamesstoresvc.CacheChanges) error {
	now := time.Now().UTC()
	names := slices.Sorted(maps.Keys(changes.Written))
	for len(names) > 0 {
		var batch []models.EpicMetadataCacheFile
		size := 0
		for len(names) > 0 && len(batch) < cacheBatchFiles {
			content := changes.Written[names[0]]
			if len(batch) > 0 && size+len(content) > cacheBatchBytes {
				break
			}
			batch = append(batch, models.EpicMetadataCacheFile{UserID: userID, FileName: names[0], Content: content, UpdatedAt: now})
			size += len(content)
			names = names[1:]
		}
		if _, err := db.NewInsert().Model(&batch).
			On("CONFLICT (user_id, file_name) DO UPDATE").
			Set("content = EXCLUDED.content").
			Set("updated_at = EXCLUDED.updated_at").
			Exec(ctx); err != nil {
			return fmt.Errorf("save epic metadata cache: %w", err)
		}
	}
	for batch := range slices.Chunk(changes.Removed, cacheDeleteBatch) {
		if _, err := db.NewDelete().Model((*models.EpicMetadataCacheFile)(nil)).
			Where("user_id = ?", userID).
			Where("file_name IN (?)", bun.List(batch)).
			Exec(ctx); err != nil {
			return fmt.Errorf("remove from epic metadata cache: %w", err)
		}
	}
	return nil
}

// deleteEpicMetadataCache removes the user's metadata cache.
func deleteEpicMetadataCache(ctx context.Context, db bun.IDB, userID string) error {
	if _, err := db.NewDelete().Model((*models.EpicMetadataCacheFile)(nil)).
		Where("user_id = ?", userID).Exec(ctx); err != nil {
		return fmt.Errorf("delete epic metadata cache: %w", err)
	}
	return nil
}

// DeleteAllEpicMetadataCaches removes every user's Epic metadata cache, for
// the admin reset: it keeps the admin account, so the foreign key does not
// remove the admin's rows.
func DeleteAllEpicMetadataCaches(ctx context.Context, db bun.IDB) error {
	if _, err := db.NewDelete().Model((*models.EpicMetadataCacheFile)(nil)).
		Where("TRUE").Exec(ctx); err != nil {
		return fmt.Errorf("delete epic metadata caches: %w", err)
	}
	return nil
}
