package auth

import "errors"

// BcryptCost is the bcrypt cost factor used for every password hash in the
// application. It lives here so the API handlers and the reset-password CLI
// command share one source of truth.
//
// It is a var (not a const) solely so tests can lower it to bcrypt.MinCost in
// their TestMain — hashing at cost 12 hundreds of times dominates the test
// suite's runtime. Production code never reassigns it.
var BcryptCost = 12

// Password length limits, in bytes: bcrypt hashes bytes and GenerateFromPassword
// refuses more than 72 of them, so a longer password can only fail later. The
// limits live here so every path that sets a password reads the same numbers.
const (
	MinPasswordLen = 8
	MaxPasswordLen = 72
)

// ErrPasswordTooShort and ErrPasswordTooLong are what CheckPasswordLen returns.
var (
	ErrPasswordTooShort = errors.New("password is shorter than the minimum")
	ErrPasswordTooLong  = errors.New("password is longer than bcrypt accepts")
)

// CheckPasswordLen reports whether password fits bcrypt's byte limits. It counts
// bytes, not runes, so an accented or non-Latin character counts as more than one.
func CheckPasswordLen(password string) error {
	if len(password) < MinPasswordLen {
		return ErrPasswordTooShort
	}
	if len(password) > MaxPasswordLen {
		return ErrPasswordTooLong
	}
	return nil
}
