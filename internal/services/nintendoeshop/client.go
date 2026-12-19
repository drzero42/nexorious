package nintendoeshop

import (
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
