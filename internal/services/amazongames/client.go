package amazongames

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	goamazon "github.com/drzero42/go-amazongames"

	"github.com/drzero42/nexorious/internal/observability"
)

// SignIn is a player's Amazon sign-in, as go-amazongames gives it. Its JSON
// form is the stored format of an Amazon Games Connection.
type SignIn = goamazon.SignIn

// PendingSignIn is what finishing a started sign-in needs. It is a secret.
type PendingSignIn = goamazon.PendingSignIn

// Option changes how the Client reaches Amazon; tests point it at a fake one.
type Option = goamazon.Option

// deviceName is what the player's Amazon account calls the device a connect
// registers.
const deviceName = "Nexorious"

// requestTimeout bounds one request to Amazon.
const requestTimeout = time.Minute

// Client reaches Amazon's services through go-amazongames. It holds no
// sign-in: a connect returns one, and a sync or a sign-out is given one.
type Client struct {
	api *goamazon.Client
}

// NewClient returns the Amazon Games client.
func NewClient(opts ...Option) *Client {
	httpClient := &http.Client{Timeout: requestTimeout, Transport: observability.HTTPTransport()}
	api, err := goamazon.New(httpClient, append([]Option{goamazon.WithDeviceName(deviceName)}, opts...)...)
	if err != nil {
		// New fails only without an HTTP client.
		panic(fmt.Sprintf("amazon: %v", err))
	}
	return &Client{api: api}
}

// The ways ParseAuthCode rejects what the user pasted. internal/storefront
// words them for the user.
var (
	// ErrNoAddress: nothing was pasted.
	ErrNoAddress = errors.New("amazon games: no landing address")
	// ErrNoCodeInAddress: the address carries no sign-in code.
	ErrNoCodeInAddress = errors.New("amazon games: landing address has no sign-in code")
)

// ParseAuthCode extracts the authorization code from what the user pasted
// after signing in: the full address Amazon landed on, or the bare code.
func ParseAuthCode(input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", ErrNoAddress
	}
	code, err := goamazon.AuthorizationCode(input)
	if err != nil {
		return "", ErrNoCodeInAddress
	}
	return code, nil
}

// StartSignIn makes up a new device and returns what finishing the sign-in
// needs, and the address the player signs in at. It asks Amazon nothing.
func (c *Client) StartSignIn() (PendingSignIn, string) {
	return c.api.StartSignIn()
}

// ErrCodeRejected is returned by Authenticate when Amazon refused the
// authorization code: it was mistyped or used before. Any other Authenticate
// error is Amazon not answering, limiting the rate, or answering with
// something unexpected.
var ErrCodeRejected = errors.New("amazon: the authorization code was not accepted")

// Authenticate finishes a started sign-in: it registers the pending device on
// the player's Amazon account with the authorization code, and returns the
// sign-in, which the caller stores.
func (c *Client) Authenticate(ctx context.Context, pending PendingSignIn, code string) (SignIn, error) {
	signIn, err := c.api.SignIn(ctx, pending, code)
	switch {
	case errors.Is(err, goamazon.ErrCodeRefused):
		return SignIn{}, fmt.Errorf("%w: %w", ErrCodeRejected, err)
	case err != nil:
		return SignIn{}, fmt.Errorf("amazon: sign in: %w", err)
	}
	return signIn, nil
}

// SignOut removes the device signIn belongs to from the player's Amazon
// account, which ends the sign-in. Amazon does it only for an access token
// that works, so the sign-in is renewed first when its own has run out or
// Amazon refuses it.
func (c *Client) SignOut(ctx context.Context, signIn SignIn) error {
	fresh, renewed, err := c.api.Fresh(ctx, signIn)
	if err != nil {
		return fmt.Errorf("amazon: renew the sign-in: %w", err)
	}
	err = c.api.SignOut(ctx, fresh)
	if errors.Is(err, goamazon.ErrUnauthorized) && !renewed {
		if fresh, err = c.api.Renew(ctx, fresh); err != nil {
			return fmt.Errorf("amazon: renew the sign-in: %w", err)
		}
		err = c.api.SignOut(ctx, fresh)
	}
	if err != nil {
		return fmt.Errorf("amazon: sign out: %w", err)
	}
	return nil
}
