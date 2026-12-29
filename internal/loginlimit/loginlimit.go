// Package loginlimit limits failed logins (#1753). It is the only writer of
// login_failures (guard_test.go).
//
// Failed logins are counted per client address and per submitted username,
// each over a Window that starts at the first failure. Once an address has
// MaxPerAddress failures in its window, or a username MaxPerUsername, every
// login for it is refused until the window has passed, a correct password
// included. Only failures count: a successful login resets nothing. The numbers
// are fixed, with no setting.
//
// Both steps of signing in count: a wrong password, and a wrong code when
// Two-factor sign-in is on (internal/twofactor), under the same username.
//
// An attempt is counted as a failure before its password or code is checked (Begin),
// in one statement per attempt, so attempts made at the same time cannot pass
// the limit together. An attempt that turns out not to be a wrong password
// or code is taken back (Forgive), and so is one that is refused.
//
// The username is counted as submitted, whether or not such a user exists, so
// a refusal does not tell which usernames exist. It is stored as its SHA-256,
// since what is typed into the username field is sometimes a password.
//
// The counts live in the database, so they hold across several server
// instances and a restart. DeleteExpired removes the counts whose window has
// passed.
package loginlimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"time"

	"github.com/uptrace/bun"
)

const (
	// Window is how long failures are counted from the first one, and so how
	// long a block lasts.
	Window = 15 * time.Minute
	// MaxPerAddress is the number of failures that blocks a client address.
	MaxPerAddress = 20
	// MaxPerUsername is the number of failures that blocks a username.
	MaxPerUsername = 50
)

const (
	kindAddress  = "address"
	kindUsername = "username"
)

func usernameKey(username string) string {
	sum := sha256.Sum256([]byte(username))
	return hex.EncodeToString(sum[:])
}

// windowSeconds is Window as the SQL parameter the queries take.
var windowSeconds = Window.Seconds()

// Begin counts a login attempt from addr for username as a failure, before its
// password or code is checked. When that takes the address or the username past its
// limit, the attempt is refused: Begin takes the count back and returns how
// long to wait, the time until the later of the two blocks ends. Otherwise it
// returns zero, and the caller calls Forgive unless the password or code is wrong.
func Begin(ctx context.Context, db bun.IDB, addr, username string) (time.Duration, error) {
	var rows []struct {
		Kind     string  `bun:"kind"`
		Failures int     `bun:"failures"`
		Left     float64 `bun:"left"`
	}
	// A count whose window has passed starts over at one. The address row
	// comes first in every statement, so two attempts lock the rows in the
	// same order.
	err := db.NewRaw(`
		INSERT INTO login_failures (kind, key, window_start, failures)
		VALUES (?, ?, now(), 1), (?, ?, now(), 1)
		ON CONFLICT (kind, key) DO UPDATE SET
			failures = CASE WHEN login_failures.window_start <= now() - ? * interval '1 second'
				THEN 1 ELSE login_failures.failures + 1 END,
			window_start = CASE WHEN login_failures.window_start <= now() - ? * interval '1 second'
				THEN now() ELSE login_failures.window_start END
		RETURNING kind, failures,
			EXTRACT(EPOCH FROM window_start + ? * interval '1 second' - now())::float8 AS left`,
		kindAddress, addr, kindUsername, usernameKey(username),
		windowSeconds, windowSeconds, windowSeconds,
	).Scan(ctx, &rows)
	if err != nil {
		return 0, fmt.Errorf("loginlimit: begin: %w", err)
	}
	blocked := false
	var longest float64
	for _, r := range rows {
		limit := MaxPerAddress
		if r.Kind == kindUsername {
			limit = MaxPerUsername
		}
		if r.Failures > limit {
			blocked = true
			longest = math.Max(longest, r.Left)
		}
	}
	if !blocked {
		return 0, nil
	}
	if err := Forgive(context.WithoutCancel(ctx), db, addr, username); err != nil {
		return 0, err
	}
	// A block refuses for at least a second, even at the end of its window.
	return max(time.Duration(longest*float64(time.Second)), time.Second), nil
}

// Forgive takes back the count Begin made for an attempt from addr for
// username that was refused or did not fail.
func Forgive(ctx context.Context, db bun.IDB, addr, username string) error {
	// One statement per row: each locks one row, so none waits on another
	// while holding a lock Begin needs.
	for _, k := range [][2]string{{kindAddress, addr}, {kindUsername, usernameKey(username)}} {
		if _, err := db.NewRaw(
			`UPDATE login_failures SET failures = failures - 1 WHERE kind = ? AND key = ? AND failures > 0`,
			k[0], k[1],
		).Exec(ctx); err != nil {
			return fmt.Errorf("loginlimit: forgive: %w", err)
		}
	}
	return nil
}

// DeleteExpired deletes the counts whose window has passed and returns how
// many it deleted.
func DeleteExpired(ctx context.Context, db bun.IDB) (int64, error) {
	res, err := db.NewRaw(
		`DELETE FROM login_failures WHERE window_start <= now() - ? * interval '1 second'`,
		windowSeconds,
	).Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("loginlimit: delete expired: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("loginlimit: delete expired: %w", err)
	}
	return n, nil
}
