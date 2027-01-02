// Package externalgame owns the storefront side of a sync: External games
// (external_games) and their platform rows (external_game_platforms), and the
// rules about a game's editions (#1449, ADR 0008): the definition of a set of
// editions, locking a game's editions
// (LockEditions), the decisions on a locked set (Match, Skip and Unskip on
// Editions; internal/decision adds the Jobs and Diff rows around them, ADR
// 0014), and taking a same-title game's decision (TakePrecedent). It sits
// between internal/joblifecycle, which owns the sync Job, and
// internal/usergame, which owns the library.
//
// It also holds the library write (WriteToLibrary, WriteMatched), the ingest
// side of a sync (Seen, RecordStoreIDLookup, MatchByStoreID, AutoMatch,
// AutoSkip, MatchDLC, MatchUnderLock, PrunePlatforms, and MarkUnavailable,
// which also takes the subscription Copies of a game that left to no longer
// owned, ADR 0026), the
// store-link and reset writes (SetStoreLink, DeleteForStorefront,
// DeleteForAllUsers), the read of the stored Store links a PlayStation Store
// sync reuses as Store IDs (StoreLinks), and the read of a game's IGDB
// platform IDs that scopes its IGDB search (IGDBPlatformIDs).
//
// It owns an External game's state (#2101, ADR 0019, models.ExternalGameState):
// Skipped, Failed, Matched or Unmatched, in that order of precedence. The
// database generates it from is_skipped, failed_at and resolved_igdb_id, so
// the decisions and the sync's matches change it by writing their columns,
// and each clears failed_at. MarkFailed (a sync item of the game failed) and
// ClearFailed (its search ended without a match) write failed_at alone. The
// transitions:
//
//	From                        Event                                  To
//	(new)                       Seen                                   Unmatched
//	Unmatched, Failed           MatchByStoreID, AutoMatch, MatchDLC,   Matched or Skipped
//	                            TakePrecedent, TakeMatchPrecedent,
//	                            AutoSkip
//	Unmatched, Failed           ClearFailed                            Unmatched
//	Unmatched, Matched          MarkFailed                             Failed
//	Failed                      a library write                        Matched
//	Unmatched, Failed, Matched  Match                                  Matched
//	Unmatched, Failed, Matched  Skip                                   Skipped
//	Skipped                     Unskip                                 Matched if matched, else Unmatched
//
// The storefront list, the review badge, nexctl and MCP read the stored
// state. Whether a sync is working on a game is not part of it: that comes
// from the game's item, which internal/joblifecycle owns.
//
// The SQL condition builders (SameTitle, SameEdition, SameGame, Undecided,
// EditionKey) are the one definition of those relations: the lock, the
// storefront list, the review badge and the open-item lookups are built from
// them, so a query never spells the columns out again. The open-item lookups
// only read; item status stays with internal/joblifecycle.
//
// It is the only non-test Go code that writes external_games or
// external_game_platforms or takes an explicit row lock on them, and it links
// neither internal/joblifecycle, internal/worker/tasks nor internal/api
// (ADR 0009). guard_test.go enforces the write rule and the import rule; it
// does not check row locks.
package externalgame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/igdbgame"
	"github.com/drzero42/nexorious/internal/usergame"
)

// Errors from WriteToLibrary for games it cannot write. Callers decide what
// each means: the sync worker fails (or skips) its item, a Match or Unskip
// records the match and writes nothing for that game.
var (
	// ErrNotFound: no external game with that id for the user.
	ErrNotFound = errors.New("external game not found")
	// ErrSkipped: the game is skipped (read under the row lock).
	ErrSkipped = errors.New("external game is skipped")
	// ErrUnmatched: the game has no resolved_igdb_id (read under the row lock).
	ErrUnmatched = errors.New("no resolved_igdb_id on external_game")
	// ErrNoPlatforms: the game has no external_game_platforms rows.
	ErrNoPlatforms = errors.New("external game has no platform rows")
)

// LibraryWrite is what WriteToLibrary wrote.
type LibraryWrite struct {
	ExternalGameID string
	Title          string
	IGDBID         int32
	Result         usergame.Result
}

