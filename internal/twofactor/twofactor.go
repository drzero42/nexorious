// Package twofactor owns Two-factor sign-in (#2108, ADR 0021): the TOTP
// secret, the Recovery codes, the pending logins between the password and the
// code, and the block after wrong codes. It is the only writer of
// user_two_factor, recovery_codes and pending_logins (guard_test.go).
//
// Signing in: BeginLogin, called once the password is known to be right,
// issues the session of a user without Two-factor sign-in, and otherwise
// returns the token of a pending login. FinishLogin takes that token and a
// code and only then issues the session. A pending login lasts PendingLifetime
// and signs in once; a wrong code does not use it up. Whatever changes the
// user's password or disables the user calls VoidPendingLogins in the same
// transaction.
//
// Codes: an Authenticator code follows RFC 6238's defaults and is accepted one
// step early or late, never twice, nor after a code of a later step. A Recovery
// code works once. MaxWrongCodes wrong codes in a row, at sign-in and in the
// settings together, block every code of the user for BlockDuration; a correct
// code resets the count, and so does the end of a block. Codes entered to
// confirm a setup do not count, since nothing is on yet.
//
// Every operation that checks a code or changes the user's state locks the
// user's row first, so the count, the used codes and
// the pending logins hold under simultaneous attempts and across server
// instances. The caller's session is written in the same transaction: when it
// fails, no code is used up.
//
// The secret is encrypted with DB_ENCRYPTION_KEY; Recovery codes and tokens
// are random and stored as SHA-256. When the secret cannot be decrypted, a
// second factor is still asked for: Authenticator codes are wrong, while
// Recovery codes and Reset work.
package twofactor

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/auth"
	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/logging"
)

const (
	// PendingLifetime is how long a pending login waits for its code.
	PendingLifetime = 5 * time.Minute
	// MaxWrongCodes is the number of wrong codes in a row that blocks a user.
	MaxWrongCodes = 5
	// BlockDuration is how long that block lasts.
	BlockDuration = 15 * time.Minute

	recoveryCodeCount = 10
	// recoveryCodeLen is a Recovery code's length in base32 characters, 80
	// bits: too many to find from a stored hash.
	recoveryCodeLen = 16
)

var (
	// ErrWrongCode is a code that is neither a current Authenticator code nor
	// an unused Recovery code.
	ErrWrongCode = errors.New("twofactor: wrong code")
	// ErrNoPendingLogin is a token that is unknown, used, expired or voided.
	ErrNoPendingLogin = errors.New("twofactor: no such pending login")
	// ErrCredentialsChanged is a sign-in whose user was disabled, deleted or
	// got another password after the password was checked.
	ErrCredentialsChanged = errors.New("twofactor: credentials changed during sign-in")
	// ErrAlreadyOn, ErrNotOn and ErrNoSetup are operations that do not fit
	// the user's state.
	ErrAlreadyOn = errors.New("twofactor: already on")
	ErrNotOn     = errors.New("twofactor: not on")
	ErrNoSetup   = errors.New("twofactor: no setup to confirm")
)

// BlockedError refuses a code, right or wrong, during the block.
type BlockedError struct{ Wait time.Duration }

func (e *BlockedError) Error() string {
	return fmt.Sprintf("twofactor: blocked for %s", e.Wait)
}

// Service runs a user's own operations: signing in and the settings. Reset and
// the other package functions need no encryption key.
type Service struct {
	db  *bun.DB
	enc *crypto.Encrypter
	now func() time.Time
}

// New returns a Service.
func New(db *bun.DB, enc *crypto.Encrypter) *Service {
	return &Service{db: db, enc: enc, now: time.Now}
}

type user struct {
	Username     string `bun:"username"`
	PasswordHash string `bun:"password_hash"`
	IsActive     bool   `bun:"is_active"`
}

