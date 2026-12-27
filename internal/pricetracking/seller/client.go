package seller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/ratelimit"
)

const (
	// userAgent names the application and nothing about the install.
	userAgent = "Nexorious (+https://nexorious.org)"
	// requestTimeout bounds one request, apart from the wait for the limit.
	requestTimeout = 20 * time.Second
	maxResponse    = 16 << 20
)

// errNotFound is a Client's answer to a 404.
var errNotFound = errors.New("the seller answered HTTP 404")

// Client makes a Seller's requests: it waits for the Seller's rate limit and
// identifies the server honestly.
type Client struct {
	http    *http.Client
	limiter ratelimit.Limiter
	prefix  string
}

// NewClient returns the Client of a Seller with rate, whose limited requests
// wait on limiter. A nil transport is the default one.
func NewClient(rate Rate, limiter ratelimit.Limiter, transport http.RoundTripper) *Client {
	return &Client{
		http:    &http.Client{Transport: transport, Timeout: requestTimeout},
		limiter: limiter,
		prefix:  rate.PathPrefix,
	}
}

// getJSON decodes the JSON answer to a GET of base with query into out. A 404
// is errNotFound; any other status than 200 is an error.
func (c *Client) getJSON(ctx context.Context, base string, query url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.URL.RawQuery = query.Encode()
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if strings.HasPrefix(req.URL.Path, c.prefix) {
		if err := c.limiter.Wait(ctx); err != nil {
			return fmt.Errorf("wait for the rate limit: %w", err)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return errNotFound
	default:
		return fmt.Errorf("%s answered HTTP %d", req.URL.Host, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(out); err != nil {
		return fmt.Errorf("decode the answer of %s: %w", req.URL.Host, err)
	}
	return nil
}
