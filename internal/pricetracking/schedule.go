package pricetracking

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"

	"github.com/drzero42/nexorious/internal/enum"
)

// Schedule is how often a user's prices are checked.
type Schedule struct {
	UserID    string             `bun:"user_id"`
	Frequency enum.SyncFrequency `bun:"frequency"`
}

// Schedules returns the Schedule of every active user with a Listing to check,
// but not of those who check only by hand. Switched off, there are none.
func Schedules(ctx context.Context, db bun.IDB) ([]Schedule, error) {
	var out []Schedule
	if err := db.NewRaw(
		`SELECT u.id AS user_id, COALESCE(d.frequency, ?) AS frequency FROM users u
		 LEFT JOIN price_tracking_defaults d ON d.user_id = u.id
		 WHERE `+isOn+` AND u.is_active AND COALESCE(d.frequency, ?) <> ? AND EXISTS (
		   SELECT 1 FROM price_listings l JOIN user_games ug ON ug.id = l.user_game_id
		   WHERE ug.user_id = u.id AND l.state IS DISTINCT FROM ? AND `+mayAsk+`)
		 ORDER BY u.id`,
		defaultFrequency, defaultFrequency, enum.SyncManual, enum.ListingGone, pgdialect.Array(optIn),
	).Scan(ctx, &out); err != nil {
		return nil, fmt.Errorf("load price check schedules: %w", err)
	}
	return out, nil
}

// SellersToCheck returns the names of the Sellers the user has a Listing at
// that Check looks up, none when price tracking is switched off.
func SellersToCheck(ctx context.Context, db bun.IDB, userID string) ([]string, error) {
	var out []string
	if err := db.NewRaw(
		`SELECT DISTINCT l.seller FROM price_listings l JOIN user_games ug ON ug.id = l.user_game_id
		 WHERE `+isOn+` AND ug.user_id = ? AND l.state IS DISTINCT FROM ? AND `+mayAsk+` ORDER BY l.seller`,
		userID, enum.ListingGone, pgdialect.Array(optIn),
	).Scan(ctx, &out); err != nil {
		return nil, fmt.Errorf("load sellers to check: %w", err)
	}
	return out, nil
}

// TracksAny reports whether the user tracks a game.
func TracksAny(ctx context.Context, db bun.IDB, userID string) (bool, error) {
	var tracks bool
	if err := db.NewRaw(
		`SELECT EXISTS (SELECT 1 FROM price_targets t JOIN user_games ug ON ug.id = t.user_game_id WHERE ug.user_id = ?)`, userID,
	).Scan(ctx, &tracks); err != nil {
		return false, fmt.Errorf("look for tracked games: %w", err)
	}
	return tracks, nil
}

// RecordAnswer records whether a Seller answered the user's Price check, and
// reports whether that is news: it stopped answering, or answers again.
func RecordAnswer(ctx context.Context, tx bun.Tx, userID, sellerName string, answered bool) (news bool, err error) {
	query := `INSERT INTO price_seller_outages (user_id, seller) VALUES (?, ?) ON CONFLICT DO NOTHING`
	if answered {
		query = `DELETE FROM price_seller_outages WHERE user_id = ? AND seller = ?`
	}
	res, err := tx.NewRaw(query, userID, sellerName).Exec(ctx)
	if err != nil {
		return false, fmt.Errorf("record the seller's answer: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("record the seller's answer: %w", err)
	}
	return n > 0, nil
}
