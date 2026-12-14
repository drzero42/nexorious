package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/joblifecycle"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/pool"
	"github.com/drzero42/nexorious/internal/services/importmodel"
)

// poolsItemKey is the item key of an Import's pools item: one item created
// already completed, carrying an export's pools section for the Job's ending
// effects. It is not a game.
const poolsItemKey = "__pools__"

// itemVersion marks a game item's metadata written by this release. Metadata
// without it was written before the upgrade (readLegacyItem).
const itemVersion = 2

// gameItem is a game item's metadata.
type gameItem struct {
	V    int              `json:"v"`
	Game importmodel.Game `json:"game"`
}

// GameItems returns one Job item per game, in order. Each item's created_at
// is offset by its index, so the item list keeps the file's order (#1319).
func GameItems(userID string, games []importmodel.Game, start time.Time) ([]joblifecycle.NewItem, error) {
	items := make([]joblifecycle.NewItem, len(games))
	for i, g := range games {
		meta, err := json.Marshal(gameItem{V: itemVersion, Game: g})
		if err != nil {
			return nil, fmt.Errorf("marshal game %d: %w", i, err)
		}
		title := g.Title
		if strings.TrimSpace(title) == "" {
			title = fmt.Sprintf("Game %d", i)
		}
		items[i] = joblifecycle.NewItem{
			UserID: userID, ItemKey: fmt.Sprintf("game_%d", i), SourceTitle: title,
			SourceMetadata: meta, CreatedAt: start.Add(time.Duration(i) * time.Microsecond),
		}
	}
	return items, nil
}

// ReadItem returns the game a game item imports. It also reads the metadata
// of an item created before the upgrade to one import pipeline: an export's
// game record, and the earlier shape of importmodel.Game.
// TODO: drop the legacy shapes one minor release after the import_item
// adapter lands, with it.
func ReadItem(meta json.RawMessage) (importmodel.Game, error) {
	var probe struct {
		V    int             `json:"v"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(meta, &probe); err != nil {
		return importmodel.Game{}, fmt.Errorf("parse item metadata: %w", err)
	}
	switch {
	case probe.V == itemVersion:
		var it gameItem
		if err := json.Unmarshal(meta, &it); err != nil {
			return importmodel.Game{}, fmt.Errorf("parse item metadata: %w", err)
		}
		return it.Game, nil
	case len(probe.Data) > 0:
		var rec exportRecord
		if err := json.Unmarshal(probe.Data, &rec); err != nil {
			return importmodel.Game{}, fmt.Errorf("parse export record: %w", err)
		}
		return rec.game(), nil
	default:
		return readLegacyItem(meta)
	}
}

// legacyGame is importmodel.Game as CSV and vglist items stored it before the
// upgrade: dates as "2006-01-02", hours per game, tags by name.
type legacyGame struct {
	Title          string          `json:"title"`
	IGDBID         *int32          `json:"igdb_id"`
	PlayStatus     enum.PlayStatus `json:"play_status"`
	IsLoved        bool            `json:"is_loved"`
	IsWishlisted   bool            `json:"is_wishlisted"`
	PersonalRating *int32          `json:"personal_rating"`
	PersonalNotes  *string         `json:"personal_notes"`
	CreatedAt      string          `json:"created_at"`
	Platforms      []struct {
		Platform     string  `json:"platform"`
		Storefront   *string `json:"storefront"`
		AcquiredDate string  `json:"acquired_date"`
	} `json:"platforms"`
	Tags        []string `json:"tags"`
	HoursPlayed *float64 `json:"hours_played"`
}

func readLegacyItem(meta json.RawMessage) (importmodel.Game, error) {
	var lg legacyGame
	if err := json.Unmarshal(meta, &lg); err != nil {
		return importmodel.Game{}, fmt.Errorf("parse item metadata: %w", err)
	}
	g := importmodel.Game{
		Title: lg.Title, IGDBID: lg.IGDBID, PlayStatus: lg.PlayStatus,
		IsLoved: lg.IsLoved, IsWishlisted: lg.IsWishlisted,
		PersonalRating: lg.PersonalRating, PersonalNotes: lg.PersonalNotes,
		CreatedAt: parseDate(lg.CreatedAt), Tags: importmodel.Tags(lg.Tags...),
	}
	for _, p := range lg.Platforms {
		g.Platforms = append(g.Platforms, importmodel.Platform{
			Platform: p.Platform, Storefront: p.Storefront, AcquiredDate: parseDate(p.AcquiredDate),
		})
	}
	g.PutHoursOnFirstCopy(lg.HoursPlayed)
	return g, nil
}

// parseDate parses an RFC3339 time or a "2006-01-02" date, in UTC; anything
// else is nil.
func parseDate(s string) *time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			u := t.UTC()
			return &u
		}
	}
	return nil
}

// poolsItem returns the pools item of an export with a pools section.
func poolsItem(userID string, pools json.RawMessage, at time.Time) (joblifecycle.NewItem, error) {
	meta, err := json.Marshal(map[string]any{"item_type": "pools", "data": pools})
	if err != nil {
		return joblifecycle.NewItem{}, fmt.Errorf("marshal pools item: %w", err)
	}
	return joblifecycle.NewItem{
		UserID: userID, ItemKey: poolsItemKey, SourceTitle: "(pools)",
		SourceMetadata: meta, CreatedAt: at, Completed: true,
	}, nil
}

// GameItemsOnly narrows a query on job_items to the items that are games,
// leaving out a pools item.
func GameItemsOnly(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Where("item_key <> ?", poolsItemKey)
}

// ApplyPools applies the pools an Import Job carried, if any, to the user's
// pools; internal/pool applies them additively. Its caller runs it once, on
// the Job's first ending. A bad pools payload is logged and skipped; a
// database error is returned so the ending effects are retried.
func ApplyPools(ctx context.Context, db bun.IDB, jobID, userID string) error {
	var item models.JobItem
	err := db.NewSelect().Model(&item).
		Where("job_id = ? AND item_key = ?", jobID, poolsItemKey).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load pools item: %w", err)
	}
	var wrapper struct {
		Data []ExportPool `json:"data"`
	}
	if err := json.Unmarshal(item.SourceMetadata, &wrapper); err != nil {
		slog.WarnContext(ctx, "import: parse pools payload, pools not applied", logging.KeyErr, err, logging.Cat(logging.CategoryValidation))
		return nil
	}
	pools := make([]pool.ImportedPool, len(wrapper.Data))
	for i, p := range wrapper.Data {
		members := make([]pool.ImportedMember, len(p.Games))
		for j, m := range p.Games {
			members[j] = pool.ImportedMember{IGDBID: m.IGDBID, Position: m.Position}
		}
		pools[i] = pool.ImportedPool{Name: p.Name, Color: p.Color, Filter: p.Filter, Members: members}
	}
	return pool.ApplyImport(ctx, db, userID, pools)
}
