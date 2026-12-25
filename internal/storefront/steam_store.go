package storefront

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/logging"
	steamsvc "github.com/drzero42/nexorious/internal/services/steam"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// The store sign-in: the optional second sign-in of a Steam Connection, a
// refresh token its Owned extras are read with (#2081). It lives inside
// SteamCredentials and is added and removed on its own.

// StoreSignIn is the state of a Steam Connection's store sign-in; empty when
// none is stored.
type StoreSignIn string

const (
	StoreSignInStored StoreSignIn = "stored"
	// StoreSignInRefused: the Connection's credentials error is about the
	// store sign-in, and the key still works.
	StoreSignInRefused StoreSignIn = "refused"
)

// The ways AddSteamStoreSignIn rejects a sign-in, besides ErrNotConnected,
// ErrSteamRateLimited and ErrSteamUnavailable. Nothing is stored after any.
var (
	// ErrInvalidSteamStoreSignIn: the input holds no refresh token, or Steam
	// refuses it.
	ErrInvalidSteamStoreSignIn = errors.New("steam: invalid store sign-in")
	// ErrSteamStoreSignInOtherAccount: the token signs in another account
	// than the connected one.
	ErrSteamStoreSignInOtherAccount = errors.New("steam: store sign-in of another account")
)

func steamStoreSignIn(plain []byte) (StoreSignIn, error) {
	creds, err := decode[SteamCredentials](plain)
	if err != nil {
		return "", err
	}
	switch {
	case creds.StoreRefreshToken == "":
		return "", nil
	case creds.StoreSignInRefused:
		return StoreSignInRefused, nil
	}
	return StoreSignInStored, nil
}

// AddSteamStoreSignIn verifies a store sign-in with Steam and adds it to the
// user's Steam Connection, replacing the one stored. input is anything
// steamsvc.ParseStoreSignIn reads. The Steam account must be the connected one.
func (c *Connections) AddSteamStoreSignIn(ctx context.Context, userID, input string) error {
	loaded, err := c.Load(ctx, userID, "steam")
	if err != nil {
		return err
	}
	creds, err := decode[SteamCredentials](loaded.Plaintext)
	if err != nil {
		return ErrNotConnected // none stored, or one that must be connected again
	}
	token, steamID, ok := steamsvc.ParseStoreSignIn(input)
	if !ok {
		return ErrInvalidSteamStoreSignIn
	}
	if steamID != creds.SteamID {
		return ErrSteamStoreSignInOtherAccount
	}
	_, err = c.clients.Steam.RenewStoreSession(ctx, token)
	switch {
	case errors.Is(err, steamsvc.ErrStoreSignInRefused):
		return ErrInvalidSteamStoreSignIn
	case errors.Is(err, steamsvc.ErrRateLimited):
		return ErrSteamRateLimited
	case err != nil:
		return fmt.Errorf("%w: %w", ErrSteamUnavailable, err)
	}
	return c.changeSteamStoreSignIn(context.WithoutCancel(ctx), userID, func(creds *SteamCredentials) error {
		if creds.SteamID != steamID { // reconnected meanwhile
			return ErrSteamStoreSignInOtherAccount
		}
		creds.StoreRefreshToken = token
		return nil
	})
}

// RemoveSteamStoreSignIn removes the store sign-in from the user's Steam
// Connection and keeps the rest. Removing an absent one is a no-op.
func (c *Connections) RemoveSteamStoreSignIn(ctx context.Context, userID string) error {
	err := c.changeSteamStoreSignIn(ctx, userID, func(creds *SteamCredentials) error {
		creds.StoreRefreshToken = ""
		return nil
	})
	if errors.Is(err, ErrNotConnected) {
		return nil
	}
	return err
}

