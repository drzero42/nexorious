package librarysmells

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/customcover"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/filter"
)

var orphanGameCheck = Check{
	ID:          "orphan-game",
	Title:       "Orphan game",
	Description: "This game is in your library but isn't listed on any platform.",
	Tier:        TierInconsistency,
	Detect:      detectOrphanGame,
}

// detectOrphanGame flags non-wishlisted games with zero platform rows. A
// wishlisted game legitimately has no platforms, so it is excluded.
func detectOrphanGame(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ug.is_wishlisted = false
		   AND NOT EXISTS (SELECT 1 FROM user_game_platforms p WHERE p.user_game_id = ug.id)
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "orphan-game",
	).Scan(ctx, &items)
	return items, err
}

var storefrontLessCheck = Check{
	ID:          "storefront-less-platform",
	Title:       "Storefront-less platform",
	Description: "One of this game's platforms doesn't say which storefront it's from (Steam, GOG, Physical, …).",
	Tier:        TierInconsistency,
	Detect:      detectStorefrontLess,
}

func detectStorefrontLess(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND EXISTS (SELECT 1 FROM user_game_platforms p
		               WHERE p.user_game_id = ug.id AND p.storefront IS NULL)
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "storefront-less-platform",
	).Scan(ctx, &items)
	return items, err
}

var missingOwnershipCheck = Check{
	ID:          "missing-ownership-status",
	Title:       "Missing ownership status",
	Description: "One of this game's platforms doesn't say whether you own it, borrowed it, and so on.",
	Tier:        TierInconsistency,
	Detect:      detectMissingOwnership,
}

func detectMissingOwnership(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND EXISTS (SELECT 1 FROM user_game_platforms p
		               WHERE p.user_game_id = ug.id AND p.ownership_status IS NULL)
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "missing-ownership-status",
	).Scan(ctx, &items)
	return items, err
}

var impossibleAcquiredDateCheck = Check{
	ID:          "impossible-acquired-date",
	Title:       "Impossible acquired date",
	Description: "The date you got this game is in the future, or before the game was released.",
	Tier:        TierInconsistency,
	Detect:      detectImpossibleAcquiredDate,
}

func detectImpossibleAcquiredDate(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	// The SPA translates the two detail strings below by their exact text
	// (useSmellText in the frontend), so a wording change is made there too.
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`,
		        CASE
		          WHEN EXISTS (SELECT 1 FROM user_game_platforms p
		                       WHERE p.user_game_id = ug.id AND p.acquired_date > now()::date)
		          THEN 'acquired date is in the future'
		          ELSE 'acquired before the game was released'
		        END AS detail
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND EXISTS (SELECT 1 FROM user_game_platforms p
		               WHERE p.user_game_id = ug.id
		                 AND p.acquired_date IS NOT NULL
		                 AND (p.acquired_date > now()::date
		                      OR (g.release_date IS NOT NULL AND p.acquired_date < g.release_date)))
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "impossible-acquired-date",
	).Scan(ctx, &items)
	return items, err
}

var wishlistedYetOwnedCheck = Check{
	ID:          "wishlisted-yet-owned",
	Title:       "Wishlisted yet owned",
	Description: "Still on your wishlist even though it's already in your library.",
	Tier:        TierInconsistency,
	Detect:      detectWishlistedYetOwned,
	Apply:       applyClearWishlist,
}

func detectWishlistedYetOwned(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ug.is_wishlisted = true
		   AND EXISTS (SELECT 1 FROM user_game_platforms p WHERE p.user_game_id = ug.id)
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "wishlisted-yet-owned",
	).Scan(ctx, &items)
	return items, err
}

var invalidStorefrontCheck = Check{
	ID:          "invalid-storefront-for-platform",
	Title:       "Invalid storefront for platform",
	Description: "This game has a platform and storefront that don't go together (like a PlayStation game on Steam).",
	Tier:        TierInconsistency,
	Detect:      detectInvalidStorefront,
}

func detectInvalidStorefront(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND EXISTS (SELECT 1 FROM user_game_platforms p
		               WHERE p.user_game_id = ug.id
		                 AND p.platform IS NOT NULL
		                 AND p.storefront IS NOT NULL
		                 AND NOT EXISTS (SELECT 1 FROM platform_storefronts ps
		                                 WHERE ps.platform = p.platform AND ps.storefront = p.storefront))
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, "invalid-storefront-for-platform",
	).Scan(ctx, &items)
	return items, err
}

var playedButNotStartedCheck = Check{
	ID:          "played-but-not-started",
	Title:       "Played but \"not started\"",
	Description: "Marked as not started, but it already has playtime logged.",
	Tier:        TierSmell,
	Detect:      detectPlayedButNotStarted,
	Apply:       applyPlayedButNotStarted,
}

func detectPlayedButNotStarted(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`,
		        ? AS suggested_status
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ug.play_status = ?
		   AND (SELECT COALESCE(SUM(p.hours_played), 0) FROM user_game_platforms p
		        WHERE p.user_game_id = ug.id) >= 0.5
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		string(enum.PlayStatusInProgress), userID, string(enum.PlayStatusNotStarted), "played-but-not-started",
	).Scan(ctx, &items)
	return items, err
}

