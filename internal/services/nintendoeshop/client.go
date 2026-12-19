package nintendoeshop

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/drzero42/nexorious/internal/observability"
)

// Slug is the storefront's name, as the sync and the Connection know it.
const Slug = "nintendo-eshop"

const defaultGraphQLURL = "https://wb.lp1.savanna.srv.nintendo.net/graphql"

// Client reaches Nintendo's account and card-list endpoints on the traced
// HTTP client.
type Client struct {
	httpClient   *http.Client
	accountsBase string
	graphQLURL   string
}

// NewClient returns a Client for Nintendo's own endpoints.
func NewClient() *Client { return NewClientWithURLs(defaultAccountsBase, defaultGraphQLURL) }

// NewClientWithURLs returns a Client for another accounts base URL and
// GraphQL URL (tests).
func NewClientWithURLs(accountsBase, graphQLURL string) *Client {
	return &Client{
		httpClient:   &http.Client{Transport: observability.HTTPTransport()},
		accountsBase: accountsBase,
		graphQLURL:   graphQLURL,
	}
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
