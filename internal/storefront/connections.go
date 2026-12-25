package storefront

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/drzero42/nexorious/internal/crypto"
	"github.com/drzero42/nexorious/internal/db/models"
	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
)

// Connections connects, reports and disconnects users' storefront
// Connections, and stores and loads them.
type Connections struct {
	db        *bun.DB
	encrypter *crypto.Encrypter
	clients   Clients

	amazonLoginClock     func() time.Time // nil: time.Now
	amazonSignOutTimeout time.Duration    // 0: amazonSignOutLimit
	amazonSignOuts       sync.WaitGroup   // device sign-outs still running after a disconnect

	itchIOLoginClock func() time.Time // nil: time.Now

	microsoftStoreLoginClock func() time.Time // nil: time.Now

	nintendoEShopLoginClock func() time.Time // nil: time.Now
}

// NewConnections returns the Connections backed by db, encrypting stored
// sign-ins with encrypter and reaching the storefronts through clients. A
// client may be left nil as long as nothing that needs it is called.
func NewConnections(db *bun.DB, encrypter *crypto.Encrypter, clients Clients) *Connections {
	return &Connections{db: db, encrypter: encrypter, clients: clients}
}

// Store saves creds as the user's Connection to the storefront, replacing any
// stored one, and clears credentials_error. creds is the storefront's typed
// credentials (SteamCredentials, ...), or for Epic and Amazon the opaque value
// their service package returned.
func (c *Connections) Store(ctx context.Context, userID, storefront string, creds any) error {
	return c.storeIn(ctx, c.db, userID, storefront, creds)
}

// storeIn is Store on db, which may be a transaction.
func (c *Connections) storeIn(ctx context.Context, db bun.IDB, userID, storefront string, creds any) error {
	credsJSON, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("store %s connection: marshal: %w", storefront, err)
	}
	ciphertext, err := c.encrypter.Encrypt(credsJSON)
	if err != nil {
		return fmt.Errorf("store %s connection: encrypt: %w", storefront, err)
	}
	now := time.Now().UTC()
	row := &models.UserSyncConfig{
		ID:                    uuid.NewString(),
		UserID:                userID,
		Storefront:            storefront,
		Frequency:             enum.SyncManual,
		StorefrontCredentials: &ciphertext,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	// A reconnect heals a sign-in a sync flagged (health.go).
	_, err = db.NewInsert().Model(row).
		On("CONFLICT (user_id, storefront) DO UPDATE SET storefront_credentials = EXCLUDED.storefront_credentials, credentials_error = false, updated_at = EXCLUDED.updated_at").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("store %s connection: %w", storefront, err)
	}
	return nil
}

// Disconnect removes the user's stored sign-in for the storefront.
// Disconnecting an absent Connection is a no-op.
func (c *Connections) Disconnect(ctx context.Context, userID, storefront string) error {
	return disconnect(ctx, c.db, userID, storefront)
}

func disconnect(ctx context.Context, db bun.IDB, userID, storefront string) error {
	if !Known(storefront) {
		return fmt.Errorf("disconnect: unknown storefront: %s", storefront)
	}
	_, err := db.NewRaw(
		`UPDATE user_sync_configs SET storefront_credentials = NULL, updated_at = now() WHERE user_id = ? AND storefront = ?`,
		userID, storefront,
	).Exec(ctx)
	if err != nil {
		return fmt.Errorf("disconnect %s: %w", storefront, err)
	}
	return nil
}

// take clears the user's stored sign-in for the storefront and returns the
// ciphertext it cleared, in one statement, so nothing stored after it can be
// returned. It returns nil when nothing was stored.
func (c *Connections) take(ctx context.Context, userID, storefront string) (*string, error) {
	var removed *string
	err := c.db.NewRaw(
		`UPDATE user_sync_configs u SET storefront_credentials = NULL, updated_at = now()
		 FROM (SELECT id, storefront_credentials FROM user_sync_configs WHERE user_id = ? AND storefront = ? FOR UPDATE) old
		 WHERE u.id = old.id
		 RETURNING old.storefront_credentials`,
		userID, storefront,
	).Scan(ctx, &removed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("take %s connection: %w", storefront, err)
	}
	return removed, nil
}

