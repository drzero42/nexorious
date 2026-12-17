package notify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/crypto"
)

// VAPIDKeys is the server's VAPID key pair, base64url-encoded as browsers and
// push services take it. Public is what the SPA subscribes a browser with.
type VAPIDKeys struct {
	Public  string
	Private string
}

// VAPIDStore loads the server's VAPID key pair from the database, generating
// it on first need. Every instance shares the one key: the table holds a
// single row, and an instance that loses the race to create it reads the
// winner's. The private key is stored encrypted. A loaded key is kept for the
// life of the process.
type VAPIDStore struct {
	db  *bun.DB
	enc *crypto.Encrypter

	mu   sync.Mutex
	keys *VAPIDKeys
}

// NewVAPIDStore constructs a VAPIDStore.
func NewVAPIDStore(db *bun.DB, enc *crypto.Encrypter) *VAPIDStore {
	return &VAPIDStore{db: db, enc: enc}
}

// Keys returns the server's VAPID key pair, creating it if there is none yet.
func (s *VAPIDStore) Keys(ctx context.Context) (VAPIDKeys, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys != nil {
		return *s.keys, nil
	}
	keys, err := s.load(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		keys, err = s.create(ctx)
	}
	if err != nil {
		return VAPIDKeys{}, err
	}
	s.keys = &keys
	return keys, nil
}

// create generates a key pair and stores it unless another instance stored
// one first, and returns the stored pair either way.
func (s *VAPIDStore) create(ctx context.Context) (VAPIDKeys, error) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return VAPIDKeys{}, fmt.Errorf("generate VAPID keys: %w", err)
	}
	encPriv, err := s.enc.Encrypt([]byte(priv))
	if err != nil {
		return VAPIDKeys{}, fmt.Errorf("encrypt VAPID key: %w", err)
	}
	// The row's key is a constant: the first insert wins and every later one
	// does nothing, so the select reads the one key whoever created it.
	if _, err := s.db.NewRaw(
		`INSERT INTO vapid_keys (id, public_key, encrypted_private_key) VALUES (true, ?, ?) ON CONFLICT (id) DO NOTHING`,
		pub, encPriv,
	).Exec(ctx); err != nil {
		return VAPIDKeys{}, fmt.Errorf("store VAPID keys: %w", err)
	}
	return s.load(ctx)
}

// load reads the stored key pair; sql.ErrNoRows when there is none yet.
func (s *VAPIDStore) load(ctx context.Context) (VAPIDKeys, error) {
	var row struct {
		PublicKey           string `bun:"public_key"`
		EncryptedPrivateKey string `bun:"encrypted_private_key"`
	}
	if err := s.db.NewRaw(`SELECT public_key, encrypted_private_key FROM vapid_keys`).Scan(ctx, &row); err != nil {
		return VAPIDKeys{}, fmt.Errorf("load VAPID keys: %w", err)
	}
	plain, err := s.enc.Decrypt(row.EncryptedPrivateKey)
	if err != nil {
		return VAPIDKeys{}, fmt.Errorf("decrypt VAPID key: %w", err)
	}
	return VAPIDKeys{Public: row.PublicKey, Private: string(plain)}, nil
}