// lockUser locks the user's row until the transaction ends. A password change
// and a deactivation update the row, so they wait for it too.
func lockUser(ctx context.Context, tx bun.Tx, userID string) (user, error) {
	var u user
	err := tx.NewRaw(`SELECT username, password_hash, is_active FROM users WHERE id = ? FOR NO KEY UPDATE`, userID).Scan(ctx, &u)
	if err != nil {
		return u, fmt.Errorf("twofactor: lock user: %w", err)
	}
	return u, nil
}

// inUserTx runs do in a transaction that holds the user's row. do returns
// refusal for an answer that must still commit (a counted wrong code), and err
// to roll back.
func (s *Service) inUserTx(ctx context.Context, userID string, do func(ctx context.Context, tx bun.Tx, u user) (refusal, err error)) error {
	var refusal error
	err := s.db.RunInTx(context.WithoutCancel(ctx), nil, func(ctx context.Context, tx bun.Tx) error {
		u, err := lockUser(ctx, tx, userID)
		if err != nil {
			return err
		}
		refusal, err = do(ctx, tx, u)
		return err
	})
	if err != nil {
		return err
	}
	return refusal
}

// IsOn reports whether the user has Two-factor sign-in on.
func IsOn(ctx context.Context, db bun.IDB, userID string) (bool, error) {
	var on bool
	err := db.NewRaw(`SELECT EXISTS (SELECT 1 FROM user_two_factor WHERE user_id = ? AND confirmed_at IS NOT NULL)`, userID).Scan(ctx, &on)
	if err != nil {
		return false, fmt.Errorf("twofactor: is on: %w", err)
	}
	return on, nil
}

// UsersOn returns the ids of the users with Two-factor sign-in on.
func UsersOn(ctx context.Context, db bun.IDB) (map[string]bool, error) {
	var ids []string
	if err := db.NewRaw(`SELECT user_id FROM user_two_factor WHERE confirmed_at IS NOT NULL`).Scan(ctx, &ids); err != nil {
		return nil, fmt.Errorf("twofactor: users on: %w", err)
	}
	on := make(map[string]bool, len(ids))
	for _, id := range ids {
		on[id] = true
	}
	return on, nil
}

// BeginLogin goes on with a sign-in whose password matched passwordHash. For a
// user without Two-factor sign-in it calls issue to write the session and
// returns no token. Otherwise it returns the token of a new pending login.
func (s *Service) BeginLogin(ctx context.Context, userID, passwordHash string, issue func(ctx context.Context, tx bun.Tx) error) (string, error) {
	token := ""
	err := s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, u user) (error, error) {
		if !u.IsActive || u.PasswordHash != passwordHash {
			return ErrCredentialsChanged, nil
		}
		on, err := IsOn(ctx, tx, userID)
		if err != nil {
			return nil, err
		}
		if !on {
			return nil, issue(ctx, tx)
		}
		token = rand.Text()
		if _, err := tx.NewRaw(
			`INSERT INTO pending_logins (token_hash, user_id, expires_at) VALUES (?, ?, now() + ? * interval '1 second')`,
			auth.HashToken(token), userID, PendingLifetime.Seconds(),
		).Exec(ctx); err != nil {
			return nil, fmt.Errorf("twofactor: insert pending login: %w", err)
		}
		return nil, nil
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrCredentialsChanged
	}
	if err != nil {
		return "", err
	}
	return token, nil
}

// pendingLogin is the user a live pending login belongs to.
func pendingLogin(ctx context.Context, db bun.IDB, token string) (userID, username string, err error) {
	err = db.NewRaw(`
		SELECT u.id, u.username FROM pending_logins p JOIN users u ON u.id = p.user_id
		WHERE p.token_hash = ? AND p.expires_at > clock_timestamp()`, auth.HashToken(token)).Scan(ctx, &userID, &username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNoPendingLogin
	}
	if err != nil {
		return "", "", fmt.Errorf("twofactor: find pending login: %w", err)
	}
	return userID, username, nil
}