// Loaded is the state of a user's stored Connection.
type Loaded struct {
	Connected        bool   // a sign-in is stored
	CredentialsError bool   // the sign-in does not decrypt, or a sync flagged it
	Plaintext        []byte // the decrypted sign-in; nil unless Connected and it decrypts

	decryptErr error // why the sign-in does not decrypt, for Load to log
}

// open decrypts the stored sign-in of a sync config row. It is the one place
// the credentials error is derived: set when the sign-in does not decrypt,
// otherwise the row's flag. It neither reads nor logs.
func (c *Connections) open(row models.UserSyncConfig) Loaded {
	if row.StorefrontCredentials == nil {
		return Loaded{}
	}
	plain, err := c.encrypter.Decrypt(*row.StorefrontCredentials)
	if err != nil {
		return Loaded{Connected: true, CredentialsError: true, decryptErr: err}
	}
	return Loaded{Connected: true, CredentialsError: row.CredentialsError, Plaintext: plain}
}

// Load reads and decrypts the user's stored sign-in for the storefront. A
// non-nil error is a database failure; every other state is in Loaded.
// Callers decode Plaintext into the storefront's credentials type.
func (c *Connections) Load(ctx context.Context, userID, storefront string) (Loaded, error) {
	var row models.UserSyncConfig
	err := c.db.NewSelect().Model(&row).
		Where("user_id = ? AND storefront = ?", userID, storefront).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Loaded{}, nil
	}
	if err != nil {
		return Loaded{}, fmt.Errorf("load %s connection: %w", storefront, err)
	}
	loaded := c.open(row)
	if loaded.decryptErr != nil {
		slog.WarnContext(logging.WithUserID(ctx, userID), "storefront: stored sign-in does not decrypt", logging.KeySource, storefront, logging.KeyErr, loaded.decryptErr, logging.Cat(logging.CategoryAuth))
	}
	return loaded, nil
}

// Status is a Connection as its status route reports it.
type Status struct {
	Connected bool // a sign-in is stored
	// Undecryptable: the stored sign-in does not decrypt. CredentialsError
	// is set too, and Account is empty.
	Undecryptable    bool
	CredentialsError bool // the sign-in does not decrypt, or a sync flagged it
	// Account is the account's display name, where the storefront stores
	// one; empty otherwise.
	Account string
	// StoreSignIn is Steam's optional store sign-in; empty when none is
	// stored, and for every other storefront.
	StoreSignIn StoreSignIn
	// Disabled: this server cannot sign in to or sync the storefront.
	// Connected still reports a stored sign-in, so it can be removed;
	// nothing else is set.
	Disabled bool
}

// ErrUndecodable is a stored sign-in that decrypts but is not the
// storefront's stored shape.
var ErrUndecodable = errors.New("stored sign-in does not decode")

// Status loads the user's Connection to the storefront. It returns an error
// wrapping ErrUndecodable for a stored sign-in that decrypts but does not
// decode; any other error is a database failure. For a storefront this server
// cannot reach it reports only whether a sign-in is stored, without decrypting
// or decoding it.
func (c *Connections) Status(ctx context.Context, userID, storefront string) (Status, error) {
	def, ok := lookup(storefront)
	if !ok {
		return Status{}, fmt.Errorf("status: unknown storefront: %s", storefront)
	}
	if !def.reachableBy(c) {
		connected, err := c.stored(ctx, userID, storefront)
		if err != nil {
			return Status{}, err
		}
		return Status{Connected: connected, Disabled: true}, nil
	}
	loaded, err := c.Load(ctx, userID, storefront)
	if err != nil {
		return Status{}, err
	}
	if !loaded.Connected {
		return Status{}, nil
	}
	if loaded.Plaintext == nil {
		return Status{Connected: true, Undecryptable: true, CredentialsError: true}, nil
	}
	st := Status{Connected: true, CredentialsError: loaded.CredentialsError}
	if def.account != nil {
		if st.Account, err = def.account(loaded.Plaintext); err != nil {
			return Status{}, fmt.Errorf("%s status: %w: %w", storefront, ErrUndecodable, err)
		}
	}
	if storefront == "steam" {
		if st.StoreSignIn, err = steamStoreSignIn(loaded.Plaintext); err != nil {
			return Status{}, fmt.Errorf("%s status: %w: %w", storefront, ErrUndecodable, err)
		}
	}
	return st, nil
}

