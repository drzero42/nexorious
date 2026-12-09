package pool

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db"
)

var (
	// ErrNotFound means the pool does not exist or is not the user's.
	ErrNotFound = errors.New("pool: no such pool of the user")
	// ErrNameTaken means the user already has a pool with that name.
	ErrNameTaken = errors.New("pool: name in use")
	// ErrUserGameNotFound means the user game does not exist or is not the
	// user's.
	ErrUserGameNotFound = errors.New("pool: no such user game of the user")
	// ErrNotAllMembers means SetQueue listed an id that is not a member of
	// the pool.
	ErrNotAllMembers = errors.New("pool: not all ids are members")
)

// CheckError is a database error in a check an operation makes before it
// writes: that the pool, or the user game, is the user's. What names what was
// checked ("pool", "user game"). The API answers it as a failed read.
type CheckError struct {
	What string
	Err  error
}

func (e *CheckError) Error() string { return "check " + e.What + ": " + e.Err.Error() }

func (e *CheckError) Unwrap() error { return e.Err }

// Pool is a pool row as the operations return it. Filter is nil when the
// pool has no filter.
type Pool struct {
	ID        string          `bun:"id"`
	UserID    string          `bun:"user_id"`
	Name      string          `bun:"name"`
	Color     *string         `bun:"color"`
	Position  int             `bun:"position"`
	Filter    json.RawMessage `bun:"filter"`
	CreatedAt time.Time       `bun:"created_at"`
	UpdatedAt time.Time       `bun:"updated_at"`
}

const returningPool = `id, user_id, name, color, position, filter, created_at, updated_at`

// CreateParams holds the parameters for Create. Name is already validated by
// the caller; Filter is the raw filter as given (see NormalizeFilter).
type CreateParams struct {
	UserID string
	Name   string
	Color  *string
	Filter json.RawMessage
}

// Create inserts a pool after the user's last one. It returns a *FilterError
// for an invalid filter and ErrNameTaken when the name is in use.
func Create(ctx context.Context, idb bun.IDB, p CreateParams) (Pool, error) {
	filter, err := NormalizeFilter(p.Filter)
	if err != nil {
		return Pool{}, err
	}
	now := time.Now().UTC()
	var out Pool
	err = idb.NewRaw(`
		INSERT INTO pools (id, user_id, name, color, position, filter, created_at, updated_at)
		VALUES (?, ?, ?, ?, COALESCE((SELECT MAX(position)+1 FROM pools WHERE user_id = ?), 0), ?, ?, ?)
		RETURNING `+returningPool,
		uuid.NewString(), p.UserID, p.Name, p.Color, p.UserID, filter, now, now,
	).Scan(ctx, &out)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return Pool{}, ErrNameTaken
		}
		return Pool{}, fmt.Errorf("insert pool: %w", err)
	}
	return out, nil
}

// UpdateParams holds the parameters for Update. A nil Name leaves the name
// unchanged; SetColor and SetFilter say whether Color and Filter are written
// (a nil Color or Filter then clears it).
type UpdateParams struct {
	UserID    string
	PoolID    string
	Name      *string
	SetColor  bool
	Color     *string
	SetFilter bool
	Filter    json.RawMessage
}

// Update changes the given fields of the user's pool. It returns ErrNotFound,
// ErrNameTaken, or a *FilterError for an invalid filter.
func Update(ctx context.Context, idb bun.IDB, p UpdateParams) (Pool, error) {
	q := idb.NewUpdate().
		TableExpr("pools").
		Set("updated_at = ?", time.Now().UTC())
	if p.Name != nil {
		q = q.Set("name = ?", *p.Name)
	}
	if p.SetColor {
		q = q.Set("color = ?", p.Color)
	}
	if p.SetFilter {
		filter, err := NormalizeFilter(p.Filter)
		if err != nil {
			return Pool{}, err
		}
		q = q.Set("filter = ?", filter)
	}
	var out Pool
	err := q.
		Where("id = ? AND user_id = ?", p.PoolID, p.UserID).
		Returning(returningPool).
		Scan(ctx, &out)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Pool{}, ErrNotFound
		}
		if db.IsUniqueViolation(err) {
			return Pool{}, ErrNameTaken
		}
		return Pool{}, fmt.Errorf("update pool: %w", err)
	}
	return out, nil
}

// Delete deletes the user's pool and, by cascade, its memberships. It
// returns ErrNotFound when the pool is not the user's.
func Delete(ctx context.Context, idb bun.IDB, userID, poolID string) error {
	res, err := idb.NewRaw(`DELETE FROM pools WHERE id = ? AND user_id = ?`, poolID, userID).Exec(ctx)
	if err != nil {
		return fmt.Errorf("delete pool: %w", err)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete pool: rows affected: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// Reorder gives the user's pools contiguous positions in the order of ids, in
// one transaction. Ids that are not the user's pools are ignored; pools not
// listed keep their positions.
func Reorder(ctx context.Context, idb bun.IDB, userID string, ids []string) error {
	return idb.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx,
				`UPDATE pools SET position = ?, updated_at = now() WHERE id = ? AND user_id = ?`,
				i, id, userID,
			); err != nil {
				return fmt.Errorf("set position of pool %s: %w", id, err)
			}
		}
		return nil
	})
}

// assertOwned returns ErrNotFound unless the pool exists and is the user's,
// and a *CheckError when the check fails.
func assertOwned(ctx context.Context, idb bun.IDB, userID, poolID string) error {
	ok, err := idb.NewSelect().Table("pools").
		Where("id = ? AND user_id = ?", poolID, userID).Exists(ctx)
	if err != nil {
		return &CheckError{What: "pool", Err: err}
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