// WriteToLibrary turns a resolved external game into library state (#1338):
// it ensures the games row, then acquires the user game on the game's
// platforms with usergame.ModeUpsert, bumps updated_at and clears failed_at.
//
// It locks the external_games row FOR UPDATE first and reads the match and the
// skip flag under that lock, so a writer that loaded the game before a Match
// committed writes that Match, never the old one. Run it inside a
// transaction (the sync worker, Match and Unskip all do); every failed
// statement is returned, because inside a transaction it aborts the rest.
func WriteToLibrary(ctx context.Context, db bun.IDB, userID, externalGameID string) (LibraryWrite, error) {
	var eg models.ExternalGame
	if err := db.NewSelect().Model(&eg).
		Where("id = ? AND user_id = ?", externalGameID, userID).
		For("UPDATE").
		Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LibraryWrite{}, ErrNotFound
		}
		return LibraryWrite{}, fmt.Errorf("lock external game: %w", err)
	}
	out := LibraryWrite{ExternalGameID: eg.ID, Title: eg.Title}
	if eg.IsSkipped {
		return out, ErrSkipped
	}
	if eg.ResolvedIGDBID == nil {
		return out, ErrUnmatched
	}
	out.IGDBID = *eg.ResolvedIGDBID

	// The stub takes the storefront title until the metadata fetch fills
	// the row in; external_games.resolved_igdb_id and user_games.game_id
	// reference it.
	if err := igdbgame.EnsureStub(ctx, db, out.IGDBID, eg.Title); err != nil {
		return out, err
	}

	var egPlatforms []models.ExternalGamePlatform
	if err := db.NewSelect().Model(&egPlatforms).
		Where("external_game_id = ?", eg.ID).
		OrderExpr("platform").
		Scan(ctx); err != nil {
		return out, fmt.Errorf("load platforms: %w", err)
	}
	if len(egPlatforms) == 0 {
		return out, ErrNoPlatforms
	}

	storefrontSlug := eg.Storefront
	siblings, err := siblingOwnership(ctx, db, eg)
	if err != nil {
		return out, err
	}
	plats := make([]usergame.PlatformInput, 0, len(egPlatforms))
	for _, egp := range egPlatforms {
		egp := egp
		available := true
		ownership := higherOwnership(ownershipOf(eg.OwnershipStatus), siblings[egp.Platform])
		plats = append(plats, usergame.PlatformInput{
			Platform: &egp.Platform, Storefront: &storefrontSlug,
			HoursPlayed: &egp.HoursPlayed, OwnershipStatus: &ownership,
			IsAvailable: &available, ExternalGameID: &eg.ID,
			SyncFromSource:       true,
			AchievementsUnlocked: egp.AchievementsUnlocked,
			AchievementsTotal:    egp.AchievementsTotal,
		})
	}
	res, err := usergame.Acquire(ctx, db, usergame.AcquireParams{
		UserID: userID, GameID: out.IGDBID, Mode: usergame.ModeUpsert, Platforms: plats,
	})
	if err != nil {
		return out, fmt.Errorf("acquire: %w", err)
	}
	out.Result = res

	if _, err := db.NewRaw(
		`UPDATE external_games SET updated_at = now(), failed_at = NULL WHERE id = ?`, eg.ID,
	).Exec(ctx); err != nil {
		return out, fmt.Errorf("update external game after library write: %w", err)
	}
	return out, nil
}

// siblingOwnership returns, per platform, the highest-ranked ownership of the
// user's other games on eg's storefront matched to the same IGDB game: the
// other storefront titles that write the same Copies. Only games the
// storefront still lists and that are not skipped count. A Copy gets the
// highest of them, so a bought title and a PS Plus title of one game keep
// their Copy owned whichever is written last (#2099).
func siblingOwnership(ctx context.Context, db bun.IDB, eg models.ExternalGame) (map[string]enum.OwnershipStatus, error) {
	var rows []struct {
		Platform        string                `bun:"platform"`
		OwnershipStatus *enum.OwnershipStatus `bun:"ownership_status"`
	}
	if err := db.NewRaw(
		`SELECT egp.platform, eg.ownership_status
		 FROM external_games eg
		 JOIN external_game_platforms egp ON egp.external_game_id = eg.id
		 WHERE eg.user_id = ? AND eg.storefront = ? AND eg.resolved_igdb_id = ? AND eg.id <> ?
		   AND eg.is_available AND NOT eg.is_skipped`,
		eg.UserID, eg.Storefront, eg.ResolvedIGDBID, eg.ID,
	).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load sibling ownership: %w", err)
	}
	out := map[string]enum.OwnershipStatus{}
	for _, r := range rows {
		out[r.Platform] = higherOwnership(out[r.Platform], ownershipOf(r.OwnershipStatus))
	}
	return out, nil
}

// ownershipOf is a storefront title's ownership: owned when it has none.
func ownershipOf(s *enum.OwnershipStatus) enum.OwnershipStatus {
	if s == nil {
		return enum.OwnershipOwned
	}
	return *s
}

// higherOwnership returns whichever of a and b ranks higher; an empty status
// ranks lowest.
func higherOwnership(a, b enum.OwnershipStatus) enum.OwnershipStatus {
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// NeedsGameRow reports whether a Match of the user's External game id onto
// igdbID would create the games row: the game is the user's and igdbID has no
// games row yet. Only then is the IGDB title worth looking up. A plain read
// with no lock: the Match checks the game again under its lock.
func NeedsGameRow(ctx context.Context, db bun.IDB, userID, id string, igdbID int) (bool, error) {
	var needs bool
	if err := db.NewRaw(
		`SELECT EXISTS (SELECT 1 FROM external_games WHERE id = ? AND user_id = ?)
		    AND NOT EXISTS (SELECT 1 FROM games WHERE id = ?)`,
		id, userID, igdbID,
	).Scan(ctx, &needs); err != nil {
		return false, fmt.Errorf("check games row %d: %w", igdbID, err)
	}
	return needs, nil
}
