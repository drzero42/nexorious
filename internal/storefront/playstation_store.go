package storefront

import (
	"context"
	"errors"
)

// PlayStationStoreClient is the PSN call connecting verifies an NPSSO token
// with. *playstationstore.Client implements it.
type PlayStationStoreClient interface {
	GetAccountInfo(ctx context.Context, npssoToken string) (onlineID string, err error)
}

// The ways ConnectPlayStationStore rejects a sign-in. Nothing is stored after
// either.
var (
	// ErrNPSSOTokenLength: the token is not 64 characters.
	ErrNPSSOTokenLength = errors.New("playstation store: npsso token must be 64 characters")
	// ErrInvalidNPSSOToken: PSN did not accept the token.
	ErrInvalidNPSSOToken = errors.New("playstation store: invalid npsso token")
)

// NPSSOTokenLen is the length of a PlayStation NPSSO token.
const NPSSOTokenLen = 64

// ConnectPlayStationStore verifies an NPSSO token against PSN, stores it as
// the user's PlayStation Store Connection and returns the account's online ID.
func (c *Connections) ConnectPlayStationStore(ctx context.Context, userID, npssoToken string) (string, error) {
	if len(npssoToken) != NPSSOTokenLen {
		return "", ErrNPSSOTokenLength
	}
	onlineID, err := c.clients.PlayStationStore.GetAccountInfo(ctx, npssoToken)
	if err != nil {
		// Any failure to sign in with the token is a rejection of it.
		return "", ErrInvalidNPSSOToken
	}
	creds := PlayStationStoreCredentials{NPSSOToken: npssoToken, OnlineID: onlineID}
	// PSN accepted the sign-in; storing it does not depend on the caller
	// still waiting.
	if err := c.Store(context.WithoutCancel(ctx), userID, "playstation-store", creds); err != nil {
		return "", err
	}
	return onlineID, nil
}
