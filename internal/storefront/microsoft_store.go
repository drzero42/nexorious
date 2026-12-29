package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	microsoftstoresvc "github.com/drzero42/nexorious/internal/services/microsoftstore"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// MicrosoftStoreClient is the Microsoft calls connecting and syncing need.
// *microsoftstoresvc.Client implements it.
type MicrosoftStoreClient interface {
	microsoftstoresvc.LibraryClient
	// StartDeviceCode asks Microsoft for a sign-in code.
	StartDeviceCode(ctx context.Context) (microsoftstoresvc.DeviceCode, error)
	// PollDeviceCode asks once whether the user has entered the code.
	PollDeviceCode(ctx context.Context, deviceCode string) (microsoftstoresvc.Tokens, error)
	// Account returns the Xbox profile an access token belongs to.
	Account(ctx context.Context, accessToken string) (microsoftstoresvc.Account, error)
}

// MicrosoftStoreCredentials is a stored Microsoft Store Connection. A sync
// replaces RefreshToken with the one Microsoft returns and keeps Gamertag.
type MicrosoftStoreCredentials struct {
	RefreshToken string `json:"refresh_token"`
	Gamertag     string `json:"gamertag"`
}

// The ways StartMicrosoftStoreSignIn and ConnectMicrosoftStore stop short of
// a Connection. Nothing is stored after any of them.
var (
	// ErrMicrosoftStoreAttemptIDMissing: no attempt id was given.
	ErrMicrosoftStoreAttemptIDMissing = errors.New("microsoft store: attempt id is required")
	// ErrMicrosoftStoreAttemptUnusable: the attempt id does not decrypt with
	// this server's key, is not a Microsoft Store sign-in attempt, was
	// started by another user, is incomplete or has expired, or Microsoft
	// says its code has expired.
	ErrMicrosoftStoreAttemptUnusable = errors.New("microsoft store: sign-in attempt expired or unusable")
	// ErrMicrosoftStorePending: the user has not entered the code yet. The
	// same attempt can be finished later.
	ErrMicrosoftStorePending = errors.New("microsoft store: the code has not been entered yet")
	// ErrMicrosoftStoreDeclined: the user refused the sign-in at Microsoft.
	ErrMicrosoftStoreDeclined = errors.New("microsoft store: the sign-in was declined")
	// ErrMicrosoftStoreNoXboxProfile: the Microsoft account has no Xbox
	// profile, so it has no games to read.
	ErrMicrosoftStoreNoXboxProfile = errors.New("microsoft store: the account has no Xbox profile")
	// ErrMicrosoftStoreSignInFailed: Microsoft could not be reached, or did
	// not answer as expected. The error wraps the cause, for the log.
	ErrMicrosoftStoreSignInFailed = errors.New("microsoft store: sign-in failed")
)

// microsoftStoreLoginTTL is the longest a started sign-in can be finished,
// whatever lifetime Microsoft gives its code.
const microsoftStoreLoginTTL = 15 * time.Minute

// microsoftStoreLoginKind marks an attempt id as a Microsoft Store sign-in
// attempt, so no other ciphertext made with the same key is ever read as one.
const microsoftStoreLoginKind = "microsoft-store-login"

// maxMicrosoftStoreAttemptIDLen bounds the attempt id the finish will
// decrypt. Microsoft's device codes run to several hundred characters.
const maxMicrosoftStoreAttemptIDLen = 8192

