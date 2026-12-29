package usergame

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/apierror"
	nexdb "github.com/drzero42/nexorious/internal/db"
)

// UpdatePlatformParams is the parameter struct for UpdatePlatform.
type UpdatePlatformParams struct {
	UserID     string
	UserGameID string
	PlatformID string
	Fields     PlatformInput
}

// RemovePlatformParams is the parameter struct for RemovePlatform.
type RemovePlatformParams struct {
	UserID     string
	UserGameID string
	PlatformID string
}

// UpdatePlatform verifies ownership, applies a PATCH-style partial update to
// the named Copy, then promotes the game when the update raised the Copy's
// hours; lowering them or saving the same value keeps a Not Started the user
// chose (#2051). A Copy that is not on the user game is apierror.CopyNotFound
// wrapping ErrNotFound.
//
// Nil and empty platform, storefront and ownership status are all "not
// provided" and leave the column unchanged (#1493, #1501); writing an empty
// string would fail the foreign keys. ClearStorefront sets the storefront to NULL.
func UpdatePlatform(ctx context.Context, db *bun.DB, p UpdatePlatformParams) error {
	p.Fields.Platform = emptyToNil(p.Fields.Platform)
	p.Fields.Storefront = emptyToNil(p.Fields.Storefront)
	p.Fields.OwnershipStatus = emptyToNil(p.Fields.OwnershipStatus)
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := assertOwned(ctx, tx, p.UserGameID, p.UserID); err != nil {
			return err
		}
		if err := validatePlatformRef(ctx, tx, p.Fields.Platform, p.Fields.Storefront); err != nil {
			return err
		}

		rose := false
		if p.Fields.HoursPlayed != nil {
			stored, err := lockCopyHours(ctx, tx, p.UserGameID, p.PlatformID)
			if err != nil {
				return err
			}
			rose = hoursRose(stored, p.Fields.HoursPlayed)
		}

		// Build a dynamic SET clause from the non-nil fields.
		q := tx.NewUpdate().TableExpr("user_game_platforms").
			Where("id = ?", p.PlatformID).
			Where("user_game_id = ?", p.UserGameID).
			Set("updated_at = now()")

		if p.Fields.Platform != nil {
			q = q.Set("platform = ?", *p.Fields.Platform)
		}
		if p.Fields.ClearStorefront {
			q = q.Set("storefront = NULL")
		} else if p.Fields.Storefront != nil {
			q = q.Set("storefront = ?", *p.Fields.Storefront)
		}
		if p.Fields.IsAvailable != nil {
			q = q.Set("is_available = ?", *p.Fields.IsAvailable)
		}
		if p.Fields.HoursPlayed != nil {
			q = q.Set("hours_played = ?", *p.Fields.HoursPlayed)
		}
		if p.Fields.OwnershipStatus != nil {
			q = q.Set("ownership_status = ?", *p.Fields.OwnershipStatus)
		}
		if p.Fields.ClearAcquiredDate {
			q = q.Set("acquired_date = NULL")
		} else if p.Fields.AcquiredDate != nil {
			q = q.Set("acquired_date = ?", *p.Fields.AcquiredDate)
		}
		if p.Fields.ExternalGameID != nil {
			q = q.Set("external_game_id = ?", *p.Fields.ExternalGameID)
		}
		// sync_from_source is intentionally never updated here.

		result, err := q.Exec(ctx)
		if err != nil {
			if nexdb.IsUniqueViolation(err) {
				return apierror.New(apierror.PlatformStorefrontExists).Wrap(ErrConflict)
			}
			return fmt.Errorf("update platform: %w", err)
		}
		rows, _ := result.RowsAffected() //nolint:errcheck // RowsAffected never errors for the pgdriver; count is advisory
		if rows == 0 {
			return apierror.New(apierror.CopyNotFound).Wrap(ErrNotFound)
		}

		return promoteIfHoursRose(ctx, tx, p.UserGameID, rose)
	})
}

// lockCopyHours returns the Copy's hours played (nil when NULL), locking its
// row for the rest of the transaction. A Copy that is not on the user game is
// apierror.CopyNotFound wrapping ErrNotFound.
func lockCopyHours(ctx context.Context, tx bun.IDB, ugID, platformID string) (*float64, error) {
	var hours *float64
	err := tx.NewRaw(
		`SELECT hours_played FROM user_game_platforms WHERE id = ? AND user_game_id = ? FOR UPDATE`,
		platformID, ugID,
	).Scan(ctx, &hours)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apierror.New(apierror.CopyNotFound).Wrap(ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("select platform hours: %w", err)
	}
	return hours, nil
}

