package humble

import (
	"context"
	"fmt"
	"net/http"

	gohumble "github.com/drzero42/go-humblebundle"

	"github.com/drzero42/nexorious/internal/observability"
)

// userAgent names Nexorious to Humble, whose Cloudflare answers 403 to Go's
// default User-Agent.
const userAgent = "nexorious"

var (
	// ErrCredentials is returned when Humble rejects the session. The adapter
	// wraps it into storefrontadapter.ErrCredentials.
	ErrCredentials error = gohumble.ErrSessionRejected
	// ErrCookieFormat is returned for a cookie that is not an ory_session_…
	// name=value pair, such as a sign-in stored before Humble moved its login
	// (a bare _simpleauth_sess value). Humble is not called with it.
	ErrCookieFormat error = gohumble.ErrCookieFormat
)

// ParseSessionCookie returns the ory_session_… cookie in s as name=value. s is
// the pair itself, or a cookie header holding it among others. A pair Humble
// would not send back (no value, or blanks in it) is ErrCookieFormat.
func ParseSessionCookie(s string) (string, error) {
	return gohumble.ParseSessionCookie(s)
}

// Client reaches Humble's site through go-humblebundle. It holds no sign-in:
// every call is given the session cookie.
type Client struct {
	api *gohumble.Client
}

// NewClient returns the Humble Bundle client.
func NewClient() *Client {
	api, err := gohumble.New(&http.Client{Transport: observability.HTTPTransport()}, userAgent)
	if err != nil {
		// New fails only without an HTTP client or a User-Agent.
		panic(fmt.Sprintf("humble: %v", err))
	}
	return &Client{api: api}
}

// Verify confirms that cookie is a live Humble session, asking Humble's
// login service. A cookie of the wrong form is ErrCookieFormat, without a
// call; a session Humble rejects is ErrCredentials.
func (c *Client) Verify(ctx context.Context, cookie string) error {
	return c.api.Verify(ctx, cookie)
}
