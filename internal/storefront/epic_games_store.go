package storefront

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/logging"
	epicgamesstoresvc "github.com/drzero42/nexorious/internal/services/epicgamesstore"
)

// The ways ConnectEpicGamesStore fails: it rejects the request (not
// configured, no code), Epic rejects the code, or the sign-in breaks on the
// server. Nothing is stored after any of them.
var (
	// ErrEpicGamesStoreNotConfigured: LEGENDARY_WORK_DIR is unset, so nothing
	// can sign in to Epic.
	ErrEpicGamesStoreNotConfigured = errors.New("epic games store: legendary is not configured")
	// ErrEpicGamesStoreAuthCodeMissing: no auth code was given.
	ErrEpicGamesStoreAuthCodeMissing = errors.New("epic games store: auth code is required")
	// ErrEpicGamesStoreSignInFailed: legendary did not sign in with the code,
	// because Epic refused it or could not be reached; the user should get a
	// fresh code and retry. The error's message is only legendary's reason,
	// for the log rather than the user; it never carries the code.
	ErrEpicGamesStoreSignInFailed = errors.New("epic games store: sign-in failed")
	// ErrEpicGamesStoreSignInBroken: the sign-in failed on the server's side
	// (legendary missing or crashed, its session dir or account unreadable),
	// not because of the code. The error carries the cause, for the log.
	ErrEpicGamesStoreSignInBroken = errors.New("epic games store: sign-in broken on the server")
)

// EpicGamesStoreAccount is the Epic account a connected sign-in belongs to.
type EpicGamesStoreAccount struct {
	DisplayName string
	AccountID   string
}

// EpicGamesStoreConfigured reports whether Epic can be signed in to and
// synced: there is an Epic client and LEGENDARY_WORK_DIR is set.
func (c *Connections) EpicGamesStoreConfigured() bool {
	return c.clients.Epic != nil && c.clients.Epic.Configured()
}

// ConnectEpicGamesStore signs in to Epic through legendary with an auth code
// and stores legendary's sign-in (user.json) as the user's Epic Games Store
// Connection. A metadata cache from an earlier Connection is kept.
func (c *Connections) ConnectEpicGamesStore(ctx context.Context, userID, authCode string) (EpicGamesStoreAccount, error) {
	if !c.EpicGamesStoreConfigured() {
		return EpicGamesStoreAccount{}, ErrEpicGamesStoreNotConfigured
	}
	if authCode == "" {
		return EpicGamesStoreAccount{}, ErrEpicGamesStoreAuthCodeMissing
	}
	info, signIn, err := c.clients.Epic.Authenticate(ctx, authCode)
	switch {
	case errors.Is(err, epicgamesstoresvc.ErrCodeRejected):
		return EpicGamesStoreAccount{}, reasonError{sentinel: ErrEpicGamesStoreSignInFailed, reason: err}
	case err != nil:
		return EpicGamesStoreAccount{}, fmt.Errorf("%w: %w", ErrEpicGamesStoreSignInBroken, err)
	}
	// Epic accepted the sign-in; storing it does not depend on the caller
	// still waiting.
	if err := c.Store(context.WithoutCancel(ctx), userID, "epic-games-store", signIn); err != nil {
		return EpicGamesStoreAccount{}, err
	}
	return EpicGamesStoreAccount{DisplayName: info.DisplayName, AccountID: info.AccountID}, nil
}

// DisconnectEpicGamesStore removes the user's stored Epic sign-in and
// metadata cache, then the legendary files versions before per-operation
// sessions left on disk for them. A failure to remove those files is logged
// as a warning and otherwise ignored: the stored sign-in is already gone, so
// the disconnect itself succeeded.
func (c *Connections) DisconnectEpicGamesStore(ctx context.Context, userID string) error {
	// Removing a sign-in does not depend on the caller still waiting.
	ctx = context.WithoutCancel(ctx)
	if err := c.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := deleteEpicMetadataCache(ctx, tx, userID); err != nil {
			return err
		}
		return disconnect(ctx, tx, userID, "epic-games-store")
	}); err != nil {
		return err
	}
	if c.clients.Epic == nil {
		return nil
	}
	if err := c.clients.Epic.Cleanup(ctx, userID); err != nil {
		slog.WarnContext(ctx, "epic: cleanup failed", logging.KeyErr, err, logging.KeySource, "epic-games-store")
	}
	return nil
}
