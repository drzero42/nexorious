// Package importmodel defines the canonical, source-neutral game shape that
// every import mapper produces and the import pipeline consumes. It depends only on
// the leaf package internal/enum, so mappers and the upload handler can both
// reference it without an import cycle.
package importmodel

import (
	"errors"
	"time"

	"github.com/drzero42/nexorious/internal/enum"
)

// ErrInvalidSignature is the shared sentinel a mapper returns (wrapped) when a
// file is the wrong shape for that source. The generic upload handler turns
// errors.Is(err, ErrInvalidSignature) into a 400 "not a <source> export".
var ErrInvalidSignature = errors.New("file does not match the expected source format")

// Game is one imported game, its values already parsed: each mapper parses
// its own format, and internal/importer applies the per-field rules every
// source shares. PersonalNotes is note HTML: a mapper whose source has
// plain-text notes converts them with internal/notehtml.FromText. Each source
// declares its notes' format; it is never guessed from the content.
type Game struct {
	Title string `json:"title"`
	// IGDBID, when set (>0), matches the game by id and skips title matching.
	IGDBID *int32 `json:"igdb_id,omitempty"`
	// PlayStatus is unset when empty.
	PlayStatus     enum.PlayStatus `json:"play_status,omitempty"`
	IsLoved        bool            `json:"is_loved,omitempty"`
	IsWishlisted   bool            `json:"is_wishlisted,omitempty"`
	PersonalRating *int32          `json:"personal_rating,omitempty"`
	PersonalNotes  *string         `json:"personal_notes,omitempty"`
	CreatedAt      *time.Time      `json:"created_at,omitempty"`
	UpdatedAt      *time.Time      `json:"updated_at,omitempty"`
	Platforms      []Platform      `json:"platforms,omitempty"`
	Tags           []Tag           `json:"tags,omitempty"`
	// PriceTracking is only in a Nexorious export.
	PriceTracking *PriceTracking `json:"price_tracking,omitempty"`
}

// Platform is one Copy: a (platform, storefront) the game is owned on.
type Platform struct {
	Platform     string     `json:"platform"`             // Nexorious slug
	Storefront   *string    `json:"storefront,omitempty"` // slug or nil
	AcquiredDate *time.Time `json:"acquired_date,omitempty"`
	HoursPlayed  *float64   `json:"hours_played,omitempty"`
	// IsAvailable nil means available.
	IsAvailable *bool `json:"is_available,omitempty"`
	// OwnershipStatus empty means owned.
	OwnershipStatus enum.OwnershipStatus `json:"ownership_status,omitempty"`
}

// Tag is one tag on an imported game; Color nil leaves a new tag uncoloured.
type Tag struct {
	Name  string  `json:"name"`
	Color *string `json:"color,omitempty"`
}

// Tags returns the named tags, uncoloured.
func Tags(names ...string) []Tag {
	if len(names) == 0 {
		return nil
	}
	out := make([]Tag, len(names))
	for i, n := range names {
		out[i] = Tag{Name: n}
	}
	return out
}

// PutHoursOnFirstCopy records game-level hours on the game's first Copy, for a
// source that records hours per game. With no Copy the hours are dropped.
func (g *Game) PutHoursOnFirstCopy(hours *float64) {
	if hours != nil && len(g.Platforms) > 0 {
		g.Platforms[0].HoursPlayed = hours
	}
}
