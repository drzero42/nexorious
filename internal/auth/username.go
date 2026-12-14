package auth

import (
	"errors"
	"strings"
)

// Username length limits, counted in bytes. Every path that sets a username
// (setup, an admin creating or renaming a user, a user renaming themselves)
// and the availability check read these through CheckUsername.
const (
	MinUsernameLen = 3
	MaxUsernameLen = 100
)

// ErrUsernameRequired and ErrUsernameLength are what CheckUsername returns.
var (
	ErrUsernameRequired = errors.New("username is empty")
	ErrUsernameLength   = errors.New("username is outside the length limits")
)

// CheckUsername trims surrounding whitespace from raw and returns the trimmed
// username. It returns ErrUsernameRequired when nothing is left, and
// ErrUsernameLength when the trimmed username is shorter than MinUsernameLen
// or longer than MaxUsernameLen bytes; an accented or non-Latin character
// counts as more than one byte.
//
// With ErrUsernameLength it still returns the trimmed username, so a caller
// renaming a user can treat a name equal to the current one as unchanged
// before the length rule applies.
func CheckUsername(raw string) (string, error) {
	username := strings.TrimSpace(raw)
	if username == "" {
		return "", ErrUsernameRequired
	}
	if len(username) < MinUsernameLen || len(username) > MaxUsernameLen {
		return username, ErrUsernameLength
	}
	return username, nil
}