// microsoftStoreLoginAttempt is what finishing a Microsoft Store sign-in
// needs: the device code, who started it and until when. The browser holds
// it encrypted with the server's key as the attempt id, as for Amazon.
type microsoftStoreLoginAttempt struct {
	Kind       string    `json:"kind"`
	DeviceCode string    `json:"device_code"`
	UserID     string    `json:"user_id"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// MicrosoftStoreSignIn is a started Microsoft Store sign-in: the code the
// user enters at VerificationURI, the attempt id to finish it with, and how
// often, and for how long, to ask whether they have.
type MicrosoftStoreSignIn struct {
	UserCode        string
	VerificationURI string
	AttemptID       string
	ExpiresIn       time.Duration
	Interval        time.Duration
}

// StartMicrosoftStoreSignIn starts a Microsoft Store sign-in for userID: it
// asks Microsoft for a code and seals the device code in the attempt id with
// userID and its expiry.
func (c *Connections) StartMicrosoftStoreSignIn(ctx context.Context, userID string) (MicrosoftStoreSignIn, error) {
	code, err := c.clients.MicrosoftStore.StartDeviceCode(ctx)
	if err != nil {
		return MicrosoftStoreSignIn{}, fmt.Errorf("%w: %w", ErrMicrosoftStoreSignInFailed, err)
	}
	ttl := time.Duration(code.ExpiresIn) * time.Second
	if ttl <= 0 || ttl > microsoftStoreLoginTTL {
		ttl = microsoftStoreLoginTTL
	}
	interval := time.Duration(code.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	raw, err := json.Marshal(microsoftStoreLoginAttempt{ //nolint:gosec // marshaled only to be encrypted; never logged
		Kind:       microsoftStoreLoginKind,
		DeviceCode: code.DeviceCode,
		UserID:     userID,
		ExpiresAt:  c.microsoftStoreLoginNow().Add(ttl),
	})
	if err != nil {
		return MicrosoftStoreSignIn{}, fmt.Errorf("microsoft store: marshal sign-in attempt: %w", err)
	}
	attemptID, err := c.encrypter.Encrypt(raw)
	if err != nil {
		return MicrosoftStoreSignIn{}, fmt.Errorf("microsoft store: seal sign-in attempt: %w", err)
	}
	return MicrosoftStoreSignIn{
		UserCode:        code.UserCode,
		VerificationURI: code.VerificationURI,
		AttemptID:       attemptID,
		ExpiresIn:       ttl,
		Interval:        interval,
	}, nil
}

// ConnectMicrosoftStore asks Microsoft whether the user has entered the code
// of the sign-in attemptID carries. When they have, it reads the account's
// gamertag, stores the refresh token as the user's Microsoft Store
// Connection and returns the gamertag. Until then it returns
// ErrMicrosoftStorePending, and the same attempt can be asked about again.
func (c *Connections) ConnectMicrosoftStore(ctx context.Context, userID, attemptID string) (string, error) {
	if attemptID == "" {
		return "", ErrMicrosoftStoreAttemptIDMissing
	}
	deviceCode, ok := c.openMicrosoftStoreLogin(userID, attemptID)
	if !ok {
		return "", ErrMicrosoftStoreAttemptUnusable
	}
	tokens, err := c.clients.MicrosoftStore.PollDeviceCode(ctx, deviceCode)
	switch {
	case errors.Is(err, microsoftstoresvc.ErrAuthorizationPending):
		return "", ErrMicrosoftStorePending
	case errors.Is(err, microsoftstoresvc.ErrCodeExpired):
		return "", ErrMicrosoftStoreAttemptUnusable
	case errors.Is(err, microsoftstoresvc.ErrCodeDeclined):
		return "", ErrMicrosoftStoreDeclined
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrMicrosoftStoreSignInFailed, err)
	}
	if tokens.RefreshToken == "" {
		return "", fmt.Errorf("%w: Microsoft sent no refresh token", ErrMicrosoftStoreSignInFailed)
	}
	// Microsoft has spent the code: from here the caller going away must not
	// lose the sign-in.
	ctx = context.WithoutCancel(ctx)
	account, err := c.clients.MicrosoftStore.Account(ctx, tokens.AccessToken)
	if errors.Is(err, microsoftstoresvc.ErrNoXboxProfile) {
		return "", ErrMicrosoftStoreNoXboxProfile
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrMicrosoftStoreSignInFailed, err)
	}
	creds := MicrosoftStoreCredentials{RefreshToken: tokens.RefreshToken, Gamertag: account.Gamertag}
	if err := c.Store(ctx, userID, microsoftstoresvc.Slug, creds); err != nil {
		return "", err
	}
	return account.Gamertag, nil
}

// openMicrosoftStoreLogin returns the device code an attempt id carries, when
// it decrypts with this server's key, is a Microsoft Store sign-in attempt,
// was started by userID, is complete and has not expired.
func (c *Connections) openMicrosoftStoreLogin(userID, attemptID string) (string, bool) {
	if len(attemptID) > maxMicrosoftStoreAttemptIDLen {
		return "", false
	}
	raw, err := c.encrypter.Decrypt(attemptID)
	if err != nil {
		return "", false
	}
	var a microsoftStoreLoginAttempt
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", false
	}
	if a.Kind != microsoftStoreLoginKind || a.UserID != userID || a.DeviceCode == "" ||
		a.ExpiresAt.IsZero() || !c.microsoftStoreLoginNow().Before(a.ExpiresAt) {
		return "", false
	}
	return a.DeviceCode, true
}

func (c *Connections) microsoftStoreLoginNow() time.Time {
	if c.microsoftStoreLoginClock != nil {
		return c.microsoftStoreLoginClock()
	}
	return time.Now()
}

// SetMicrosoftStoreLoginClockForTest replaces the clock Microsoft Store
// sign-in attempts are stamped and expire by.
func (c *Connections) SetMicrosoftStoreLoginClockForTest(now func() time.Time) {
	c.microsoftStoreLoginClock = now
}

func microsoftStoreAdapter(s *signIn) (storefrontadapter.Adapter, error) {
	creds, err := decode[MicrosoftStoreCredentials](s.plaintext)
	if err != nil {
		return nil, err
	}
	if creds.RefreshToken == "" {
		return nil, storefrontadapter.ErrCredentials
	}
	onNewRefreshToken := func(refreshToken string) error {
		creds.RefreshToken = refreshToken
		plain, err := json.Marshal(creds) //nolint:gosec // marshaled only to be encrypted before storage; never logged or returned
		if err != nil {
			return err
		}
		return s.save(plain)
	}
	return microsoftstoresvc.NewAdapter(s.clients.MicrosoftStore, creds.RefreshToken, onNewRefreshToken), nil
}

func microsoftStoreAccount(plain []byte) (string, error) {
	var creds MicrosoftStoreCredentials
	err := json.Unmarshal(plain, &creds)
	return creds.Gamertag, err
}

// microsoftStoreProductID is the shape of a Store product id.
var microsoftStoreProductID = regexp.MustCompile(`^[0-9A-Za-z]{12}$`)

// microsoftStoreURL is the product's Store page, which Microsoft redirects to
// the visitor's own locale. The store link is the product id the sync
// stored.
func microsoftStoreURL(link string) string {
	if !microsoftStoreProductID.MatchString(link) {
		return ""
	}
	return "https://www.microsoft.com/store/productId/" + link
}