var inProgressUntouchedCheck = Check{
	ID:          "in-progress-untouched",
	Title:       "In progress but never touched",
	Description: "Marked as in progress, but it has no playtime logged.",
	Tier:        TierSmell,
	Detect:      detectInProgressUntouched,
	Apply:       applyInProgressUntouched,
}

func detectInProgressUntouched(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`,
		        ? AS suggested_status
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ug.play_status = ?
		   AND (SELECT COALESCE(SUM(p.hours_played), 0) FROM user_game_platforms p
		        WHERE p.user_game_id = ug.id) = 0
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		string(enum.PlayStatusNotStarted), userID, string(enum.PlayStatusInProgress), "in-progress-untouched",
	).Scan(ctx, &items)
	return items, err
}

// behindAchievementsStatuses are the play statuses that are out of date on a
// game with every achievement unlocked. Dropped and Not Interested are the
// user's decisions, and 100% is normal for a Replaying game: never flagged.
var behindAchievementsStatuses = []string{
	string(enum.PlayStatusNotStarted),
	string(enum.PlayStatusInProgress),
	string(enum.PlayStatusCompleted),
	string(enum.PlayStatusMastered),
	string(enum.PlayStatusShelved),
}

var achievementsCompleteCheck = Check{
	ID:          "achievements-complete-not-dominated",
	Title:       "100% achievements but not Dominated",
	Description: "You've unlocked every achievement, but this game isn't marked as Dominated.",
	Tier:        TierSmell,
	Detect:      detectAchievementsComplete,
	Apply:       applyAchievementsComplete,
}

// detectAchievementsComplete flags games with no achievements missing, by the
// Achievement progress rule internal/filter owns. A game without achievement
// counts is never flagged.
func detectAchievementsComplete(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`,
		        ? AS suggested_status
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 `+filter.JoinAchievementProgress+`
		 WHERE ug.user_id = ?
		   AND ug.play_status IN (?)
		   AND `+filter.AchievementsMissing+` <= 0
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		string(enum.PlayStatusDominated), userID, bun.List(behindAchievementsStatuses),
		"achievements-complete-not-dominated",
	).Scan(ctx, &items)
	return items, err
}

// unratedAfterBeatingCheck keeps its old id, "unrated-after-finishing": the
// id is visible in the REST API and MCP. It counts Beaten games only
// (Completed, Mastered, Dominated), not Dropped.
var unratedAfterBeatingCheck = Check{
	ID:          "unrated-after-finishing",
	Title:       "Unrated after beating",
	Description: "You beat this game but never gave it a rating.",
	Tier:        TierSmell,
	Detect:      detectUnratedAfterBeating,
}

func detectUnratedAfterBeating(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 WHERE ug.user_id = ?
		   AND ug.play_status IN (?)
		   AND ug.personal_rating IS NULL
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 ORDER BY g.title`,
		userID, bun.List(enum.BeatenPlayStatusStrings()), "unrated-after-finishing",
	).Scan(ctx, &items)
	return items, err
}

// unfinishedDLCStatuses are the play statuses of a DLC the user has not
// finished and has not decided against: Dropped and Not Interested are
// decisions, never flagged.
var unfinishedDLCStatuses = []string{
	string(enum.PlayStatusNotStarted),
	string(enum.PlayStatusInProgress),
	string(enum.PlayStatusShelved),
	string(enum.PlayStatusReplay),
}

var unfinishedDLCCheck = Check{
	ID:          "unfinished-dlc",
	Title:       "Unfinished DLC",
	Description: "You beat this game, but DLC of it in your library isn't finished yet.",
	Tier:        TierSmell,
	Detect:      detectUnfinishedDLC,
}

// detectUnfinishedDLC flags a Beaten game (Completed, Mastered, Dominated)
// with DLC (enum.DLCGameTypes) in the user's library, not the wishlist, whose
// play status is unfinished (#2017). DLC not in the library is never flagged.
// The detail names each unfinished DLC by title.
func detectUnfinishedDLC(ctx context.Context, db *bun.DB, userID string) ([]FlaggedItem, error) {
	var items []FlaggedItem
	err := db.NewRaw(
		`SELECT ug.id AS user_game_id, ug.game_id, g.title, `+customcover.Columns+`,
		        string_agg(d.title, ', ' ORDER BY d.title) AS detail
		 FROM user_games ug
		 JOIN games g ON g.id = ug.game_id
		 JOIN games d ON d.igdb_parent_game_id = g.id AND d.igdb_game_type IN (?)
		 JOIN user_games dug ON dug.game_id = d.id AND dug.user_id = ug.user_id
		 WHERE ug.user_id = ?
		   AND ug.play_status IN (?)
		   AND dug.is_wishlisted = false
		   AND dug.play_status IN (?)
		   AND NOT EXISTS (SELECT 1 FROM smell_ignores si
		                   WHERE si.user_id = ug.user_id AND si.user_game_id = ug.id AND si.check_id = ?)
		 GROUP BY ug.id, ug.game_id, g.title, g.cover_art_url
		 ORDER BY g.title`,
		bun.List(enum.DLCGameTypes), userID, bun.List(enum.BeatenPlayStatusStrings()),
		bun.List(unfinishedDLCStatuses), "unfinished-dlc",
	).Scan(ctx, &items)
	return items, err
}
