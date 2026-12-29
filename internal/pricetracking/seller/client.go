package seller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/drzero42/nexorious/internal/ratelimit"
)

const (
	// userAgent names the application and nothing about the install.
	userAgent = "Nexorious (+https://nexorious.org)"
	// requestTimeout bounds one request, apart from the wait for the limit.
	requestTimeout = 20 * time.Second
	maxResponse    = 16 << 20
	maxErrorBody   = 64 << 10
)

// errNotFound is a Client's answer to a 404.
var errNotFound = errors.New("the seller answered HTTP 404")

// statusError is any other answer than a 200 or a 404.
type statusError struct {
	host   string
	status int
	// location is where a redirect leads that was not followed.
	location string
	// body is the start of the answer, for a Seller that explains itself.
	body []byte
}

func (e *statusError) Error() string { return fmt.Sprintf("%s answered HTTP %d", e.host, e.status) }

// Client makes a Seller's requests: it waits for the Seller's rate limit and
// says they are Nexorious's, except those a library writes (libraryHTTP).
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

// withoutRedirects returns a Client that shares c's rate limit and answers a
// redirect with a *statusError instead of following it.
func (c *Client) withoutRedirects() *Client {
	h := *c.http
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{http: &h, limiter: c.limiter, prefix: c.prefix}
}

// libraryHTTP returns an HTTP client for a library that writes a seller's
// requests itself, its User-Agent included. Its requests wait for the rate limit
// as the Client's own do, and an answer is as limited in time and size.
func (c *Client) libraryHTTP() *http.Client {
	return &http.Client{Transport: limitedTransport{c}}
}

// limitedTransport makes the requests of libraryHTTP.
type limitedTransport struct{ c *Client }

// RoundTrip waits for the rate limit before the time for the request starts, and
// reads the whole answer within it.
func (l limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := l.c.wait(req.Context(), req.URL.Path); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(req.Context(), requestTimeout)
	defer cancel()
	transport := l.c.http.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	resp, err := transport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return nil, fmt.Errorf("read the answer of %s: %w", req.URL.Host, err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

// wait waits for the rate limit when it covers path.
func (c *Client) wait(ctx context.Context, path string) error {
	if !strings.HasPrefix(path, c.prefix) {
		return nil
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return fmt.Errorf("wait for the rate limit: %w", err)
	}
	return nil
}

// getJSON decodes the JSON answer to a GET of base with query into out. A 404
// is errNotFound; any other status than 200 is a *statusError.
func (c *Client) getJSON(ctx context.Context, base string, query url.Values, out any) error {
	return c.getJSONWith(ctx, nil, base, query, out)
}

// getJSONWith is getJSON with more request headers. They can't replace the
// User-Agent, which says the request is Nexorious.
func (c *Client) getJSONWith(ctx context.Context, header http.Header, base string, query url.Values, out any) error {
	return c.get(ctx, header, "application/json", base, query, func(host string, body io.Reader) error {
		if err := json.NewDecoder(body).Decode(out); err != nil {
			return fmt.Errorf("decode the answer of %s: %w", host, err)
		}
		return nil
	})
}

// getPage returns the parsed page at address. Its errors are those of getJSON.
func (c *Client) getPage(ctx context.Context, address string) (*html.Node, error) {
	var page *html.Node
	err := c.get(ctx, nil, "text/html", address, nil, func(host string, body io.Reader) (err error) {
		if page, err = html.Parse(body); err != nil {
			return fmt.Errorf("read the page of %s: %w", host, err)
		}
		return nil
	})
	return page, err
}

// get asks for base, with query when it isn't empty, and has read take the
// answer, when it is a 200.
func (c *Client) get(ctx context.Context, header http.Header, accept, base string, query url.Values, read func(host string, body io.Reader) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if len(query) > 0 {
		req.URL.RawQuery = query.Encode()
	}
	return c.do(req, header, accept, read)
}

// formBoundary separates the fields of a form. It is fixed, so that the same
// form is the same request.
const formBoundary = "nexorious-form-boundary"

// postForm sends fields, each a name and a value, to address as form data, in
// their order, and has read take the answer, when it is a 200. Its errors are
// those of getJSON.
func (c *Client) postForm(ctx context.Context, header http.Header, accept, address string, fields [][2]string, read func(host string, body io.Reader) error) error {
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	if err := w.SetBoundary(formBoundary); err != nil {
		return fmt.Errorf("build form: %w", err)
	}
	for _, f := range fields {
		if err := w.WriteField(f[0], f[1]); err != nil {
			return fmt.Errorf("build form: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("build form: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, &form)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	return c.do(req, header, accept, read)
}

// do sends req with header, as Nexorious, and has read take the answer, when it
// is a 200.
func (c *Client) do(req *http.Request, header http.Header, accept string, read func(host string, body io.Reader) error) error {
	for name, values := range header {
		req.Header[http.CanonicalHeaderKey(name)] = values
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	if err := c.wait(req.Context(), req.URL.Path); err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		return read(req.URL.Host, io.LimitReader(resp.Body, maxResponse))
	case http.StatusNotFound:
		return errNotFound
	default:
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		if err != nil {
			return fmt.Errorf("read the answer of %s: %w", req.URL.Host, err)
		}
		return &statusError{host: req.URL.Host, status: resp.StatusCode, location: resp.Header.Get("Location"), body: body}
	}
}