// changeSteamStoreSignIn applies change to the store sign-in of the user's stored Steam
// Connection. It clears a credentials error that is about the store sign-in,
// and leaves one that is about the key.
func (c *Connections) changeSteamStoreSignIn(ctx context.Context, userID string, change func(*SteamCredentials) error) error {
	return c.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		creds, err := c.lockSteam(ctx, tx, userID)
		if err != nil {
			return err
		}
		wasRefused := creds.StoreSignInRefused
		if err := change(&creds); err != nil {
			return err
		}
		creds.StoreSignInRefused = false
		plain, err := json.Marshal(creds) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
		if err != nil {
			return fmt.Errorf("change steam connection: marshal: %w", err)
		}
		ciphertext, err := c.encrypter.Encrypt(plain)
		if err != nil {
			return fmt.Errorf("change steam connection: encrypt: %w", err)
		}
		if _, err := tx.NewRaw(
			`UPDATE user_sync_configs SET storefront_credentials = ?, credentials_error = credentials_error AND NOT ?, updated_at = now()
			 WHERE user_id = ? AND storefront = 'steam'`,
			ciphertext, wasRefused, userID,
		).Exec(ctx); err != nil {
			return fmt.Errorf("change steam connection: %w", err)
		}
		return nil
	})
}

// lockSteam reads the user's stored Steam Connection and locks its row for the
// rest of tx. It returns ErrNotConnected when none is stored or it cannot be
// read, which only connecting again repairs.
func (c *Connections) lockSteam(ctx context.Context, tx bun.Tx, userID string) (SteamCredentials, error) {
	var row models.UserSyncConfig
	err := tx.NewSelect().Model(&row).
		Where("user_id = ? AND storefront = 'steam'", userID).
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return SteamCredentials{}, ErrNotConnected
	}
	if err != nil {
		return SteamCredentials{}, fmt.Errorf("load steam connection: %w", err)
	}
	creds, err := decode[SteamCredentials](c.open(row).Plaintext)
	if err != nil {
		return SteamCredentials{}, ErrNotConnected
	}
	return creds, nil
}

// steamLibrary is the Steam adapter of a sync. It keeps StoreSignInRefused
// saying which of the two sign-ins Steam refused last, and marks a refusal of
// the other one storefrontadapter.ErrOtherSignIn.
type steamLibrary struct {
	inner storefrontadapter.Adapter
	creds SteamCredentials
	save  func(plain []byte) error
}

func (l *steamLibrary) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	err := l.inner.GetLibrary(ctx, batchSize, onBatch)
	if errors.Is(err, storefrontadapter.ErrCredentials) {
		return l.refused(ctx, false, err)
	}
	return err
}

// GetOwnedExtras implements storefrontadapter.ExtraLister. A store sign-in
// refused before stays refused while Steam cannot be asked, so a sync that read
// only the games does not clear its error.
func (l *steamLibrary) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	lister, ok := l.inner.(storefrontadapter.ExtraLister)
	if !ok {
		return nil, nil
	}
	extras, err := lister.GetOwnedExtras(ctx)
	switch {
	case errors.Is(err, storefrontadapter.ErrExtrasCredentials):
		return nil, l.refused(ctx, true, err)
	case err != nil && l.creds.StoreSignInRefused:
		return nil, fmt.Errorf("%w before, and could not be tried again: %w", storefrontadapter.ErrExtrasCredentials, err)
	case err == nil && l.creds.StoreSignInRefused:
		l.setStoreRefused(ctx, false)
	}
	return extras, err
}

// refused records whether err refused the store sign-in or the key, and
// returns err, marked when the last refusal was of the other one.
func (l *steamLibrary) refused(ctx context.Context, store bool, err error) error {
	if l.creds.StoreSignInRefused == store {
		return err
	}
	l.setStoreRefused(ctx, store)
	return fmt.Errorf("%w: %w", storefrontadapter.ErrOtherSignIn, err)
}

// setStoreRefused saves StoreSignInRefused, best effort: without it the
// Connection still shows its credentials error, but not whose it is.
func (l *steamLibrary) setStoreRefused(ctx context.Context, refused bool) {
	l.creds.StoreSignInRefused = refused
	plain, err := json.Marshal(l.creds) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
	if err == nil {
		err = l.save(plain)
	}
	if err != nil {
		slog.WarnContext(ctx, "steam: saving which sign-in was refused failed", logging.KeyErr, err, logging.KeySource, "steam", logging.Cat(logging.CategoryDB))
	}
}
