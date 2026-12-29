package itchio

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	goitchio "github.com/itchio/go-itchio"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// ClientID is Nexorious's shared itch.io OAuth app, registered on the
	// project's own itch.io account. It is public: PKCE apps have no secret.
	ClientID = "9b667c92b223919d03082f8599432114"
	// RedirectURI is the out-of-band redirect, the only one the app has:
	// itch.io shows the user the code to paste.
	RedirectURI = "urn:ietf:wg:oauth:2.0:oob"
	// Scopes reads the owned games and the account's profile, nothing else.
	Scopes = "profile:owned profile:me"

	authorizeEndpoint = "https://itch.io/user/oauth"
	defaultAPIBase    = "https://api.itch.io"

	// perPage is owned-keys' largest page.
	perPage = 500
	// maxPages bounds a library fetch that never reaches an empty page.
	maxPages = 1000

	// PlatformWebBrowser is the Web browser platform's slug.
	PlatformWebBrowser = "web-browser"
)

// ErrCodeRejected: itch.io refused to exchange the pasted code (wrong,
// used, expired, or for another verifier).
var ErrCodeRejected = errors.New("itch.io: code rejected")

// Client reaches the itch.io API through go-itchio on the traced HTTP client.
type Client struct {
	httpClient *http.Client
	apiBase    string
}

// NewClient returns a Client for api.itch.io.
func NewClient() *Client { return NewClientWithURL(defaultAPIBase) }

// NewClientWithURL returns a Client for another API base URL (tests).
func NewClientWithURL(apiBase string) *Client {
	return &Client{
		httpClient: &http.Client{Transport: observability.HTTPTransport()},
		apiBase:    apiBase,
	}
}

// api returns a go-itchio client authorized with token; an empty token sends
// no Authorization header (the code exchange).
func (c *Client) api(token string) *goitchio.Client {
	api := goitchio.ClientWithKey("")
	if token != "" {
		api.Key = "Bearer " + token
	}
	api.HTTPClient = c.httpClient
	api.UserAgent = "nexorious"
	api.SetServer(c.apiBase)
	api.OnOutgoingRequest(func(req *http.Request) {
		if req.Header.Get("Authorization") == "" {
			req.Header.Del("Authorization")
		}
	})
	return api
}

// NewPKCE returns a fresh PKCE verifier and its S256 challenge.
func NewPKCE() (verifier, challenge string, err error) {
	return goitchio.GeneratePKCE()
}