// PendingLoginUsername returns the username a pending login is for, or
// ErrNoPendingLogin.
func (s *Service) PendingLoginUsername(ctx context.Context, token string) (string, error) {
	_, username, err := pendingLogin(ctx, s.db, token)
	return username, err
}

// FinishLogin checks the code of a pending login and, when it is right, uses
// the pending login up and calls issue to write the session. It refuses with
// ErrNoPendingLogin, ErrWrongCode or a *BlockedError.
func (s *Service) FinishLogin(ctx context.Context, token, code string, issue func(ctx context.Context, tx bun.Tx, userID string) error) error {
	userID, _, err := pendingLogin(ctx, s.db, token)
	if err != nil {
		return err
	}
	err = s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, _ user) (error, error) {
		// Another attempt may have used or voided it before the lock.
		if _, _, err := pendingLogin(ctx, tx, token); err != nil {
			return nil, err
		}
		if refusal, err := s.checkCode(ctx, tx, userID, code); refusal != nil || err != nil {
			return refusal, err
		}
		if _, err := tx.NewRaw(`DELETE FROM pending_logins WHERE token_hash = ?`, auth.HashToken(token)).Exec(ctx); err != nil {
			return nil, fmt.Errorf("twofactor: use up pending login: %w", err)
		}
		return nil, issue(ctx, tx, userID)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoPendingLogin // the user was deleted meanwhile
	}
	return err
}

