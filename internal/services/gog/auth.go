package gog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	clientID     = "46899977096215655"
	clientSecret = "9d85c43b1482497dbbce61f6e4aa173a433796eeae2ca8c5f6129f2dc4de46d9" //nolint:gosec // GOG Galaxy's public OAuth client secret, shipped in the official client; not a private secret
	redirectURI  = "https://embed.gog.com/on_login_success?origin=client"

	defaultAuthBase  = "https://login.gog.com"
	defaultTokenBase = "https://auth.gog.com" //nolint:gosec // public GOG endpoint URL, not a credential
	defaultEmbedBase = "https://embed.gog.com"
)

// TokenResponse holds the tokens and account identity returned by GOG auth.
type TokenResponse struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	UserID       string
	Username     string
}

type tokenAPIResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	UserID       string `json:"user_id"`
}

type userDataResponse struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
}

// The ways ParseAuthCode rejects a URL. internal/storefront words them for
// the user.
var (
	// ErrNotLoginURL: the input is a URL, but not GOG's login redirect.
	ErrNotLoginURL = errors.New("gog: not the login redirect URL")
	// ErrNoCodeInURL: the login redirect URL carries no code.
	ErrNoCodeInURL = errors.New("gog: login redirect URL has no code")
)

// ParseAuthCode extracts a GOG authorization code from user input. The input
// may be either a bare code or the full redirect URL the user lands on after
// logging in, e.g.:
//
//	https://embed.gog.com/on_login_success?origin=client&code=XXX
//
// If the input is a URL it must be the GOG redirect URL (host embed.gog.com,
// path /on_login_success) and carry a non-empty code query parameter;
// otherwise ErrNotLoginURL or ErrNoCodeInURL is returned. Input that is not
// a URL is treated as a bare code and returned trimmed, preserving the
// original paste-the-code flow.
func ParseAuthCode(input string) (string, error) {
	trimmed := strings.TrimSpace(input)

	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		// Not a URL — treat the whole input as a bare authorization code.
		return trimmed, nil
	}

	if !strings.EqualFold(u.Host, "embed.gog.com") || u.Path != "/on_login_success" {
		return "", ErrNotLoginURL
	}

	code := u.Query().Get("code")
	if code == "" {
		return "", ErrNoCodeInURL
	}

	return code, nil
}

// BuildAuthURL returns the GOG OAuth login URL. The user opens this in a
// browser, logs in, and the resulting redirect URL contains an auth code to
// paste back into the application.
func (c *Client) BuildAuthURL() string {
	params := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"layout":        {"client2"},
	}
	return c.authBase + "/auth?" + params.Encode()
}

// ExchangeCode exchanges a GOG authorization code for access and refresh
// tokens, then fetches the account username from /userData.json.
func (c *Client) ExchangeCode(ctx context.Context, code string) (*TokenResponse, error) {
	return c.postToken(ctx, url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
	})
}

// RefreshToken exchanges a refresh token for a new access/refresh token pair.
// Always store the returned RefreshToken — GOG may rotate it.
func (c *Client) RefreshToken(ctx context.Context, refreshToken string) (*TokenResponse, error) {
	return c.postToken(ctx, url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
}

func (c *Client) postToken(ctx context.Context, form url.Values) (*TokenResponse, error) {
	// GOG's token endpoint uses GET with query parameters, not POST with form body.
	endpoint := c.tokenBase + "/token"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		endpoint+"?"+form.Encode(), nil)
	if err != nil {
		// Never the URL: its query holds the credentials (#1528).
		return nil, errors.New("gog: build token request: invalid token URL")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// The client's *url.Error quotes the request URL, whose query holds
		// the client secret and the code or refresh token (#1528).
		if uerr, ok := errors.AsType[*url.Error](err); ok {
			uerr.URL = endpoint
		}
		return nil, fmt.Errorf("gog: token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrGOGAuthExpired
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gog: token HTTP %d", resp.StatusCode)
	}

	var apiResp tokenAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("gog: decode token response: %w", err)
	}

	username, err := c.fetchUsername(ctx, apiResp.AccessToken)
	if err != nil {
		// Non-fatal: proceed with empty username rather than failing the auth.
		username = ""
	}

	return &TokenResponse{
		AccessToken:  apiResp.AccessToken,
		RefreshToken: apiResp.RefreshToken,
		ExpiresIn:    apiResp.ExpiresIn,
		UserID:       apiResp.UserID,
		Username:     username,
	}, nil
}

func (c *Client) fetchUsername(ctx context.Context, accessToken string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		c.embedBase+"/userData.json", nil)
	if err != nil {
		return "", fmt.Errorf("gog: build userData request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("gog: userData request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gog: userData HTTP %d", resp.StatusCode)
	}

	var ud userDataResponse
	if err := json.NewDecoder(resp.Body).Decode(&ud); err != nil {
		return "", fmt.Errorf("gog: decode userData: %w", err)
	}
	return ud.Username, nil
}