// CredentialsFlagged reports, for a sync config row the caller already read,
// whether the storefront's credentials error shows: a stored sign-in a sync
// flagged, or one that does not decrypt. It is false with no sign-in stored,
// and for a storefront this server cannot reach (Epic Games Store without
// legendary, Amazon Games without nile), as its status route reports then.
// It reads nothing, never decodes the sign-in (an undecodable one gives the
// row's flag), and does not log, so the sync config list can call it for
// every row.
func (c *Connections) CredentialsFlagged(row models.UserSyncConfig) bool {
	if c.Disabled(row.Storefront) {
		return false
	}
	return c.open(row).CredentialsError
}

// Disabled reports whether this server cannot sign in to or sync the
// storefront: Epic Games Store without legendary, Amazon Games without nile.
// It reads nothing.
func (c *Connections) Disabled(storefront string) bool {
	def, ok := lookup(storefront)
	return ok && !def.reachableBy(c)
}

// ErrNotConnected is a sync of a storefront the user has no stored sign-in
// for.
var ErrNotConnected = errors.New("storefront: not connected")

// CanSync reports whether a sync of the user's storefront may start. For a
// storefront this server cannot reach, checked first, it returns that
// storefront's error (ErrEpicGamesStoreNotConfigured,
// ErrAmazonGamesNotInstalled); with no sign-in stored, ErrNotConnected. A
// stored sign-in a sync flagged, or one that does not decrypt, may sync: the
// failed sync is how the user is told. Any other error is a database failure.
func (c *Connections) CanSync(ctx context.Context, userID, storefront string) error {
	def, ok := lookup(storefront)
	if !ok {
		return fmt.Errorf("can sync: unknown storefront: %s", storefront)
	}
	if !def.reachableBy(c) {
		return def.unreachable
	}
	connected, err := c.stored(ctx, userID, storefront)
	if err != nil {
		return err
	}
	if !connected {
		return ErrNotConnected
	}
	return nil
}

// Schedulable returns the sync config rows filter selects whose sync may start
// by CanSync's rule. Whether a sign-in is stored is asked of the database: the
// rows come back without it, so StorefrontCredentials is nil on each (#1723).
func (c *Connections) Schedulable(ctx context.Context, filter func(*bun.SelectQuery) *bun.SelectQuery) ([]models.UserSyncConfig, error) {
	var rows []models.UserSyncConfig
	if err := c.db.NewSelect().Model(&rows).
		ExcludeColumn("storefront_credentials").
		Where("storefront_credentials IS NOT NULL").
		Apply(filter).
		Scan(ctx); err != nil {
		return nil, fmt.Errorf("load schedulable sync configs: %w", err)
	}
	schedulable := rows[:0]
	for _, row := range rows {
		if !c.Disabled(row.Storefront) {
			schedulable = append(schedulable, row)
		}
	}
	return schedulable, nil
}

// stored reports whether the user has a sign-in stored for the storefront,
// without decrypting it.
func (c *Connections) stored(ctx context.Context, userID, storefront string) (bool, error) {
	ok, err := c.db.NewSelect().Model((*models.UserSyncConfig)(nil)).
		Where("user_id = ? AND storefront = ? AND storefront_credentials IS NOT NULL", userID, storefront).
		Exists(ctx)
	if err != nil {
		return false, fmt.Errorf("load %s connection: %w", storefront, err)
	}
	return ok, nil
}
