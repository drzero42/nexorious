package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	itchiosvc "github.com/drzero42/nexorious/internal/services/itchio"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// ItchIOClient is the itch.io calls connecting and syncing need.
// *itchiosvc.Client implements it.
type ItchIOClient interface {
	itchiosvc.LibraryClient
	// ExchangeCode trades the pasted code and its PKCE verifier for a token.
	ExchangeCode(ctx context.Context, code, verifier string) (string, error)
	// Username returns the username of the account a token belongs to.
	Username(ctx context.Context, token string) (string, error)
}

// ItchIOCredentials is a stored itch.io Connection: the OAuth token, which
// does not expire and is never refreshed, and the account's username.
type ItchIOCredentials struct {
	Token    string `json:"token"`
	Username string `json:"username"`
}

// The ways StartItchIOSignIn and ConnectItchIO reject a sign-in. Nothing is
// stored after any of them.
var (
	// ErrItchIOAttemptIDMissing: no attempt id was given.
	ErrItchIOAttemptIDMissing = errors.New("itch.io: attempt id is required")
	// ErrItchIOCodeMissing: no code was pasted.
	ErrItchIOCodeMissing = errors.New("itch.io: code is required")
	// ErrItchIOAttemptUnusable: the attempt id does not decrypt with this
	// server's key, is not an itch.io sign-in attempt, was started by another
	// user, is incomplete or has expired.
	ErrItchIOAttemptUnusable = errors.New("itch.io: sign-in attempt expired or unusable")
	// ErrItchIOCodeRejected: itch.io refused the code: wrong, already used,
	// expired, or from another attempt.
	ErrItchIOCodeRejected = errors.New("itch.io: the pasted code was refused")
	// ErrItchIOSignInFailed: itch.io could not be reached, or did not answer
	// as expected, while exchanging the code or reading the profile. The
	// error wraps the cause, for the log.
	ErrItchIOSignInFailed = errors.New("itch.io: sign-in failed")
)

// itchIOLoginTTL bounds how long a started sign-in can be finished: itch.io's
// codes expire after 10 minutes, and the code is shown only once the user has
// approved, so a little longer.
const itchIOLoginTTL = 15 * time.Minute

// itchIOLoginKind marks an attempt id as an itch.io sign-in attempt, so no
// other ciphertext made with the same key is ever read as one.
const itchIOLoginKind = "itch-io-login"

// maxItchIOAttemptIDLen bounds the attempt id the finish will decrypt.
const maxItchIOAttemptIDLen = 1024

// itchIOLoginAttempt is what finishing an itch.io sign-in needs: the PKCE
// verifier, who started it and until when. The browser holds it encrypted
// with the server's key as the attempt id, as for Amazon.
type itchIOLoginAttempt struct {
	Kind         string    `json:"kind"`
	CodeVerifier string    `json:"code_verifier"`
	UserID       string    `json:"user_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// ItchIOSignIn is a started itch.io sign-in: the itch.io page to open, and
// the attempt id to finish it with.
type ItchIOSignIn struct {
	LoginURL  string
	AttemptID string
}

// StartItchIOSignIn starts an itch.io sign-in for userID: a fresh PKCE
// verifier, sealed in the attempt id with userID and a 15-minute expiry, and
// the authorization page asking for its challenge. It calls nothing at
// itch.io.
func (c *Connections) StartItchIOSignIn(userID string) (ItchIOSignIn, error) {
	verifier, challenge, err := itchiosvc.NewPKCE()
	if err != nil {
		return ItchIOSignIn{}, fmt.Errorf("itch.io: generate pkce: %w", err)
	}
	raw, err := json.Marshal(itchIOLoginAttempt{
		Kind:         itchIOLoginKind,
		CodeVerifier: verifier,
		UserID:       userID,
		ExpiresAt:    c.itchIOLoginNow().Add(itchIOLoginTTL),
	})
	if err != nil {
		return ItchIOSignIn{}, fmt.Errorf("itch.io: marshal sign-in attempt: %w", err)
	}
	attemptID, err := c.encrypter.Encrypt(raw)
	if err != nil {
		return ItchIOSignIn{}, fmt.Errorf("itch.io: seal sign-in attempt: %w", err)
	}
	return ItchIOSignIn{LoginURL: itchiosvc.AuthorizeURL(challenge), AttemptID: attemptID}, nil
}

// ConnectItchIO finishes the sign-in attemptID carries with the code itch.io
// showed the user, reads the account's username and stores both as the
// user's itch.io Connection. It returns the username.
func (c *Connections) ConnectItchIO(ctx context.Context, userID, attemptID, code string) (string, error) {
	if attemptID == "" {
		return "", ErrItchIOAttemptIDMissing
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ErrItchIOCodeMissing
	}
	verifier, ok := c.openItchIOLogin(userID, attemptID)
	if !ok {
		return "", ErrItchIOAttemptUnusable
	}
	token, err := c.clients.ItchIO.ExchangeCode(ctx, code, verifier)
	if errors.Is(err, itchiosvc.ErrCodeRejected) {
		return "", fmt.Errorf("%w: %w", ErrItchIOCodeRejected, err)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrItchIOSignInFailed, err)
	}
	username, err := c.clients.ItchIO.Username(ctx, token)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrItchIOSignInFailed, err)
	}
	// itch.io issued the token; storing it does not depend on the caller
	// still waiting.
	creds := ItchIOCredentials{Token: token, Username: username}
	if err := c.Store(context.WithoutCancel(ctx), userID, "itch-io", creds); err != nil {
		return "", err
	}
	return username, nil
}

// openItchIOLogin returns the PKCE verifier an attempt id carries, when it
// decrypts with this server's key, is an itch.io sign-in attempt, was started
// by userID, is complete and has not expired.
func (c *Connections) openItchIOLogin(userID, attemptID string) (string, bool) {
	if len(attemptID) > maxItchIOAttemptIDLen {
		return "", false
	}
	raw, err := c.encrypter.Decrypt(attemptID)
	if err != nil {
		return "", false
	}
	var a itchIOLoginAttempt
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", false
	}
	if a.Kind != itchIOLoginKind || a.UserID != userID || a.CodeVerifier == "" ||
		a.ExpiresAt.IsZero() || !c.itchIOLoginNow().Before(a.ExpiresAt) {
		return "", false
	}
	return a.CodeVerifier, true
}

func (c *Connections) itchIOLoginNow() time.Time {
	if c.itchIOLoginClock != nil {
		return c.itchIOLoginClock()
	}
	return time.Now()
}

// SetItchIOLoginClockForTest replaces the clock itch.io sign-in attempts are
// stamped and expire by.
func (c *Connections) SetItchIOLoginClockForTest(now func() time.Time) {
	c.itchIOLoginClock = now
}

func itchIOAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[ItchIOCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	if creds.Token == "" {
		return nil, storefrontadapter.ErrCredentials
	}
	return itchiosvc.NewAdapter(s.clients.ItchIO, creds.Token), nil
}

func itchIOAccount(plain []byte) (string, error) {
	var creds ItchIOCredentials
	err := json.Unmarshal(plain, &creds)
	return creds.Username, err
}

// itchIOStoreURL is the stored page URL itself, when it is still an itch.io
// address: the link is set by the sync, never built from the game id.
func itchIOStoreURL(link string) string {
	u, _ := itchiosvc.PageURL(link)
	return u
}