// checkCode checks an Authenticator code or a Recovery code of a user with
// Two-factor sign-in on, and counts it. The caller holds the user's row.
func (s *Service) checkCode(ctx context.Context, tx bun.Tx, userID, code string) (refusal, err error) {
	var st struct {
		EncryptedSecret string  `bun:"encrypted_secret"`
		LastUsedStep    int64   `bun:"last_used_step"`
		WrongCodes      int     `bun:"wrong_codes"`
		BlockedFor      float64 `bun:"blocked_for"`
	}
	// clock_timestamp, not now(): the transaction may have waited for the lock.
	err = tx.NewRaw(`
		SELECT encrypted_secret, last_used_step, wrong_codes,
			COALESCE(EXTRACT(EPOCH FROM blocked_until - clock_timestamp()), 0)::float8 AS blocked_for
		FROM user_two_factor WHERE user_id = ? AND confirmed_at IS NOT NULL`, userID).Scan(ctx, &st)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotOn, nil
	}
	if err != nil {
		return nil, fmt.Errorf("twofactor: load: %w", err)
	}
	if st.BlockedFor > 0 {
		return &BlockedError{Wait: time.Duration(st.BlockedFor * float64(time.Second))}, nil
	}

	usedStep, ok := st.LastUsedStep, false
	if code = normalize(code); isAuthenticatorCode(code) {
		n, match, err := s.matchEncrypted(st.EncryptedSecret, code, st.LastUsedStep)
		if err != nil {
			slog.ErrorContext(ctx, "two-factor: the secret cannot be decrypted; Authenticator codes fail until it is reset",
				logging.KeyErr, err, logging.Cat(logging.CategoryAuth))
		} else if match {
			usedStep, ok = n, true
		}
	} else {
		res, err := tx.NewRaw(`DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID, auth.HashToken(code)).Exec(ctx)
		if err != nil {
			return nil, fmt.Errorf("twofactor: use recovery code: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("twofactor: use recovery code: %w", err)
		}
		ok = n == 1
	}

	wrong := 0
	if !ok {
		wrong = st.WrongCodes + 1
		refusal = ErrWrongCode
	}
	block := wrong >= MaxWrongCodes
	if block {
		wrong = 0 // counting starts over when the block ends
	}
	if _, err := tx.NewRaw(`
		UPDATE user_two_factor SET last_used_step = ?, wrong_codes = ?,
			blocked_until = CASE WHEN ? THEN clock_timestamp() + ? * interval '1 second' END
		WHERE user_id = ?`, usedStep, wrong, block, BlockDuration.Seconds(), userID).Exec(ctx); err != nil {
		return nil, fmt.Errorf("twofactor: count code: %w", err)
	}
	return refusal, nil
}

// normalize drops the separators a code is typed with and its case.
func normalize(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\t", "").Replace(strings.TrimSpace(code)))
}

func isAuthenticatorCode(code string) bool {
	return len(code) == 6 && strings.Trim(code, "0123456789") == ""
}

// matchEncrypted is matchStep for a stored secret, now.
func (s *Service) matchEncrypted(encrypted, code string, lastUsed int64) (int64, bool, error) {
	secret, err := s.enc.Decrypt(encrypted)
	if err != nil {
		return 0, false, fmt.Errorf("twofactor: decrypt secret: %w", err)
	}
	return matchStep(string(secret), code, s.now(), lastUsed)
}

// Setup is what an authenticator app needs: the secret, and the URI holding it
// that the QR code shows.
type Setup struct {
	Secret string
	URI    string
}

// StartSetup stores a new secret for the user and returns it. It replaces a
// setup not confirmed yet, and refuses with ErrAlreadyOn. Nothing is on until
// Confirm.
func (s *Service) StartSetup(ctx context.Context, userID string) (Setup, error) {
	raw := make([]byte, secretLen)
	if _, err := rand.Read(raw); err != nil {
		return Setup{}, fmt.Errorf("twofactor: secret: %w", err)
	}
	secret := secretEncoding.EncodeToString(raw)
	encrypted, err := s.enc.Encrypt([]byte(secret))
	if err != nil {
		return Setup{}, fmt.Errorf("twofactor: encrypt secret: %w", err)
	}
	var setup Setup
	err = s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, u user) (error, error) {
		on, err := IsOn(ctx, tx, userID)
		if err != nil {
			return nil, err
		}
		if on {
			return ErrAlreadyOn, nil
		}
		if _, err := tx.NewRaw(`
			INSERT INTO user_two_factor (user_id, encrypted_secret) VALUES (?, ?)
			ON CONFLICT (user_id) DO UPDATE SET encrypted_secret = EXCLUDED.encrypted_secret, created_at = now()`,
			userID, encrypted).Exec(ctx); err != nil {
			return nil, fmt.Errorf("twofactor: store secret: %w", err)
		}
		setup = Setup{Secret: secret, URI: setupURI(u.Username, secret)}
		return nil, nil
	})
	return setup, err
}

// Confirm turns Two-factor sign-in on when code is a current Authenticator code
// of the setup's secret, runs also in the same transaction, and returns the
// Recovery codes. It refuses with ErrNoSetup or ErrWrongCode.
func (s *Service) Confirm(ctx context.Context, userID, code string, also func(ctx context.Context, tx bun.Tx) error) ([]string, error) {
	var codes []string
	err := s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, _ user) (error, error) {
		var encrypted string
		err := tx.NewRaw(`SELECT encrypted_secret FROM user_two_factor WHERE user_id = ? AND confirmed_at IS NULL`, userID).Scan(ctx, &encrypted)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoSetup, nil
		}
		if err != nil {
			return nil, fmt.Errorf("twofactor: load setup: %w", err)
		}
		used, ok, err := s.matchEncrypted(encrypted, normalize(code), 0)
		if err != nil {
			return nil, err
		}
		if !ok {
			return ErrWrongCode, nil
		}
		if _, err := tx.NewRaw(`UPDATE user_two_factor SET confirmed_at = now(), last_used_step = ? WHERE user_id = ?`, used, userID).Exec(ctx); err != nil {
			return nil, fmt.Errorf("twofactor: confirm: %w", err)
		}
		if codes, err = replaceRecoveryCodes(ctx, tx, userID); err != nil {
			return nil, err
		}
		return nil, also(ctx, tx)
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// replaceRecoveryCodes stores new Recovery codes instead of the user's old
// ones and returns them.
func replaceRecoveryCodes(ctx context.Context, tx bun.Tx, userID string) ([]string, error) {
	if _, err := tx.NewRaw(`DELETE FROM recovery_codes WHERE user_id = ?`, userID).Exec(ctx); err != nil {
		return nil, fmt.Errorf("twofactor: delete recovery codes: %w", err)
	}
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		c := rand.Text()[:recoveryCodeLen]
		if _, err := tx.NewRaw(`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID, auth.HashToken(c)).Exec(ctx); err != nil {
			return nil, fmt.Errorf("twofactor: insert recovery code: %w", err)
		}
		codes[i] = c[:4] + "-" + c[4:8] + "-" + c[8:12] + "-" + c[12:]
	}
	return codes, nil
}

