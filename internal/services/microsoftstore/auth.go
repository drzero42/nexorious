package microsoftstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// ClientID is xbox.com's own public Microsoft account client. It has no
	// secret, and the Store's Collections service answers it with the
	// account's real list.
	ClientID = "1f907974-e22b-4810-a9de-d9647380c97e"
	// Scope asks for Xbox Live sign-in and a refresh token.
	Scope = "XboxLive.signin offline_access"

	relyingPartyAuth  = "http://auth.xboxlive.com"
	relyingPartyXbox  = "http://xboxlive.com"
	relyingPartyStore = "http://mp.microsoft.com/"

	// xErrNoXboxProfile is XSTS's code for a Microsoft account that has
	// never made an Xbox profile.
	xErrNoXboxProfile = 2148916233

	// maxBody bounds any answer read from Microsoft.
	maxBody = 32 << 20
)

// Endpoints are the base URLs of the services the Client calls.
type Endpoints struct {
	Login       string // Microsoft account sign-in
	UserAuth    string // Xbox user token
	XSTS        string // Xbox security tokens
	Collections string // the Store's Collections service
	Catalog     string // the Store's public catalog
	TitleHub    string // Xbox play history
	XboxWeb     string // xbox.com's own service, for what the account may do with a product
}

// DefaultEndpoints are Microsoft's.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		Login:       "https://login.microsoftonline.com",
		UserAuth:    "https://user.auth.xboxlive.com",
		XSTS:        "https://xsts.auth.xboxlive.com",
		Collections: "https://collections.mp.microsoft.com",
		Catalog:     "https://displaycatalog.mp.microsoft.com",
		TitleHub:    "https://titlehub.xboxlive.com",
		XboxWeb:     "https://emerald.xboxservices.com",
	}
}

// The ways a sign-in can stop short of tokens.
var (
	// ErrAuthorizationPending: the user has not entered the code yet.
	ErrAuthorizationPending = errors.New("microsoft store: the code has not been entered yet")
	// ErrCodeExpired: the code expired before the user entered it.
	ErrCodeExpired = errors.New("microsoft store: the code expired")
	// ErrCodeDeclined: the user refused the sign-in.
	ErrCodeDeclined = errors.New("microsoft store: the sign-in was declined")
	// ErrNoXboxProfile: the Microsoft account has no Xbox profile.
	ErrNoXboxProfile = errors.New("microsoft store: the account has no Xbox profile")
)

// Client reaches Microsoft's sign-in, Xbox and Store services.
type Client struct {
	httpClient *http.Client
	endpoints  Endpoints
}

// NewClient returns a Client for Microsoft's services.
func NewClient() *Client { return NewClientWithEndpoints(DefaultEndpoints()) }

// NewClientWithEndpoints returns a Client for other base URLs (tests).
func NewClientWithEndpoints(e Endpoints) *Client {
	return &Client{
		httpClient: &http.Client{Transport: observability.HTTPTransport()},
		endpoints:  e,
	}
}

// DeviceCode is a started sign-in: the code the user enters at
// VerificationURI, and the device code PollDeviceCode asks about.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"` // seconds
	Interval        int    `json:"interval"`   // seconds between polls
}

// Tokens are a Microsoft account access token and the refresh token that
// replaces the one used to get it.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// StartDeviceCode asks Microsoft for a sign-in code.
func (c *Client) StartDeviceCode(ctx context.Context) (DeviceCode, error) {
	var out DeviceCode
	status, body, err := c.postForm(ctx, c.endpoints.Login+"/consumers/oauth2/v2.0/devicecode", url.Values{
		"client_id": {ClientID},
		"scope":     {Scope},
	})
	if err != nil {
		return out, fmt.Errorf("microsoft store: start sign-in: %w", err)
	}
	if status != http.StatusOK {
		return out, fmt.Errorf("microsoft store: start sign-in: status %d: %s", status, oauthError(body))
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, fmt.Errorf("microsoft store: start sign-in: %w", err)
	}
	if out.DeviceCode == "" || out.UserCode == "" || out.VerificationURI == "" {
		return out, errors.New("microsoft store: start sign-in: the answer has no code")
	}
	return out, nil
}

