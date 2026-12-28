package epicgamesstore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/observability"
)

// SignIn is a player's Epic sign-in, as Epic gives it. Its JSON form is the
// stored format of an Epic Games Store Connection.
type SignIn = epicgames.SignIn

// Option changes how the Client reaches Epic; tests point it at a fake Epic.
type Option = epicgames.Option

// epicAPI is the part of go-epicgames this package calls. Tests stand a fake
// in for it.
type epicAPI interface {
	SignIn(ctx context.Context, code string) (epicgames.SignIn, error)
	Fresh(ctx context.Context, s epicgames.SignIn) (epicgames.SignIn, bool, error)
	Renew(ctx context.Context, s epicgames.SignIn) (epicgames.SignIn, error)
	LauncherAssets(ctx context.Context, s epicgames.SignIn, platform string) ([]epicgames.Asset, error)
	StoreLibrary(ctx context.Context, s epicgames.SignIn, p epicgames.StoreLibraryParams) ([]epicgames.StoreLibraryRecord, error)
	CatalogItems(ctx context.Context, s epicgames.SignIn, namespace string, ids []string, p epicgames.CatalogParams) (map[string]epicgames.CatalogItem, error)
	AchievementTotals(ctx context.Context, s epicgames.SignIn, namespaces []string) (map[string]*epicgames.GameAchievements, error)
	PlayerAchievementTotals(ctx context.Context, s epicgames.SignIn, namespaces []string) (map[string][]epicgames.PlayerRecord, error)
	Offers(ctx context.Context, s epicgames.SignIn, namespace string, p epicgames.OfferParams) ([]epicgames.Offer, error)
}

// requestTimeout bounds one request to Epic. A page of the store's library
// list, or a large namespace's offers, is more than a megabyte.
const requestTimeout = time.Minute

// Client reaches Epic's services through go-epicgames. It holds no sign-in:
// a connect returns one and a sync is given one.
type Client struct {
	api epicAPI
}

// NewClient returns the Epic client.
func NewClient(opts ...Option) *Client {
	httpClient := &http.Client{Timeout: requestTimeout, Transport: observability.HTTPTransport()}
	api, err := epicgames.New(httpClient, opts...)
	if err != nil {
		// New fails only without an HTTP client.
		panic(fmt.Sprintf("epic: %v", err))
	}
	return &Client{api: api}
}

// ErrCodeRejected is returned by Authenticate when Epic did not sign the
// player in with the code: it refused the code, wants the player to accept
// something on its site first, or could not be reached. The player gets a
// fresh code and tries again. The error carries Epic's reason, never the code.
// Every other Authenticate error is a fault on the server's side.
var ErrCodeRejected = errors.New("epic: the authorization code was not accepted")

// Authenticate exchanges an authorization code for a sign-in, which the
// caller stores.
func (c *Client) Authenticate(ctx context.Context, authCode string) (SignIn, error) {
	signIn, err := c.api.SignIn(ctx, authCode)
	switch {
	case err == nil:
		return signIn, nil
	case errors.Is(err, epicgames.ErrCodeRefused), errors.Is(err, epicgames.ErrCorrectiveAction),
		errors.Is(err, epicgames.ErrUnreachable):
		return SignIn{}, fmt.Errorf("%w: %w", ErrCodeRejected, err)
	default:
		return SignIn{}, fmt.Errorf("epic: sign in: %w", err)
	}
}
