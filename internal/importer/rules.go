package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/importmodel"
	"github.com/drzero42/nexorious/internal/usergame"
)

// AcquireParams builds the usergame.Acquire parameters that import game g as
// gameID for userID. It applies the per-field rules every Import source
// shares, each logging a warning when it changes a value:
//
//   - an invalid Play status is left unset;
//   - a rating outside 1–5 imports as unrated;
//   - an unknown platform leaves that Copy out;
//   - an unknown storefront keeps the Copy, with no storefront;
//   - an invalid Ownership status imports as owned.
//
// A database error looking up a platform or storefront is returned.
func AcquireParams(ctx context.Context, idb bun.IDB, userID string, gameID int32, g importmodel.Game) (usergame.AcquireParams, error) {
	copies, err := copyInputs(ctx, idb, g.Platforms)
	if err != nil {
		return usergame.AcquireParams{}, err
	}
	var tags []usergame.TagInput
	for _, tg := range g.Tags {
		tags = append(tags, usergame.TagInput{Name: tg.Name, Color: tg.Color})
	}
	return usergame.AcquireParams{
		UserID: userID, GameID: gameID, Mode: usergame.ModeImport,
		Platforms: copies, Tags: tags,
		PlayStatus:     playStatus(ctx, g.PlayStatus),
		PersonalRating: rating(ctx, g.PersonalRating),
		IsLoved:        g.IsLoved, IsWishlisted: g.IsWishlisted, PersonalNotes: g.PersonalNotes,
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}, nil
}

// playStatus returns s, or nil when it is empty or not a Play status, so
// the column's default applies.
func playStatus(ctx context.Context, s enum.PlayStatus) *enum.PlayStatus {
	if s == "" {
		return nil
	}
	if !s.Valid() {
		slog.WarnContext(ctx, "import: invalid play_status, treating as unset", "value", string(s), logging.Cat(logging.CategoryValidation))
		return nil
	}
	return &s
}

// rating returns r when it is within 1–5, and nil otherwise.
func rating(ctx context.Context, r *int32) *int32 {
	if r == nil {
		return nil
	}
	if *r < 1 || *r > 5 {
		slog.WarnContext(ctx, "import: personal_rating out of range, treating as unrated", "value", *r, logging.Cat(logging.CategoryValidation))
		return nil
	}
	return r
}

// ownership returns s, or owned when it is empty or not an Ownership status.
func ownership(ctx context.Context, s enum.OwnershipStatus) *enum.OwnershipStatus {
	owned := enum.OwnershipOwned
	if s == "" {
		return &owned
	}
	if !s.Valid() {
		slog.WarnContext(ctx, "import: invalid ownership_status, defaulting to owned", "value", string(s), logging.Cat(logging.CategoryValidation))
		return &owned
	}
	return &s
}

// copyInputs builds the Acquire inputs of a game's Copies. Only sql.ErrNoRows
// means a platform or storefront is not known; any other lookup error is
// returned.
func copyInputs(ctx context.Context, idb bun.IDB, ps []importmodel.Platform) ([]usergame.PlatformInput, error) {
	var out []usergame.PlatformInput
	for _, p := range ps {
		if p.Platform == "" {
			continue
		}
		platform, ok, err := seeded(ctx, idb, "platforms", p.Platform)
		if err != nil {
			return nil, err
		}
		if !ok {
			slog.WarnContext(ctx, "import: platform not found, Copy left out", "platform", p.Platform, logging.Cat(logging.CategoryValidation))
			continue
		}
		var storefront *string
		if p.Storefront != nil && *p.Storefront != "" {
			name, ok, err := seeded(ctx, idb, "storefronts", *p.Storefront)
			if err != nil {
				return nil, err
			}
			if ok {
				storefront = &name
			} else {
				slog.WarnContext(ctx, "import: storefront not found, Copy kept without one", "storefront", *p.Storefront, logging.Cat(logging.CategoryValidation))
			}
		}
		out = append(out, usergame.PlatformInput{
			Platform:        &platform,
			Storefront:      storefront,
			HoursPlayed:     p.HoursPlayed,
			OwnershipStatus: ownership(ctx, p.OwnershipStatus),
			IsAvailable:     p.IsAvailable, // nil ⇒ Acquire defaults to true
			AcquiredDate:    p.AcquiredDate,
			// SyncFromSource stays false: an Import is not a storefront sync.
		})
	}
	return out, nil
}

// seeded reports whether a platform or storefront slug is in the seed data;
// table is "platforms" or "storefronts".
func seeded(ctx context.Context, idb bun.IDB, table, name string) (string, bool, error) {
	var found string
	err := idb.NewSelect().Table(table).Column("name").Where("name = ?", name).Scan(ctx, &found)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("look up %s %q: %w", table, name, err)
	}
	return found, true, nil
}
