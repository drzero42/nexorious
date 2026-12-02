package igdb

import (
	"errors"

	"github.com/drzero42/nexorious/internal/apierror"
)

var (
	// ErrIGDBNotConfigured: no IGDB credentials are set. Its text is the
	// message of apierror.IGDBNotConfigured, the code the API answers it with.
	ErrIGDBNotConfigured = errors.New(apierror.New(apierror.IGDBNotConfigured).Message())
	ErrGameNotFound      = errors.New("game not found in IGDB")
	// ErrTwitchAuth wraps every non-200 answer from Twitch's token endpoint.
	ErrTwitchAuth = errors.New("twitch authentication failed")
	// ErrTwitchCredentialsRejected is wrapped as well when Twitch answered
	// 400, 401 or 403: the configured credentials were rejected, which does
	// not go away by trying again. Other answers (5xx, 429) are transient.
	ErrTwitchCredentialsRejected = errors.New("IGDB credentials rejected")
)

// IsAuthError reports whether err means the configured IGDB credentials were
// rejected (Twitch answered 400, 401 or 403). Network errors and transient
// answers (5xx, 429) do NOT satisfy IsAuthError.
func IsAuthError(err error) bool {
	return err != nil && errors.Is(err, ErrTwitchCredentialsRejected)
}
