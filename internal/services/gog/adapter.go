package gog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// clientInterface is the subset of *Client that Adapter depends on.
// Tests inject a fake without making real HTTP calls.
type clientInterface interface {
	RefreshToken(ctx context.Context, refreshToken string) (*TokenResponse, error)
	GetLibrary(ctx context.Context, accessToken string, onBatch func([]storefrontadapter.ExternalGameEntry) error) error
	GetOwnedExtras(ctx context.Context, accessToken string) ([]storefrontadapter.OwnedExtra, error)
}

// Adapter wraps a Client and implements storefrontadapter.Adapter.
// It refreshes the OAuth2 access token before each fetch, delegating
// token persistence to the onNewTokens callback.
type Adapter struct {
	client       clientInterface
	refreshToken string
	onNewTokens  func(refreshToken string) error
}

// NewAdapter returns a storefrontadapter.Adapter for GOG.
// refreshToken is the OAuth2 refresh token loaded from user_sync_configs.
// onNewTokens is called with the new refresh token after a successful
// token refresh; the factory wires the DB write here. onNewTokens may be nil.
// The access token is not persisted: it expires within the hour and the
// adapter always fetches a fresh one at sync time.
func NewAdapter(
	client clientInterface,
	refreshToken string,
	onNewTokens func(refreshToken string) error,
) storefrontadapter.Adapter {
	return &Adapter{client: client, refreshToken: refreshToken, onNewTokens: onNewTokens}
}

var _ storefrontadapter.ExtraLister = (*Adapter)(nil)

// GetLibrary implements storefrontadapter.Adapter.
func (a *Adapter) GetLibrary(ctx context.Context, _ int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	accessToken, err := a.accessToken(ctx)
	if err != nil {
		return err
	}
	// GOG sends the library a page at a time; a page is the batch.
	return a.client.GetLibrary(ctx, accessToken, onBatch)
}

// GetOwnedExtras implements storefrontadapter.ExtraLister: the owned DLC,
// each under the owned game that lists it.
func (a *Adapter) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	accessToken, err := a.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	extras, err := a.client.GetOwnedExtras(ctx, accessToken)
	if errors.Is(err, ErrGOGAuthExpired) {
		return nil, fmt.Errorf("%w: gog owned products", storefrontadapter.ErrCredentials)
	}
	if err != nil {
		return nil, err
	}
	return extras, nil
}

// accessToken refreshes the refresh token into an access token, keeps the
// refresh token GOG returns, which it may rotate, for the adapter's next fetch
// and hands it to onNewTokens.
func (a *Adapter) accessToken(ctx context.Context) (string, error) {
	tok, err := a.client.RefreshToken(ctx, a.refreshToken)
	if errors.Is(err, ErrGOGAuthExpired) {
		return "", fmt.Errorf("%w: gog token refresh", storefrontadapter.ErrCredentials)
	}
	if err != nil {
		return "", err
	}
	a.refreshToken = tok.RefreshToken // the next fetch of this sync refreshes the new one
	if a.onNewTokens != nil {
		if err := a.onNewTokens(tok.RefreshToken); err != nil {
			slog.ErrorContext(ctx, "gog: persist refreshed tokens failed",
				logging.KeyErr, err, logging.Cat(logging.CategoryDB))
		}
	}
	return tok.AccessToken, nil
}
