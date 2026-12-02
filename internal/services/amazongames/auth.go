package amazongames

import (
	"errors"
	"net/url"
	"strings"
)

// The ways ParseAuthCode rejects what the user pasted. internal/storefront
// words them for the user.
var (
	// ErrNoAddress: nothing was pasted.
	ErrNoAddress = errors.New("amazon games: no landing address")
	// ErrNoCodeInAddress: the address carries no sign-in code.
	ErrNoCodeInAddress = errors.New("amazon games: landing address has no sign-in code")
)

// ParseAuthCode extracts the authorization code from what the user pasted
// after signing in: the full address Amazon landed on (its
// openid.oa2.authorization_code parameter), or the bare code.
func ParseAuthCode(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", ErrNoAddress
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		// Not a URL: the whole input is the code.
		return trimmed, nil
	}
	code := u.Query().Get("openid.oa2.authorization_code")
	if code == "" {
		return "", ErrNoCodeInAddress
	}
	return code, nil
}