// TurnOff turns Two-factor sign-in off for a user who has a code. It refuses
// with ErrNotOn, ErrWrongCode or a *BlockedError.
func (s *Service) TurnOff(ctx context.Context, userID, code string) error {
	return s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, _ user) (error, error) {
		if refusal, err := s.checkCode(ctx, tx, userID, code); refusal != nil || err != nil {
			return refusal, err
		}
		return nil, remove(ctx, tx, userID)
	})
}

// NewRecoveryCodes replaces the user's Recovery codes and returns the new
// ones. It refuses as TurnOff does.
func (s *Service) NewRecoveryCodes(ctx context.Context, userID, code string) ([]string, error) {
	var codes []string
	err := s.inUserTx(ctx, userID, func(ctx context.Context, tx bun.Tx, _ user) (error, error) {
		refusal, err := s.checkCode(ctx, tx, userID, code)
		if refusal != nil || err != nil {
			return refusal, err
		}
		codes, err = replaceRecoveryCodes(ctx, tx, userID)
		return nil, err
	})
	return codes, err
}

// remove deletes everything Two-factor sign-in stores for the user.
func remove(ctx context.Context, tx bun.Tx, userID string) error {
	if _, err := tx.NewRaw(`DELETE FROM user_two_factor WHERE user_id = ?`, userID).Exec(ctx); err != nil {
		return fmt.Errorf("twofactor: remove: %w", err)
	}
	if _, err := tx.NewRaw(`DELETE FROM recovery_codes WHERE user_id = ?`, userID).Exec(ctx); err != nil {
		return fmt.Errorf("twofactor: remove recovery codes: %w", err)
	}
	return VoidPendingLogins(ctx, tx, userID)
}

// Reset turns Two-factor sign-in off without a code and signs the user out
// everywhere: the way back in for a user who lost both the authenticator and
// the Recovery codes. It reports whether it was on, and changes nothing when
// it was not. It needs no encryption key.
func Reset(ctx context.Context, db bun.IDB, userID string) (bool, error) {
	on := false
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		var err error
		if on, err = IsOn(ctx, tx, userID); err != nil || !on {
			return err
		}
		if err := remove(ctx, tx, userID); err != nil {
			return err
		}
		if _, err := tx.NewRaw(`DELETE FROM user_sessions WHERE user_id = ?`, userID).Exec(ctx); err != nil {
			return fmt.Errorf("twofactor: sign out: %w", err)
		}
		return nil
	})
	return on, err
}

// VoidPendingLogins ends the user's sign-ins that wait for a code. Call it in
// the transaction that changes the password or disables the user, after the
// update of the users row.
func VoidPendingLogins(ctx context.Context, db bun.IDB, userID string) error {
	if _, err := db.NewRaw(`DELETE FROM pending_logins WHERE user_id = ?`, userID).Exec(ctx); err != nil {
		return fmt.Errorf("twofactor: void pending logins: %w", err)
	}
	return nil
}

// DeleteExpired deletes the pending logins whose time has passed and returns
// how many it deleted.
func DeleteExpired(ctx context.Context, db bun.IDB) (int64, error) {
	res, err := db.NewRaw(`DELETE FROM pending_logins WHERE expires_at <= now()`).Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("twofactor: delete expired: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("twofactor: delete expired: %w", err)
	}
	return n, nil
}
