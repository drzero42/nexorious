package humble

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
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"github.com/drzero42/nexorious/internal/observability"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	defaultBaseURL = "https://www.humblebundle.com"
	defaultAuthURL = "https://auth.humblebundle.com"
	// sessionCookiePrefix starts the name of Humble's Ory session cookie; the
	// rest of the name differs per site deployment.
	sessionCookiePrefix = "ory_session_"
	// listPageSize is the limit each list call asks for. Humble honours it: a
	// library of 1133 items came back in one answer of about 1 MB, and pages
	// of 500 at cursor (page-1)*500 in three.
	listPageSize = 1000
	// maxBody caps what is read of one answer.
	maxBody = 64 << 20
	// userAgent is sent with every request: Humble's Cloudflare answers 403
	// to Go's default User-Agent.
	userAgent = "nexorious"
)

var (
	// ErrCredentials is returned when Humble rejects the session. The adapter
	// wraps it into storefrontadapter.ErrCredentials.
	ErrCredentials = errors.New("humble: session rejected")
	// ErrCookieFormat is returned for a cookie that is not an ory_session_…
	// name=value pair, such as a sign-in stored before Humble moved its login
	// (a bare _simpleauth_sess value). Humble is not called with it.
	ErrCookieFormat = errors.New("humble: not an ory_session_ cookie")
	// errSiteChanged is an answer the client cannot read: Humble changed its
	// site. It wraps storefrontadapter.ErrSiteChanged.
	errSiteChanged = fmt.Errorf("humble: Humble Bundle's site has changed and the library cannot be read: %w", storefrontadapter.ErrSiteChanged)
)

var (
	chunkPath = regexp.MustCompile(`/_next/static/chunks/[A-Za-z0-9_\-.~/]+\.js`)
	// listActionIDPattern finds the filterUserLibrary server action's id in the
	// library page's scripts: createServerReference)("<id>", …, "filterUserLibrary").
	listActionIDPattern = regexp.MustCompile(`createServerReference\)\("([0-9a-f]+)",[^"]*"filterUserLibrary"`)
)

// ParseSessionCookie returns the ory_session_… cookie in s as name=value. s is
// the pair itself, or a cookie header holding it among others. A pair Humble
// would not send back (no value, or blanks in it) is ErrCookieFormat.
func ParseSessionCookie(s string) (string, error) {
	for pair := range strings.SplitSeq(s, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || !strings.HasPrefix(name, sessionCookiePrefix) || len(name) == len(sessionCookiePrefix) {
			continue
		}
		if value == "" || strings.ContainsAny(value, " \t\r\n\",\\") {
			return "", ErrCookieFormat
		}
		return name + "=" + value, nil
	}
	return "", ErrCookieFormat
}

// Client reads a Humble Bundle library with a pasted session cookie. It
// rate-limits requests to 5/sec (matching steam/psn).
type Client struct {
	httpClient *http.Client
	baseURL    string
	authURL    string
	limiter    *rate.Limiter
	pageSize   int
}

// NewClient creates a Humble client with production defaults.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Transport: observability.HTTPTransport()},
		baseURL:    defaultBaseURL,
		authURL:    defaultAuthURL,
		limiter:    rate.NewLimiter(rate.Every(200*time.Millisecond), 1),
		pageSize:   listPageSize,
	}
}