// PollDeviceCode asks once whether the user has entered the code. It returns
// ErrAuthorizationPending while they have not, and ErrCodeExpired or
// ErrCodeDeclined when the sign-in can no longer be finished.
func (c *Client) PollDeviceCode(ctx context.Context, deviceCode string) (Tokens, error) {
	status, body, err := c.postForm(ctx, c.endpoints.Login+"/consumers/oauth2/v2.0/token", url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"client_id":   {ClientID},
		"device_code": {deviceCode},
	})
	if err != nil {
		return Tokens{}, fmt.Errorf("microsoft store: finish sign-in: %w", err)
	}
	if status != http.StatusOK {
		switch code := oauthError(body); code {
		case "authorization_pending", "slow_down":
			return Tokens{}, ErrAuthorizationPending
		case "expired_token", "bad_verification_code":
			return Tokens{}, ErrCodeExpired
		case "authorization_declined", "access_denied":
			return Tokens{}, ErrCodeDeclined
		default:
			return Tokens{}, fmt.Errorf("microsoft store: finish sign-in: status %d: %s", status, code)
		}
	}
	return decodeTokens(body, "finish sign-in")
}

// Refresh trades a refresh token for a new access token and the refresh
// token that replaces it. A refresh token Microsoft refuses is
// storefrontadapter.ErrCredentials.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	status, body, err := c.postForm(ctx, c.endpoints.Login+"/consumers/oauth2/v2.0/token", url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {ClientID},
		"refresh_token": {refreshToken},
		"scope":         {Scope},
	})
	if err != nil {
		return Tokens{}, fmt.Errorf("microsoft store: refresh sign-in: %w", err)
	}
	if status != http.StatusOK {
		code := oauthError(body)
		if status == http.StatusBadRequest || status == http.StatusUnauthorized {
			return Tokens{}, fmt.Errorf("%w: microsoft store: refresh sign-in: %s", storefrontadapter.ErrCredentials, code)
		}
		return Tokens{}, fmt.Errorf("microsoft store: refresh sign-in: status %d: %s", status, code)
	}
	tok, err := decodeTokens(body, "refresh sign-in")
	if err != nil {
		return Tokens{}, err
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = refreshToken
	}
	return tok, nil
}

func decodeTokens(body []byte, what string) (Tokens, error) {
	var tok Tokens
	if err := json.Unmarshal(body, &tok); err != nil {
		return Tokens{}, fmt.Errorf("microsoft store: %s: %w", what, err)
	}
	if tok.AccessToken == "" {
		return Tokens{}, fmt.Errorf("microsoft store: %s: the answer has no access token", what)
	}
	return tok, nil
}

// oauthError is the error code of a refused token request, never its
// description: that can name the account.
func oauthError(body []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil || e.Error == "" {
		return "no error code in the answer"
	}
	return e.Error
}

// Account is the Xbox profile an access token belongs to.
type Account struct {
	XUID     string
	Gamertag string
}

// xboxToken is one Xbox token with the claims it carries.
type xboxToken struct {
	Token         string `json:"Token"`
	DisplayClaims struct {
		XUI []struct {
			UserHash string `json:"uhs"`
			XUID     string `json:"xid"`
			Gamertag string `json:"gtg"`
		} `json:"xui"`
	} `json:"DisplayClaims"`
}

func (t xboxToken) userHash() string {
	if len(t.DisplayClaims.XUI) == 0 {
		return ""
	}
	return t.DisplayClaims.XUI[0].UserHash
}

// session is what the calls of one fetch need.
type session struct {
	account           Account
	authorization     string // the XBL3.0 header for the Store
	xboxAuthorization string // the XBL3.0 header for Xbox services
}

// Account returns the Xbox profile accessToken belongs to. An account with
// none gives ErrNoXboxProfile.
func (c *Client) Account(ctx context.Context, accessToken string) (Account, error) {
	user, err := c.userToken(ctx, accessToken)
	if err != nil {
		return Account{}, err
	}
	account, _, err := c.account(ctx, user)
	return account, err
}

