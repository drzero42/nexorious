// Package librarysmells implements Library health: it runs Checks over a
// user's collection to find data that looks wrong or out of date and, for a
// subset, applies one-click fixes (#1144).
//
// Each Check in the registry is keyed by slug and finds its flagged games with
// a read-only query anti-joined against smell_ignores (the user's ignores).
// Checks on platform rows flag each game once (EXISTS over
// user_game_platforms). A PerStorefrontEntry Check flags storefront entries
// (External games) instead, one row each, and its Ignores cover an entry
// rather than a game (Ignore). A fixable check's Apply first re-validates which of the
// requested games are still flagged, then fixes them through internal/usergame.
// The API serves library health at /api/library/smells.
//
// A check must not infer a terminal status from play time: the removed
// beat-but-not-marked check (hours_played ≥ howlongtobeat_main → completed)
// misfired on co-op, replayed and idle-inflated games, and its fix took them
// out of pools (#1145). Every achievement unlocked is a strong enough signal
// (achievements-complete-not-dominated, #1930).
package librarysmells

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
)

// Tier is the severity grouping of a check.
type Tier string

const (
	// TierInconsistency is "something is wrong" (epic Tier 1).
	TierInconsistency Tier = "inconsistency"
	// TierSmell is "you might want to update this" (epic Tier 2). Its wire
	// value is still "nudge", the tier's old name: it is visible in the REST
	// API and MCP output, so renaming it would break clients.
	TierSmell Tier = "nudge"
)

// FlaggedItem is one flagged game for one check. Checks report one item per
// game (platform-level checks dedupe across a game's platform rows), so the
// only check-specific context is an optional human detail / suggested status.
// A Check with PerStorefrontEntry reports one item per storefront entry
// instead and fills the entry's fields; other Checks leave them nil.
// It carries bun tags (raw-scan target) and json tags (API response).
type FlaggedItem struct {
	UserGameID  string             `bun:"user_game_id"  json:"user_game_id"`
	GameID      int32              `bun:"game_id"       json:"game_id"`
	Title       string             `bun:"title"         json:"title"`
	CoverArtURL *string            `bun:"cover_art_url" json:"cover_art_url,omitempty"`
	CoverSource customcover.Source `bun:"cover_source" json:"cover_source"`

	SuggestedStatus *string `bun:"suggested_status" json:"suggested_status,omitempty"`
	Detail          *string `bun:"detail"           json:"detail,omitempty"`

	StorefrontEntry
}

// StorefrontEntry is the storefront entry (External game) an item of a
// PerStorefrontEntry Check names: its storefront and its title there, and
// the IGDB game its Store ID names, with each game's release year. All nil for other Checks.
type StorefrontEntry struct {
	ExternalGameID *string `bun:"external_game_id" json:"external_game_id,omitempty"`
	Storefront     *string `bun:"storefront"       json:"storefront,omitempty"`
	StorefrontName *string `bun:"storefront_name"  json:"storefront_name,omitempty"`
	ExternalTitle  *string `bun:"external_title"   json:"external_title,omitempty"`
	// MatchedYear is the release year of the game the entry is matched to.
	MatchedYear    *int16  `bun:"matched_year"     json:"matched_year,omitempty"`
	StoreIGDBID    *int32  `bun:"store_igdb_id"    json:"store_igdb_id,omitempty"`
	StoreIGDBTitle *string `bun:"store_igdb_title" json:"store_igdb_title,omitempty"`
	StoreIGDBYear  *int16  `bun:"store_igdb_year"  json:"store_igdb_year,omitempty"`
}

// Check is one rule in Library health, with its optional one-click fix.
type Check struct {
	ID string
	// Title and Description are the English text. The SPA shows its own
	// translation, keyed by ID (libraryHealth.checks in the frontend's
	// collections catalog), so a wording change here is made there too.
	Title       string
	Description string
	Tier        Tier

	// PerStorefrontEntry is set for a Check that flags storefront entries
	// rather than games: its items carry ExternalGameID, a user game can show
	// in several, and an Ignore covers one entry (see Ignore).
	PerStorefrontEntry bool

	// Detect returns this Check's flagged games for userID, leaving out games
	// the user has Ignored for this Check (smell_ignores). Read-only.
	Detect func(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error)

	// Apply performs the one-click fix for the given user_game IDs, routing
	// through internal/usergame, and returns (applied, skipped). A Check is
	// auto-fixable exactly when Apply is non-nil; it is nil for deep-link-only
	// checks.
	Apply func(ctx context.Context, db *bun.DB, userID string, userGameIDs []string) (applied, skipped int, err error)
}

// Registry returns every check in epic display order.
func Registry() []Check {
	return []Check{
		storefrontLessCheck,
		orphanGameCheck,
		wishlistedYetOwnedCheck,
		missingOwnershipCheck,
		impossibleAcquiredDateCheck,
		invalidStorefrontCheck,
		playedButNotStartedCheck,
		inProgressUntouchedCheck,
		achievementsCompleteCheck,
		unratedAfterBeatingCheck,
		unfinishedDLCCheck,
		storeDisagreesWithMatchCheck,
	}
}

// Lookup resolves a check by its slug.
func Lookup(id string) (Check, bool) {
	for _, c := range Registry() {
		if c.ID == id {
			return c, true
		}
	}
	return Check{}, false
}
