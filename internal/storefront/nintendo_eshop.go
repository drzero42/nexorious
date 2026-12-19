package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	nintendoeshopsvc "github.com/drzero42/nexorious/internal/services/nintendoeshop"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// NintendoEShopClient is the Nintendo calls connecting and syncing need.
// *nintendoeshopsvc.Client implements it.
type NintendoEShopClient interface {
	nintendoeshopsvc.LibraryClient
	// ExchangeCode trades the session token code and its PKCE verifier for
	// a session token.
	ExchangeCode(ctx context.Context, code, verifier string) (string, error)
}

// NintendoEShopCredentials is a stored Nintendo eShop Connection: the
// session token, which lasts two years and is never replaced.
type NintendoEShopCredentials struct {
	SessionToken string `json:"session_token"`
}

// The ways StartNintendoEShopSignIn and ConnectNintendoEShop reject a
// sign-in. Nothing is stored after any of them.
var (
	// ErrNintendoEShopAttemptIDMissing: no attempt id was given.
	ErrNintendoEShopAttemptIDMissing = errors.New("nintendo eshop: attempt id is required")
	// ErrNintendoEShopLinkMissing: no link was pasted.
	ErrNintendoEShopLinkMissing = errors.New("nintendo eshop: the sign-in link is required")
	// ErrNintendoEShopNotASignInLink: the pasted text is not the "Select
	// this person" button's link.
	ErrNintendoEShopNotASignInLink = errors.New("nintendo eshop: not the sign-in link")
	// ErrNintendoEShopAttemptUnusable: the attempt id does not decrypt with
	// this server's key, is not a Nintendo sign-in attempt, was started by
	// another user, is incomplete or has expired.
	ErrNintendoEShopAttemptUnusable = errors.New("nintendo eshop: sign-in attempt expired or unusable")
	// ErrNintendoEShopCodeRejected: Nintendo refused the link's code: already
	// used, expired, or from another attempt.
	ErrNintendoEShopCodeRejected = errors.New("nintendo eshop: the pasted link was refused")
	// ErrNintendoEShopSignInFailed: Nintendo could not be reached, or did not
	// answer as expected. The error wraps the cause, for the log.
	ErrNintendoEShopSignInFailed = errors.New("nintendo eshop: sign-in failed")
)

// nintendoEShopLoginTTL bounds how long a started sign-in can be finished.
const nintendoEShopLoginTTL = 15 * time.Minute

// nintendoEShopLoginKind marks an attempt id as a Nintendo sign-in attempt,
// so no other ciphertext made with the same key is ever read as one.
const nintendoEShopLoginKind = "nintendo-eshop-login"

// maxNintendoEShopAttemptIDLen bounds the attempt id the finish will decrypt.
const maxNintendoEShopAttemptIDLen = 1024