// AuthorizeURL is the itch.io page that asks the user to approve Nexorious
// with challenge, then shows the code to paste.
func AuthorizeURL(challenge string) string {
	q := url.Values{
		"client_id":             {ClientID},
		"scope":                 {Scopes},
		"response_type":         {"code"},
		"redirect_uri":          {RedirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	return authorizeEndpoint + "?" + q.Encode()
}

// ExchangeCode trades the pasted code and its PKCE verifier for a token.
// A code itch.io refuses gives ErrCodeRejected.
func (c *Client) ExchangeCode(ctx context.Context, code, verifier string) (string, error) {
	resp, err := c.api("").ExchangeOAuthCode(ctx, goitchio.ExchangeOAuthCodeParams{
		Code:         code,
		CodeVerifier: verifier,
		RedirectURI:  RedirectURI,
		ClientID:     ClientID,
	})
	if err != nil {
		if status(err)/100 == 4 {
			return "", fmt.Errorf("%w: %w", ErrCodeRejected, err)
		}
		return "", fmt.Errorf("itch.io: exchange code: %w", err)
	}
	token := resp.AccessToken
	if token == "" && resp.Key != nil {
		token = resp.Key.Key
	}
	if token == "" {
		return "", errors.New("itch.io: exchange code: no token in the answer")
	}
	return token, nil
}

// Username returns the username of the account token belongs to. A 403 is
// storefrontadapter.ErrCredentials.
func (c *Client) Username(ctx context.Context, token string) (string, error) {
	resp, err := c.api(token).GetProfile(ctx)
	if err != nil {
		return "", apiError("read profile", err)
	}
	if resp.User == nil {
		return "", errors.New("itch.io: profile has no user")
	}
	return resp.User.Username, nil
}

// GetLibrary pages owned-keys until a page comes back empty and hands each
// page's new games to onBatch.
func (c *Client) GetLibrary(ctx context.Context, token string, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	api := c.api(token)
	seen := make(map[int64]struct{})
	for page := int64(1); page <= maxPages; page++ {
		resp, err := api.ListProfileOwnedKeys(ctx, goitchio.ListProfileOwnedKeysParams{Page: page, PerPage: perPage})
		if err != nil {
			return apiError(fmt.Sprintf("owned keys page %d", page), err)
		}
		if len(resp.OwnedKeys) == 0 {
			return nil
		}
		var batch []storefrontadapter.ExternalGameEntry
		for _, key := range resp.OwnedKeys {
			if key == nil || key.Game == nil || key.Game.Classification != goitchio.GameClassificationGame {
				continue
			}
			if _, dup := seen[key.Game.ID]; dup {
				continue
			}
			seen[key.Game.ID] = struct{}{}
			batch = append(batch, entry(key.Game))
		}
		if len(batch) > 0 {
			if err := onBatch(batch); err != nil {
				return err
			}
		}
	}
	return &storefrontadapter.IncompleteLibraryError{Message: fmt.Sprintf("itch.io listed more than %d pages of owned keys; sync again later", maxPages)}
}

// entry is one owned game as the sync sees it.
func entry(g *goitchio.Game) storefrontadapter.ExternalGameEntry {
	var platforms []string
	if len(g.Platforms.Windows) > 0 {
		platforms = append(platforms, "pc-windows")
	}
	if len(g.Platforms.OSX) > 0 {
		platforms = append(platforms, "mac")
	}
	if len(g.Platforms.Linux) > 0 {
		platforms = append(platforms, "pc-linux")
	}
	if g.Type == goitchio.GameTypeHTML {
		platforms = append(platforms, PlatformWebBrowser)
	}
	link, _ := PageURL(g.URL)
	id := strconv.FormatInt(g.ID, 10)
	return storefrontadapter.ExternalGameEntry{
		ExternalID:      id,
		Title:           g.Title,
		Platforms:       platforms,
		OwnershipStatus: enum.OwnershipOwned,
		StoreLink:       link,
		IGDBStoreID:     id,
	}
}

// PageURL returns raw when it is an https address on itch.io or one of its
// subdomains, the only kind of page URL itch.io gives a game.
func PageURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "itch.io" && !strings.HasSuffix(host, ".itch.io") {
		return "", false
	}
	return raw, true
}

// status is the HTTP status go-itchio reports for err, or 0.
func status(err error) int {
	if ae, ok := goitchio.AsAPIError(err); ok {
		return ae.StatusCode
	}
	if he, ok := goitchio.AsHTTPError(err); ok {
		return he.StatusCode
	}
	return 0
}

// apiError wraps an API failure; a 401 or 403 is a credentials failure.
func apiError(what string, err error) error {
	switch status(err) {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: itch.io %s: %w", storefrontadapter.ErrCredentials, what, err)
	}
	return fmt.Errorf("itch.io: %s: %w", what, err)
}

// LibraryClient lists a token's owned games; *Client implements it.
type LibraryClient interface {
	GetLibrary(ctx context.Context, token string, onBatch func([]storefrontadapter.ExternalGameEntry) error) error
}

// Adapter is the itch.io library adapter for one stored token.
type Adapter struct {
	client LibraryClient
	token  string
}

// NewAdapter returns the library adapter for token.
func NewAdapter(client LibraryClient, token string) storefrontadapter.Adapter {
	return &Adapter{client: client, token: token}
}

// GetLibrary implements storefrontadapter.Adapter. A page of owned keys is a
// batch.
func (a *Adapter) GetLibrary(ctx context.Context, _ int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	return a.client.GetLibrary(ctx, a.token, onBatch)
}
