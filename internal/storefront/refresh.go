package storefront

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// storedSignInIs is the SQL condition that the stored sign-in is the one whose
// signInHash is the next argument. The database hashes the stored value, so no
// query sends a stored ciphertext back to it: an Epic sign-in stored before
// #1722 was tens of megabytes.
const storedSignInIs = `encode(sha256(convert_to(storefront_credentials, 'UTF8')), 'hex') = ?`

// signInHash is the hex SHA-256 of a stored ciphertext, as storedSignInIs
// compares it.
func signInHash(ciphertext string) string {
	sum := sha256.Sum256([]byte(ciphertext))
	return hex.EncodeToString(sum[:])
}

// storedCredentialsWriter saves a sign-in a sync refreshed (GOG's new refresh
// token, Epic's new user.json, or Amazon's updated user data) while the stored
// sign-in still matches the one the sync last read or wrote. A reconnect's
// newer sign-in wins and the old refresh is dropped.
type storedCredentialsWriter struct {
	conns      *Connections
	userID     string
	storefront string

	mu      sync.Mutex
	current string // the ciphertext this sync last read or wrote
}

func newStoredCredentialsWriter(conns *Connections, userID, storefront, loaded string) *storedCredentialsWriter {
	return &storedCredentialsWriter{conns: conns, userID: userID, storefront: storefront, current: loaded}
}

// bind ties a credentials failure from inner to the sign-in the sync last
// read or saved, read at failure time: Epic and Amazon can save a refresh
// before reporting the failure. (Epic does only for a capture that still has
// a refresh token; with legendary 0.20.34 a refused sign-in's capture has
// none, so it saves nothing then.) A reconnect during the sync has a
// different ciphertext, so the worker leaves that Connection alone.
func (w *storedCredentialsWriter) bind(inner storefrontadapter.Adapter) storefrontadapter.Adapter {
	bound := credentialsBoundAdapter{inner: inner, w: w}
	if lister, ok := inner.(storefrontadapter.ExtraLister); ok {
		return credentialsBoundExtraLister{credentialsBoundAdapter: bound, lister: lister}
	}
	return bound
}

func (w *storedCredentialsWriter) ciphertext() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current
}

// save encrypts plain and writes it.
func (w *storedCredentialsWriter) save(ctx context.Context, plain []byte) error {
	ciphertext, err := w.conns.encrypter.Encrypt(plain)
	if err != nil {
		return fmt.Errorf("save refreshed %s sign-in: encrypt: %w", w.storefront, err)
	}
	return w.write(ctx, ciphertext)
}

func (w *storedCredentialsWriter) write(ctx context.Context, ciphertext string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	res, err := w.conns.db.NewRaw(
		`UPDATE user_sync_configs SET storefront_credentials = ?, updated_at = now()
		 WHERE user_id = ? AND storefront = ? AND `+storedSignInIs,
		ciphertext, w.userID, w.storefront, signInHash(w.current),
	).Exec(ctx)
	if err != nil {
		return fmt.Errorf("save refreshed %s sign-in: %w", w.storefront, err)
	}
	if n, _ := res.RowsAffected(); n == 0 { //nolint:errcheck // RowsAffected never errors for this driver; 0 reads as "replaced"
		slog.InfoContext(ctx, "sync: refreshed sign-in dropped: the store was reconnected during the sync", logging.KeySource, w.storefront)
		return nil
	}
	w.current = ciphertext
	return nil
}

// credentialsBoundAdapter returns a credentials failure as a
// CredentialsErrorFor naming the sign-in its writer last read or wrote.
type credentialsBoundAdapter struct {
	inner storefrontadapter.Adapter
	w     *storedCredentialsWriter
}

func (a credentialsBoundAdapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	err := a.inner.GetLibrary(ctx, batchSize, onBatch)
	if errors.Is(err, storefrontadapter.ErrCredentials) {
		ciphertext := a.w.ciphertext()
		return &storefrontadapter.CredentialsErrorFor{Credentials: &ciphertext, Err: err}
	}
	return err
}

// credentialsBoundExtraLister is the bound adapter of a storefront that lists
// Owned extras: it keeps GetOwnedExtras, which the sync looks for, and binds
// the refusal of a sign-in only the extras are read with as GetLibrary's.
type credentialsBoundExtraLister struct {
	credentialsBoundAdapter
	lister storefrontadapter.ExtraLister
}

func (a credentialsBoundExtraLister) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	extras, err := a.lister.GetOwnedExtras(ctx)
	if errors.Is(err, storefrontadapter.ErrExtrasCredentials) {
		ciphertext := a.w.ciphertext()
		return nil, &storefrontadapter.CredentialsErrorFor{Credentials: &ciphertext, Err: err}
	}
	return extras, err
}