// do sends a rate-limited request with the session cookie (none when cookie
// is empty) and returns the answer's status, headers and body. Only a
// transport failure is an error.
func (c *Client) do(req *http.Request, cookie string) (int, http.Header, []byte, error) {
	if err := c.limiter.Wait(req.Context()); err != nil {
		return 0, nil, nil, fmt.Errorf("humble: rate limiter wait: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		// The URL is in the error; the cookie travels in a header, so it is not.
		return 0, nil, nil, fmt.Errorf("humble: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("humble: read %s: %w", req.URL.Path, err)
	}
	return resp.StatusCode, resp.Header, body, nil
}

func (c *Client) get(ctx context.Context, rawURL, cookie string, header map[string]string) (int, http.Header, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("humble: build request: %w", err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return c.do(req, cookie)
}

// Verify confirms that cookie is a live Humble session, asking Humble's
// login service. A cookie of the wrong form is ErrCookieFormat, without a
// call; a session Humble rejects is ErrCredentials.
func (c *Client) Verify(ctx context.Context, cookie string) error {
	cookie, err := ParseSessionCookie(cookie)
	if err != nil {
		return err
	}
	status, _, body, err := c.get(ctx, c.authURL+"/sessions/whoami", cookie, map[string]string{"Accept": "application/json"})
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ErrCredentials
	case status != http.StatusOK:
		return fmt.Errorf("humble: whoami: unexpected status %d", status)
	}
	var session struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(body, &session); err != nil {
		return fmt.Errorf("humble: decode whoami: %w", err)
	}
	if !session.Active {
		return ErrCredentials
	}
	return nil
}

// loginRedirect reports whether a page answered with a redirect to Humble's
// login: the site's answer to a rejected session, with status 200.
func loginRedirect(body []byte) bool {
	return bytes.Contains(body, []byte("NEXT_REDIRECT")) && bytes.Contains(body, []byte("/self-service/login"))
}

// listActionID returns the id of the filterUserLibrary server action, which
// changes when Humble deploys. It is in one of the library page's scripts.
func (c *Client) listActionID(ctx context.Context, cookie string) (string, error) {
	status, _, page, err := c.get(ctx, c.baseURL+"/home/library", cookie, map[string]string{"Accept": "text/html"})
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("humble: library page: unexpected status %d", status)
	}
	if loginRedirect(page) {
		return "", ErrCredentials
	}
	seen := make(map[string]bool)
	for _, path := range chunkPath.FindAll(page, -1) {
		p := string(path)
		if seen[p] {
			continue
		}
		seen[p] = true
		status, _, script, err := c.get(ctx, c.baseURL+p, "", nil)
		if err != nil {
			return "", err
		}
		if status != http.StatusOK {
			return "", fmt.Errorf("humble: script %s: unexpected status %d", p, status)
		}
		if m := listActionIDPattern.FindSubmatch(script); m != nil {
			return string(m[1]), nil
		}
	}
	return "", fmt.Errorf("%w: no script of the library page names filterUserLibrary", errSiteChanged)
}

// listLibrary returns every item of the Purchased tab, through the
// filterUserLibrary action actionID.
func (c *Client) listLibrary(ctx context.Context, cookie, actionID string) ([]listItem, error) {
	var items []listItem
	for page := 1; ; page++ {
		list, err := c.listPage(ctx, cookie, actionID, page)
		if err != nil {
			return nil, err
		}
		items = append(items, *list.Results...)
		if len(*list.Results) == 0 || len(items) >= list.Pagination.TotalDocs {
			return items, nil
		}
	}
}

func (c *Client) listPage(ctx context.Context, cookie, actionID string, page int) (*libraryList, error) {
	// The action's argument is a FormData whose fields go under "_1_<name>",
	// before the field "0" with the previous state; in the other order Humble
	// answers page 1 with its defaults and no error.
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for _, f := range [][2]string{
		{"requestId", "1"},
		{"query", ""},
		{"sort", "mostRecent"},
		{"cursor", strconv.Itoa((page - 1) * c.pageSize)},
		{"page", strconv.Itoa(page)},
		{"limit", strconv.Itoa(c.pageSize)},
		{"hideRevealed", "false"},
		{"hideExpired", "false"},
		{"dateExpires", ""},
		{"0", `[null,"$K1"]`},
	} {
		name := f[0]
		if name != "0" {
			name = "_1_" + name
		}
		if err := w.WriteField(name, f[1]); err != nil {
			return nil, fmt.Errorf("humble: build list form: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("humble: build list form: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/home/library", &form)
	if err != nil {
		return nil, fmt.Errorf("humble: build request: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "text/x-component")
	req.Header.Set("Next-Action", actionID)

	status, header, body, err := c.do(req, cookie)
	if err != nil {
		return nil, err
	}
	switch {
	case header.Get("X-Nextjs-Action-Not-Found") != "":
		return nil, fmt.Errorf("%w: the library list action %s is unknown", errSiteChanged, actionID)
	case status != http.StatusOK:
		return nil, fmt.Errorf("humble: library list: unexpected status %d", status)
	}
	list, ok := flightRow[libraryList](body, func(l libraryList) bool { return l.Results != nil || l.Error != "" })
	switch {
	case !ok:
		return nil, fmt.Errorf("%w: the library list answer has no results", errSiteChanged)
	case list.Error == "not_authenticated":
		return nil, ErrCredentials
	case !list.Success || list.Results == nil:
		return nil, fmt.Errorf("humble: library list failed: %q", list.Error)
	}
	return &list, nil
}

// flightRow decodes the rows of a flight payload as T and returns the first
// that match accepts.
func flightRow[T any](body []byte, match func(T) bool) (T, bool) {
	var zero T
	for row := range bytes.SplitSeq(body, []byte("\n")) {
		_, payload, ok := bytes.Cut(row, []byte(":"))
		if !ok || len(payload) == 0 || payload[0] != '{' {
			continue
		}
		var v T
		if json.Unmarshal(payload, &v) != nil {
			continue
		}
		if match(v) {
			return v, true
		}
	}
	return zero, false
}

var userLibraryItemKey = []byte(`"userLibraryItem":`)

// readPurchase returns the purchase productEntitlementID from its detail page.
func (c *Client) readPurchase(ctx context.Context, cookie, productEntitlementID string) (*purchase, error) {
	// The page answers a 307 to the same path with ?_rsc, which the HTTP
	// client follows with the same headers on the same host.
	status, _, body, err := c.get(ctx, c.baseURL+"/home/library/"+url.PathEscape(productEntitlementID), cookie,
		map[string]string{"RSC": "1", "Accept": "text/x-component"})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("humble: purchase %s: unexpected status %d", productEntitlementID, status)
	}
	i := bytes.Index(body, userLibraryItemKey)
	if i < 0 {
		if loginRedirect(body) {
			return nil, ErrCredentials
		}
		return nil, fmt.Errorf("%w: purchase %s has no userLibraryItem", errSiteChanged, productEntitlementID)
	}
	var p purchase
	if err := json.NewDecoder(bytes.NewReader(body[i+len(userLibraryItemKey):])).Decode(&p); err != nil {
		return nil, fmt.Errorf("%w: purchase %s: %w", errSiteChanged, productEntitlementID, err)
	}
	return &p, nil
}
