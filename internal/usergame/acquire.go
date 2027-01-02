package usergame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	nexdb "github.com/drzero42/nexorious/internal/db"
	"github.com/drzero42/nexorious/internal/enum"
)

// Acquire ensures the user owns the game on the supplied platforms, running the
// full acquire invariant set (clear-wishlist, promote-if-played, optional tag
// reconcile) atomically (#1056). Given a bun.Tx it runs in a savepoint of the
// caller's transaction. Returns ErrValidation if PlayStatus is set but not a
// valid play status.
//
// The game is promoted only when the merge raised some platform's playtime, so
// a re-sync with unchanged hours keeps a Not Started the user chose (#2051).
func Acquire(ctx context.Context, db bun.IDB, p AcquireParams) (Result, error) {
	if p.PlayStatus != nil && !p.PlayStatus.Valid() {
		return Result{}, fmt.Errorf("invalid play_status %q: %w", *p.PlayStatus, ErrValidation)
	}
	p.PersonalNotes = cleanNote(p.PersonalNotes)
	var res Result
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		plats, err := prepareNewPlatforms(ctx, tx, p.Platforms)
		if err != nil {
			return err
		}
		ugID, created, err := upsertUserGame(ctx, tx, p)
		if err != nil {
			return err
		}
		res.UserGameID = ugID
		res.Created = created

		changes, err := mergePlatforms(ctx, tx, ugID, plats)
		if err != nil {
			return err
		}
		res.PlatformChanges = changes

		if err := clearWishlistOnAcquire(ctx, tx, ugID); err != nil {
			return fmt.Errorf("clear wishlist: %w", err)
		}
		if err := promoteIfHoursRose(ctx, tx, ugID, anyHoursIncreased(changes)); err != nil {
			return fmt.Errorf("promote if played: %w", err)
		}
		if len(p.Tags) > 0 {
			added, err := mergeTags(ctx, tx, ugID, p.UserID, p.Tags)
			if err != nil {
				return err
			}
			res.TagsAdded = added
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

func upsertUserGame(ctx context.Context, tx bun.IDB, p AcquireParams) (string, bool, error) {
	now := time.Now().UTC()
	id := uuid.NewString()
	if p.Mode == ModeUpsert {
		var row struct {
			ID    string `bun:"id"`
			IsNew bool   `bun:"is_new"`
		}
		err := tx.NewRaw(
			`INSERT INTO user_games (id, user_id, game_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT (user_id, game_id) DO UPDATE SET updated_at = now()
			 RETURNING id, (xmax = 0) AS is_new`,
			id, p.UserID, p.GameID, now, now,
		).Scan(ctx, &row)
		if err != nil {
			return "", false, fmt.Errorf("upsert user_game: %w", err)
		}
		return row.ID, row.IsNew, nil
	}
	if p.Mode == ModeImport {
		// Persist all caller-supplied meta + timestamps on a fresh insert; leave an
		// existing row (including its updated_at) fully intact on conflict. The
		// DO UPDATE self-assignment is a no-op value-wise but still emits a row, so
		// RETURNING surfaces the existing id and (xmax = 0) reports created-vs-merged.
		// play_status NOT NULL DEFAULT 'not_started': COALESCE so a nil pointer
		// lands on 'not_started' (which the promote-if-played guard keys off).
		createdAt := now
		if p.CreatedAt != nil {
			createdAt = p.CreatedAt.UTC()
		}
		updatedAt := now
		if p.UpdatedAt != nil {
			updatedAt = p.UpdatedAt.UTC()
		}
		var row struct {
			ID    string `bun:"id"`
			IsNew bool   `bun:"is_new"`
		}
		err := tx.NewRaw(
			`INSERT INTO user_games
			 (id, user_id, game_id, play_status, personal_rating, is_loved, personal_notes, is_wishlisted, created_at, updated_at)
			 VALUES (?, ?, ?, COALESCE(?, ?), ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (user_id, game_id) DO UPDATE SET updated_at = user_games.updated_at
			 RETURNING id, (xmax = 0) AS is_new`,
			id, p.UserID, p.GameID, p.PlayStatus, string(enum.PlayStatusNotStarted), p.PersonalRating, p.IsLoved, p.PersonalNotes, p.IsWishlisted, createdAt, updatedAt,
		).Scan(ctx, &row)
		if err != nil {
			return "", false, fmt.Errorf("import upsert user_game: %w", err)
		}
		return row.ID, row.IsNew, nil
	}
	// ModeCreate — persist all caller-supplied meta fields in the initial row.
	// play_status has a NOT NULL DEFAULT 'not_started'; use COALESCE so a nil
	// pointer falls through to the column default rather than violating the constraint.
	_, err := tx.NewRaw(
		`INSERT INTO user_games
		 (id, user_id, game_id, play_status, personal_rating, is_loved, personal_notes, is_wishlisted, created_at, updated_at)
		 VALUES (?, ?, ?, COALESCE(?, ?), ?, ?, ?, ?, ?, ?)`,
		id, p.UserID, p.GameID, p.PlayStatus, string(enum.PlayStatusNotStarted), p.PersonalRating, p.IsLoved, p.PersonalNotes, p.IsWishlisted, now, now,
	).Exec(ctx)
	if err != nil {
		if nexdb.IsUniqueViolation(err) {
			return "", false, apierror.New(apierror.GameInCollection).Wrap(ErrConflict)
		}
		return "", false, fmt.Errorf("insert user_game: %w", err)
	}
	return id, true, nil
}

// anyHoursIncreased reports whether the merge raised any platform's playtime.
func anyHoursIncreased(changes []PlatformChange) bool {
	for _, ch := range changes {
		if ch.HoursIncreased {
			return true
		}
	}
	return false
}

func mergePlatforms(ctx context.Context, tx bun.IDB, ugID string, ins []PlatformInput) ([]PlatformChange, error) {
	var changes []PlatformChange
	for _, in := range ins {
		ch, err := mergeOnePlatform(ctx, tx, ugID, in)
		if err != nil {
			return nil, err
		}
		changes = append(changes, ch)
	}
	return changes, nil
}

func mergeOnePlatform(ctx context.Context, tx bun.IDB, ugID string, in PlatformInput) (PlatformChange, error) {
	ownership := effectiveOwnership(in)
	available := true
	if in.IsAvailable != nil {
		available = *in.IsAvailable
	}
	ch := PlatformChange{Platform: deref(in.Platform), Storefront: deref(in.Storefront)}

	var existingID string
	var existingOwnership *enum.OwnershipStatus
	var existingHours *float64
	err := tx.NewRaw(
		`SELECT id, ownership_status, hours_played FROM user_game_platforms
		 WHERE user_game_id = ? AND platform = ? AND storefront = ?`,
		ugID, in.Platform, in.Storefront,
	).Scan(ctx, &existingID, &existingOwnership, &existingHours)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		ch.Created = true
		// Bind in.HoursPlayed (*float64) directly so nil → SQL NULL.
		// Do NOT use the coerced `hours` local here (nil → 0 is wrong for INSERT).
		// Bind in.AchievementsUnlocked / in.AchievementsTotal (*int) directly so nil → SQL NULL.
		_, err := tx.NewRaw(
			`INSERT INTO user_game_platforms
			 (id, user_game_id, platform, storefront, is_available, hours_played, ownership_status, external_game_id, acquired_date, sync_from_source, achievements_unlocked, achievements_total, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, now(), now())
			 ON CONFLICT (user_game_id, platform, storefront) DO NOTHING`,
			uuid.NewString(), ugID, in.Platform, in.Storefront, available, in.HoursPlayed, ownership, in.ExternalGameID, in.AcquiredDate, in.SyncFromSource, in.AchievementsUnlocked, in.AchievementsTotal,
		).Exec(ctx)
		if err != nil {
			return ch, fmt.Errorf("insert platform: %w", err)
		}
		ch.HoursIncreased = hoursRose(nil, in.HoursPlayed)
	case err != nil:
		return ch, fmt.Errorf("select existing platform: %w", err)
	default:
		finalOwnership := ownership
		existingRank := 0 // a NULL ownership ranks like an unknown one
		if existingOwnership != nil {
			finalOwnership = *existingOwnership
			existingRank = existingOwnership.Rank()
		}
		if ownership.Rank() > existingRank || syncLowers(in, existingOwnership, ownership) {
			ch.OwnershipChanged = true
			ch.OldOwnership = existingOwnership
			o := ownership
			ch.NewOwnership = &o
			finalOwnership = ownership
		}
		// UPDATE branch: a nil input or stored value counts as 0, and the
		// higher one is kept — the UPDATE always writes a concrete value.
		finalHours := max(hoursOrZero(in.HoursPlayed), hoursOrZero(existingHours))
		ch.HoursIncreased = hoursRose(existingHours, in.HoursPlayed)
		_, err := tx.NewRaw(
			`UPDATE user_game_platforms SET ownership_status = ?, hours_played = ?, external_game_id = COALESCE(?, external_game_id), achievements_unlocked = COALESCE(?, achievements_unlocked), achievements_total = COALESCE(?, achievements_total), updated_at = now() WHERE id = ?`,
			finalOwnership, finalHours, in.ExternalGameID, in.AchievementsUnlocked, in.AchievementsTotal, existingID,
		).Exec(ctx)
		if err != nil {
			return ch, fmt.Errorf("update platform: %w", err)
		}
	}
	return ch, nil
}

// AddPlatformParams is the parameter struct for AddPlatform.
type AddPlatformParams struct {
	UserID     string
	UserGameID string
	Platform   PlatformInput
}

// MoveParams is the parameter struct for MoveToLibrary.
type MoveParams struct {
	UserID     string
	UserGameID string
	Platforms  []PlatformInput
}

// AddPlatform verifies ownership, inserts the platform strictly (duplicate →
// ErrConflict), clears the wishlist flag, and promotes play status when the
// new Copy has hours above 0, all atomically.
func AddPlatform(ctx context.Context, db *bun.DB, p AddPlatformParams) (Result, error) {
	var res Result
	res.UserGameID = p.UserGameID
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := assertOwned(ctx, tx, p.UserGameID, p.UserID); err != nil {
			return err
		}
		plat, err := prepareNewPlatform(ctx, tx, p.Platform)
		if err != nil {
			return err
		}
		platID, err := insertPlatformStrict(ctx, tx, p.UserGameID, plat)
		if err != nil {
			return err
		}
		res.PlatformID = platID
		if err := clearWishlistOnAcquire(ctx, tx, p.UserGameID); err != nil {
			return fmt.Errorf("clear wishlist: %w", err)
		}
		return promoteIfHoursRose(ctx, tx, p.UserGameID, hoursRose(nil, plat.HoursPlayed))
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

// MoveToLibrary asserts the row exists and is_wishlisted, inserts each
// platform strictly (duplicate → ErrConflict), clears the wishlist flag, and
// promotes play status when a new Copy has hours above 0, all atomically.
func MoveToLibrary(ctx context.Context, db *bun.DB, p MoveParams) (Result, error) {
	var res Result
	res.UserGameID = p.UserGameID
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := assertWishlisted(ctx, tx, p.UserGameID, p.UserID); err != nil {
			return err
		}
		plats, err := prepareNewPlatforms(ctx, tx, p.Platforms)
		if err != nil {
			return err
		}
		played := false
		for _, plat := range plats {
			if _, err := insertPlatformStrict(ctx, tx, p.UserGameID, plat); err != nil {
				return err
			}
			played = played || hoursRose(nil, plat.HoursPlayed)
		}
		if err := clearWishlistOnAcquire(ctx, tx, p.UserGameID); err != nil {
			return fmt.Errorf("clear wishlist: %w", err)
		}
		return promoteIfHoursRose(ctx, tx, p.UserGameID, played)
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

// assertOwned returns ErrNotFound if the user_game row does not exist or is
// not owned by userID.
func assertOwned(ctx context.Context, tx bun.IDB, ugID, userID string) error {
	var x int
	err := tx.NewRaw(
		`SELECT 1 FROM user_games WHERE id = ? AND user_id = ?`, ugID, userID,
	).Scan(ctx, &x)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// assertWishlisted returns ErrNotFound if the row does not exist, ErrValidation
// if it exists but is not on the wishlist.
func assertWishlisted(ctx context.Context, tx bun.IDB, ugID, userID string) error {
	var wishlisted bool
	err := tx.NewRaw(
		`SELECT is_wishlisted FROM user_games WHERE id = ? AND user_id = ?`, ugID, userID,
	).Scan(ctx, &wishlisted)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !wishlisted {
		return fmt.Errorf("not on wishlist: %w", ErrValidation)
	}
	return nil
}

// insertPlatformStrict inserts a platform row without ON CONFLICT DO NOTHING,
// so a duplicate (user_game_id, platform, storefront) returns ErrConflict.
// Returns the new platform row ID.
func insertPlatformStrict(ctx context.Context, tx bun.IDB, ugID string, in PlatformInput) (string, error) {
	ownership := effectiveOwnership(in)
	available := true
	if in.IsAvailable != nil {
		available = *in.IsAvailable
	}
	id := uuid.NewString()
	_, err := tx.NewRaw(
		`INSERT INTO user_game_platforms
		 (id, user_game_id, platform, storefront, is_available, hours_played, ownership_status, external_game_id, acquired_date, sync_from_source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, false, now(), now())`,
		id, ugID, in.Platform, in.Storefront, available, in.HoursPlayed, ownership, in.ExternalGameID, in.AcquiredDate,
	).Exec(ctx)
	if err != nil {
		if nexdb.IsUniqueViolation(err) {
			return "", apierror.New(apierror.PlatformExists).Wrap(ErrConflict)
		}
		return "", fmt.Errorf("insert platform: %w", err)
	}
	return id, nil
}

// syncLowers reports whether a sync's ownership replaces a stored one of
// higher rank. These are the only lowerings a merge makes, and only a sync
// makes them: an import or a game added by hand does not speak for the
// storefront.
//   - owned to subscription (ADR 0018): a storefront cannot add a subscription
//     copy of a game the account paid for, so a stored owned it reports as a
//     subscription was imported wrongly.
//   - owned or subscription to no_longer_owned (ADR 0020): the account lost a
//     title that came with a lapsed subscription. Lowering owned covers a
//     PS Plus title stored owned before ADR 0018's rule corrected it.
//
// A stored borrowed or rented is never lowered.
func syncLowers(in PlatformInput, existing *enum.OwnershipStatus, incoming enum.OwnershipStatus) bool {
	if !in.SyncFromSource || existing == nil {
		return false
	}
	switch incoming {
	case enum.OwnershipSubscription:
		return *existing == enum.OwnershipOwned
	case enum.OwnershipNoLongerOwned:
		return *existing == enum.OwnershipOwned || *existing == enum.OwnershipSubscription
	default:
		return false
	}
}

// LowerLostSubscription sets the user's subscription Copies of gameID from
// storefront on platforms to no_longer_owned: the storefront stopped listing
// the last game that wrote them, so the account no longer has them. A Copy
// that is owned, borrowed or rented stays. Only a sync calls it, for the
// platforms no game the storefront still lists writes to (ADR 0026).
func LowerLostSubscription(ctx context.Context, db bun.IDB, userID string, gameID int32, storefront string, platforms []string) error {
	if len(platforms) == 0 {
		return nil
	}
	if _, err := db.NewRaw(
		`UPDATE user_game_platforms SET ownership_status = ?, updated_at = now()
		 WHERE user_game_id IN (SELECT id FROM user_games WHERE user_id = ? AND game_id = ?)
		   AND storefront = ? AND platform IN (?) AND ownership_status = ?`,
		enum.OwnershipNoLongerOwned, userID, gameID, storefront, bun.List(platforms), enum.OwnershipSubscription,
	).Exec(ctx); err != nil {
		return fmt.Errorf("lower lost subscription: %w", err)
	}
	return nil
}

// effectiveOwnership is the ownership status a platform row gets: the input's,
// or owned when the input leaves it unset or empty.
func effectiveOwnership(in PlatformInput) enum.OwnershipStatus {
	if in.OwnershipStatus != nil && *in.OwnershipStatus != "" {
		return *in.OwnershipStatus
	}
	return enum.OwnershipOwned
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// mergeTags resolves or creates each tag, links it to the game if it is not
// linked yet, and returns how many links it inserted (links the game already
// had are not counted).
func mergeTags(ctx context.Context, tx bun.IDB, ugID, userID string, tags []TagInput) (int, error) {
	added := 0
	for _, t := range normalizeTagInputs(tags) {
		tagID, err := ResolveOrCreateTag(ctx, tx, userID, t.Name, t.Color)
		if err != nil {
			return 0, err
		}
		res, err := tx.NewRaw(
			`INSERT INTO user_game_tags (id, user_game_id, tag_id, created_at)
			 VALUES (?, ?, ?, now())
			 ON CONFLICT (user_game_id, tag_id) DO NOTHING`,
			uuid.NewString(), ugID, tagID,
		).Exec(ctx)
		if err != nil {
			return 0, fmt.Errorf("merge tag link: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("merge tag link: %w", err)
		}
		added += int(n)
	}
	return added, nil
}
