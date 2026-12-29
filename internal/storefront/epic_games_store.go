package storefront

import (
	"context"
	"errors"
	"fmt"

	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
)

// The ways ConnectEpicGamesStore fails: it rejects the request (no code),
// Epic does not accept the code, or the sign-in breaks on the server. Nothing
// is stored after any of them.
var (
	// ErrEpicGamesStoreAuthCodeMissing: no auth code was given.
	ErrEpicGamesStoreAuthCodeMissing = errors.New("epic games store: auth code is required")
	// ErrEpicGamesStoreSignInFailed: Epic did not sign the player in with the
	// code, because it refused it or could not be reached; the user should
	// get a fresh code and retry. The error's message is only Epic's reason,
	// for the log rather than the user; it never carries the code.
	ErrEpicGamesStoreSignInFailed = errors.New("epic games store: sign-in failed")
	// ErrEpicGamesStoreSignInBroken: the sign-in failed for another reason
	// than the code, such as an answer from Epic the server does not
	// understand. The error carries the cause, for the log.
	ErrEpicGamesStoreSignInBroken = errors.New("epic games store: sign-in broken on the server")
)

// ConnectEpicGamesStore signs in to Epic with an auth code and stores Epic's
// sign-in as the user's Epic Games Store Connection, and returns the
// account's display name.
func (c *Connections) ConnectEpicGamesStore(ctx context.Context, userID, authCode string) (string, error) {
	if authCode == "" {
		return "", ErrEpicGamesStoreAuthCodeMissing
	}
	signIn, err := c.clients.Epic.Authenticate(ctx, authCode)
	switch {
	case errors.Is(err, epicgamesstoresvc.ErrCodeRejected):
		return "", reasonError{sentinel: ErrEpicGamesStoreSignInFailed, reason: err}
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrEpicGamesStoreSignInBroken, err)
	}
	// Epic accepted the sign-in; storing it does not depend on the caller
	// still waiting.
	if err := c.Store(context.WithoutCancel(ctx), userID, "epic-games-store", signIn); err != nil {
		return "", err
	}
	return signIn.DisplayName, nil
}