// emptyToNil treats a pointer to an empty string as "not provided".
func emptyToNil[T ~string](v *T) *T {
	if v != nil && *v == "" {
		return nil
	}
	return v
}

// RemovePlatform verifies ownership and deletes the named Copy. A Copy
// that is not on the user game is apierror.CopyNotFound wrapping ErrNotFound.
func RemovePlatform(ctx context.Context, db *bun.DB, p RemovePlatformParams) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := assertOwned(ctx, tx, p.UserGameID, p.UserID); err != nil {
			return err
		}

		result, err := tx.NewDelete().TableExpr("user_game_platforms").
			Where("id = ?", p.PlatformID).
			Where("user_game_id = ?", p.UserGameID).
			Exec(ctx)
		if err != nil {
			return fmt.Errorf("delete platform: %w", err)
		}
		rows, _ := result.RowsAffected() //nolint:errcheck // RowsAffected never errors for the pgdriver; count is advisory
		if rows == 0 {
			return apierror.New(apierror.CopyNotFound).Wrap(ErrNotFound)
		}
		return nil
	})
}

// prepareNewPlatforms runs prepareNewPlatform on every input, returning a
// copy so the caller's slice is left as it was.
func prepareNewPlatforms(ctx context.Context, tx bun.IDB, ins []PlatformInput) ([]PlatformInput, error) {
	out := make([]PlatformInput, len(ins))
	for i, in := range ins {
		prepared, err := prepareNewPlatform(ctx, tx, in)
		if err != nil {
			return nil, err
		}
		out[i] = prepared
	}
	return out, nil
}

// prepareNewPlatform readies a platform input for insert (#1501). An empty
// storefront means no storefront (NULL); a missing or empty platform is
// ErrUnprocessable, since the column is NOT NULL. The slugs are then checked
// by validatePlatformRef. Without this, an empty slug reaches the insert and
// fails the foreign key as a 500.
func prepareNewPlatform(ctx context.Context, tx bun.IDB, in PlatformInput) (PlatformInput, error) {
	in.Storefront = emptyToNil(in.Storefront)
	if emptyToNil(in.Platform) == nil {
		return in, apierror.New(apierror.PlatformRequired).Wrap(ErrUnprocessable)
	}
	if err := validatePlatformRef(ctx, tx, in.Platform, in.Storefront); err != nil {
		return in, err
	}
	return in, nil
}

// validatePlatformRef checks that the platform (when supplied) and storefront
// (optional) slugs exist in the reference tables, returning ErrUnprocessable
// naming the offending value. This converts a would-be foreign-key violation
// (SQLSTATE 23503) into an actionable 422 for every caller (REST, sync, import).
// Empty/nil values are skipped: UpdatePlatform treats them as "not provided"
// and prepareNewPlatform rejects a missing platform before calling this.
func validatePlatformRef(ctx context.Context, tx bun.IDB, platform, storefront *string) error {
	if platform != nil && *platform != "" {
		ok, err := refExists(ctx, tx, "platforms", *platform)
		if err != nil {
			return fmt.Errorf("check platform slug: %w", err)
		}
		if !ok {
			return apierror.New(apierror.UnknownPlatform, apierror.P("platform", strconv.Quote(*platform))).Wrap(ErrUnprocessable)
		}
	}
	if storefront != nil && *storefront != "" {
		ok, err := refExists(ctx, tx, "storefronts", *storefront)
		if err != nil {
			return fmt.Errorf("check storefront slug: %w", err)
		}
		if !ok {
			return apierror.New(apierror.UnknownStorefront, apierror.P("storefront", strconv.Quote(*storefront))).Wrap(ErrUnprocessable)
		}
	}
	return nil
}

// refExists reports whether a row with the given name exists in a reference
// table. The table name is always a fixed internal literal, never user input.
func refExists(ctx context.Context, tx bun.IDB, table, name string) (bool, error) {
	return tx.NewSelect().Table(table).Where("name = ?", name).Exists(ctx)
}

// RemoveStorefrontPlatforms deletes every user_game_platforms row on the given
// storefront across all of the user's games: the platform half of a storefront
// sync reset. It matches by storefront, not by external-game link, so it also
// removes rows on that storefront the user added by hand; rows with a NULL
// storefront are never matched. Accepts bun.IDB so the reset runs it inside the
// same transaction that deletes the storefront's external_games.
func RemoveStorefrontPlatforms(ctx context.Context, db bun.IDB, userID, storefront string) error {
	_, err := db.NewDelete().
		TableExpr("user_game_platforms").
		Where("storefront = ?", storefront).
		Where("user_game_id IN (SELECT id FROM user_games WHERE user_id = ?)", userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("remove storefront platforms: %w", err)
	}
	return nil
}