// account returns the profile a user token belongs to, with the XBL3.0
// header Xbox services accept for it.
func (c *Client) account(ctx context.Context, user xboxToken) (Account, string, error) {
	xbox, err := c.xsts(ctx, user.Token, relyingPartyXbox)
	if err != nil {
		return Account{}, "", err
	}
	if len(xbox.DisplayClaims.XUI) == 0 || xbox.DisplayClaims.XUI[0].XUID == "" || xbox.userHash() == "" {
		return Account{}, "", errors.New("microsoft store: the Xbox token names no account")
	}
	claims := xbox.DisplayClaims.XUI[0]
	return Account{XUID: claims.XUID, Gamertag: claims.Gamertag}, "XBL3.0 x=" + xbox.userHash() + ";" + xbox.Token, nil
}

// signIn runs the Xbox token chain for one fetch.
func (c *Client) signIn(ctx context.Context, accessToken string) (session, error) {
	user, err := c.userToken(ctx, accessToken)
	if err != nil {
		return session{}, err
	}
	account, xboxAuthorization, err := c.account(ctx, user)
	if err != nil {
		return session{}, err
	}
	store, err := c.xsts(ctx, user.Token, relyingPartyStore)
	if err != nil {
		return session{}, err
	}
	if store.Token == "" || store.userHash() == "" {
		return session{}, errors.New("microsoft store: the Store token is incomplete")
	}
	return session{
		account:           account,
		authorization:     "XBL3.0 x=" + store.userHash() + ";" + store.Token,
		xboxAuthorization: xboxAuthorization,
	}, nil
}

func (c *Client) userToken(ctx context.Context, accessToken string) (xboxToken, error) {
	var out xboxToken
	status, _, err := c.postJSON(ctx, c.endpoints.UserAuth+"/user/authenticate", xboxHeaders(), map[string]any{
		"RelyingParty": relyingPartyAuth,
		"TokenType":    "JWT",
		"Properties": map[string]any{
			"AuthMethod": "RPS",
			"SiteName":   "user.auth.xboxlive.com",
			"RpsTicket":  "d=" + accessToken,
		},
	}, &out)
	if err != nil {
		return out, fmt.Errorf("microsoft store: Xbox user token: %w", err)
	}
	if status != http.StatusOK || out.Token == "" {
		return out, fmt.Errorf("microsoft store: Xbox user token: status %d", status)
	}
	return out, nil
}

func (c *Client) xsts(ctx context.Context, userToken, relyingParty string) (xboxToken, error) {
	var out xboxToken
	status, body, err := c.postJSON(ctx, c.endpoints.XSTS+"/xsts/authorize", xboxHeaders(), map[string]any{
		"RelyingParty": relyingParty,
		"TokenType":    "JWT",
		"Properties": map[string]any{
			"SandboxId":  "RETAIL",
			"UserTokens": []string{userToken},
		},
	}, &out)
	if err != nil {
		return out, fmt.Errorf("microsoft store: Xbox token for %s: %w", relyingParty, err)
	}
	if status == http.StatusUnauthorized {
		var refusal struct {
			XErr int64 `json:"XErr"`
		}
		_ = json.Unmarshal(body, &refusal) //nolint:errcheck // an answer without a code is reported as code 0
		if refusal.XErr == xErrNoXboxProfile {
			return out, ErrNoXboxProfile
		}
		return out, fmt.Errorf("microsoft store: Xbox token for %s: refused with code %d", relyingParty, refusal.XErr)
	}
	if status != http.StatusOK || out.Token == "" {
		return out, fmt.Errorf("microsoft store: Xbox token for %s: status %d", relyingParty, status)
	}
	return out, nil
}

func xboxHeaders() http.Header {
	return http.Header{"X-Xbl-Contract-Version": {"1"}}
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return c.do(req)
}

// postJSON posts body as JSON and decodes a 200 answer into out. Any other
// status is returned with the raw answer and out untouched.
func (c *Client) postJSON(ctx context.Context, endpoint string, header http.Header, body, out any) (int, []byte, error) {
	raw, err := json.Marshal(body) //nolint:gosec // sent to Microsoft only; never logged
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	maps.Copy(req.Header, header)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	status, answer, err := c.do(req)
	if err != nil {
		return 0, nil, err
	}
	if status == http.StatusOK {
		if err := json.Unmarshal(answer, out); err != nil {
			return status, answer, fmt.Errorf("decode answer: %w", err)
		}
	}
	return status, answer, nil
}

func (c *Client) do(req *http.Request) (int, []byte, error) {
	resp, err := c.httpClient.Do(req) //nolint:gosec // the host is one of the Client's fixed endpoints
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}