// nintendoEShopLoginAttempt is what finishing a Nintendo sign-in needs: the
// PKCE verifier, who started it and until when. The browser holds it
// encrypted with the server's key as the attempt id, as for itch.io.
type nintendoEShopLoginAttempt struct {
	Kind         string    `json:"kind"`
	CodeVerifier string    `json:"code_verifier"`
	UserID       string    `json:"user_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// NintendoEShopSignIn is a started Nintendo sign-in: Nintendo's page to
// open, and the attempt id to finish it with.
type NintendoEShopSignIn struct {
	LoginURL  string
	AttemptID string
}

// StartNintendoEShopSignIn starts a Nintendo sign-in for userID: a fresh
// PKCE verifier, sealed in the attempt id with userID and a 15-minute
// expiry, and Nintendo's sign-in page asking for its challenge. It calls
// nothing at Nintendo.
func (c *Connections) StartNintendoEShopSignIn(userID string) (NintendoEShopSignIn, error) {
	verifier, challenge, err := nintendoeshopsvc.NewPKCE()
	if err != nil {
		return NintendoEShopSignIn{}, fmt.Errorf("nintendo eshop: generate pkce: %w", err)
	}
	raw, err := json.Marshal(nintendoEShopLoginAttempt{
		Kind:         nintendoEShopLoginKind,
		CodeVerifier: verifier,
		UserID:       userID,
		ExpiresAt:    c.nintendoEShopLoginNow().Add(nintendoEShopLoginTTL),
	})
	if err != nil {
		return NintendoEShopSignIn{}, fmt.Errorf("nintendo eshop: marshal sign-in attempt: %w", err)
	}
	attemptID, err := c.encrypter.Encrypt(raw)
	if err != nil {
		return NintendoEShopSignIn{}, fmt.Errorf("nintendo eshop: seal sign-in attempt: %w", err)
	}
	return NintendoEShopSignIn{LoginURL: nintendoeshopsvc.AuthorizeURL(challenge), AttemptID: attemptID}, nil
}

// ConnectNintendoEShop finishes the sign-in attemptID carries with the link
// the user copied from the "Select this person" button, and stores the
// session token as the user's Nintendo eShop Connection.
func (c *Connections) ConnectNintendoEShop(ctx context.Context, userID, attemptID, link string) error {
	if attemptID == "" {
		return ErrNintendoEShopAttemptIDMissing
	}
	link = strings.TrimSpace(link)
	if link == "" {
		return ErrNintendoEShopLinkMissing
	}
	code, err := nintendoeshopsvc.SessionTokenCode(link)
	if err != nil {
		return ErrNintendoEShopNotASignInLink
	}
	verifier, ok := c.openNintendoEShopLogin(userID, attemptID)
	if !ok {
		return ErrNintendoEShopAttemptUnusable
	}
	sessionToken, err := c.clients.NintendoEShop.ExchangeCode(ctx, code, verifier)
	if errors.Is(err, nintendoeshopsvc.ErrCodeRejected) {
		return fmt.Errorf("%w: %w", ErrNintendoEShopCodeRejected, err)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNintendoEShopSignInFailed, err)
	}
	// Nintendo has spent the code; storing the token does not depend on the
	// caller still waiting.
	creds := NintendoEShopCredentials{SessionToken: sessionToken}
	return c.Store(context.WithoutCancel(ctx), userID, nintendoeshopsvc.Slug, creds)
}

// openNintendoEShopLogin returns the PKCE verifier an attempt id carries,
// when it decrypts with this server's key, is a Nintendo sign-in attempt,
// was started by userID, is complete and has not expired.
func (c *Connections) openNintendoEShopLogin(userID, attemptID string) (string, bool) {
	if len(attemptID) > maxNintendoEShopAttemptIDLen {
		return "", false
	}
	raw, err := c.encrypter.Decrypt(attemptID)
	if err != nil {
		return "", false
	}
	var a nintendoEShopLoginAttempt
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", false
	}
	if a.Kind != nintendoEShopLoginKind || a.UserID != userID || a.CodeVerifier == "" ||
		a.ExpiresAt.IsZero() || !c.nintendoEShopLoginNow().Before(a.ExpiresAt) {
		return "", false
	}
	return a.CodeVerifier, true
}

func (c *Connections) nintendoEShopLoginNow() time.Time {
	if c.nintendoEShopLoginClock != nil {
		return c.nintendoEShopLoginClock()
	}
	return time.Now()
}

// SetNintendoEShopLoginClockForTest replaces the clock Nintendo sign-in
// attempts are stamped and expire by.
func (c *Connections) SetNintendoEShopLoginClockForTest(now func() time.Time) {
	c.nintendoEShopLoginClock = now
}

func nintendoEShopAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[NintendoEShopCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	if creds.SessionToken == "" {
		return nil, storefrontadapter.ErrCredentials
	}
	return nintendoeshopsvc.NewAdapter(s.clients.NintendoEShop, creds.SessionToken), nil
}
