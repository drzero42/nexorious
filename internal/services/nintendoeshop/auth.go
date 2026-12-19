package nintendoeshop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	// ClientID is the Nintendo app whose sign-in Nexorious uses: Nintendo's
	// own phone app for Nintendo Accounts, as nintendo-go does. It is public.
	ClientID = "5c38e31cd085304b"
	// redirectURI is the app's own address. A browser cannot open it, so the
	// user copies it from the "Select this person" button instead.
	redirectURI = "npf" + ClientID + "://auth"
	// scopes are the ones Nintendo's app asks for; the ID token they give
	// carries the country the card list needs.
	scopes = "openid user user.mii user.email user.links[].id"

	defaultAccountsBase = "https://accounts.nintendo.com"
	// appUserAgent is the phone app's, which the accounts endpoints expect.
	appUserAgent = "com.nintendo.znej/3.0.3 (iOS/26.0.1)"
)

// ErrNotASignInLink: the pasted text is not the "Select this person"
// button's link, or has no session token code in it.
var ErrNotASignInLink = errors.New("nintendo: not the sign-in link of the \"Select this person\" button")

// ErrCodeRejected: Nintendo refused to exchange the code (wrong, already
// used, expired, or for another verifier).
var ErrCodeRejected = errors.New("nintendo: session token code rejected")

// NewPKCE returns a fresh PKCE verifier and its S256 challenge.
func NewPKCE() (verifier, challenge string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:]), nil
}

// AuthorizeURL is Nintendo's sign-in page asking for challenge. It ends on
// the page with the "Select this person" button, straight away for a
// browser already signed in to Nintendo.
func AuthorizeURL(challenge string) string {
	q := url.Values{
		"client_id":                           {ClientID},
		"redirect_uri":                        {redirectURI},
		"response_type":                       {"session_token_code"},
		"scope":                               {scopes},
		"session_token_code_challenge":        {challenge},
		"session_token_code_challenge_method": {"S256"},
		"state":                               {rand.Text()},
		"theme":                               {"login_form"},
	}
	return defaultAccountsBase + "/connect/1.0.0/authorize?" + q.Encode()
}

// SessionTokenCode returns the session token code in the button's link
// (npf5c38e31cd085304b://auth#…session_token_code=…). Anything else gives
// ErrNotASignInLink.
func SessionTokenCode(link string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Scheme+"://"+u.Host != redirectURI {
		return "", ErrNotASignInLink
	}
	frag, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return "", ErrNotASignInLink
	}
	code := frag.Get("session_token_code")
	if code == "" {
		return "", ErrNotASignInLink
	}
	return code, nil
}

// ExchangeCode trades the session token code and its PKCE verifier for a
// session token, which lasts two years and is not replaced when used. A code
// Nintendo refuses gives ErrCodeRejected.
func (c *Client) ExchangeCode(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"client_id":                   {ClientID},
		"session_token_code":          {code},
		"session_token_code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.accountsBase+"/connect/1.0.0/api/session_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var out struct {
		SessionToken string `json:"session_token"`
	}
	status, err := c.doJSON(req, appUserAgent, &out)
	if err != nil {
		if status/100 == 4 {
			return "", fmt.Errorf("%w: %w", ErrCodeRejected, err)
		}
		return "", fmt.Errorf("nintendo: exchange code: %w", err)
	}
	if out.SessionToken == "" {
		return "", errors.New("nintendo: exchange code: no session token in the answer")
	}
	return out.SessionToken, nil
}

// doJSON sends req and decodes a 2xx JSON answer into out. Any other status
// is an error carrying the status, never the body, which may hold a token.
func (c *Client) doJSON(req *http.Request, userAgent string, out any) (int, error) {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("decode answer: %w", err)
	}
	return resp.StatusCode, nil
}
