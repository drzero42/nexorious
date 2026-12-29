// Package cliclient is the HTTP client nexctl and the MCP tools use to reach a
// Nexorious server's REST API. It holds no business rules; operations that
// combine several calls belong in internal/clientops.
package cliclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const sessionCookieName = "session_id"

// Client talks to one Nexorious server.
type Client struct {
	baseURL string
	hc      *http.Client
}

// New returns a Client for the given base URL (trailing slash trimmed). The
// client does not follow redirects: a gate's 302 is an observable response, so
// callers (e.g. setup) can read its Location instead of silently chasing it.
func New(baseURL string) *Client {
	return NewWithTransport(baseURL, nil)
}

// NewWithTransport is New with a caller-supplied RoundTripper (e.g. one that
// dispatches in-process instead of over TCP); a nil rt uses
// http.DefaultTransport. It keeps New's timeout and no-redirect policy.
func NewWithTransport(baseURL string, rt http.RoundTripper) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		hc: &http.Client{
			Transport: rt,
			Timeout:   30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// errorBody decodes both error-body shapes the server emits: Echo's default
// `{"message":"…"}` and the hand-written handlers' `{"error":"…"}` (backup,
// admin, settings, notifications). msg() returns whichever is set.
type errorBody struct {
	Message  string `json:"message"`
	Error    string `json:"error"`
	AppState string `json:"app_state"`
}

func (eb errorBody) msg() string {
	if eb.Message != "" {
		return eb.Message
	}
	return eb.Error
}

// HTTPError is a non-2xx server response. Status is the HTTP status code and
// Message the server's error text (from either error-body shape, or a
// synthesized "instance not ready (state: …)" for app-state gates); Message is
// empty when the body carried none or could not be read.
type HTTPError struct {
	Status  int
	Message string
	readErr error // set when reading the body failed
}

func (e *HTTPError) Error() string {
	switch {
	case e.readErr != nil:
		return fmt.Sprintf("server returned %d (failed reading body: %v)", e.Status, e.readErr)
	case e.Message != "":
		return fmt.Sprintf("server returned %d: %s", e.Status, e.Message)
	default:
		return fmt.Sprintf("server returned %d", e.Status)
	}
}

// Unwrap exposes the body-read error, if any.
func (e *HTTPError) Unwrap() error { return e.readErr }

// httpError decodes an error response (`{"message":…}` or `{"error":…}`) into
// an *HTTPError carrying the status code.
func httpError(resp *http.Response) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return &HTTPError{Status: resp.StatusCode, readErr: err}
	}
	var eb errorBody
	if json.Unmarshal(body, &eb) == nil {
		if m := eb.msg(); m != "" {
			return &HTTPError{Status: resp.StatusCode, Message: m}
		}
		// App-state gates (issue #771) answer with {"app_state":…} and no
		// error/message field; surface the state so the operator knows the
		// instance is not ready (e.g. migrations pending) rather than seeing a
		// bare status code.
		if eb.AppState != "" {
			return &HTTPError{Status: resp.StatusCode, Message: "instance not ready (state: " + eb.AppState + ")"}
		}
	}
	return &HTTPError{Status: resp.StatusCode}
}

// Login posts credentials and returns the raw session_id cookie value or, for a
// user with Two-factor sign-in, no session but the pending login that LoginCode
// finishes.
func (c *Client) Login(ctx context.Context, username, password string) (sessionID, pendingToken string, err error) {
	return c.postLogin(ctx, "/api/auth/login", map[string]string{"username": username, "password": password})
}

// LoginCode finishes a pending login with an Authenticator code or a Recovery
// code and returns the raw session_id cookie value.
func (c *Client) LoginCode(ctx context.Context, pendingToken, code string) (string, error) {
	sessionID, _, err := c.postLogin(ctx, "/api/auth/login/code", map[string]string{"pending_token": pendingToken, "code": code})
	return sessionID, err
}

// postLogin posts one step of a sign-in. The cookie's value is read straight
// off the response (not via a cookie jar) so a Secure-flagged cookie issued
// over http://localhost is still usable for the follow-up calls.
func (c *Client) postLogin(ctx context.Context, path string, body map[string]string) (sessionID, pendingToken string, err error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", "", fmt.Errorf("marshal login: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return "", "", fmt.Errorf("build login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("login request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", "", httpError(resp)
	}
	for _, ck := range resp.Cookies() {
		if ck.Name == sessionCookieName {
			return ck.Value, "", nil
		}
	}
	var pending struct {
		PendingToken string `json:"pending_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&pending); err == nil && pending.PendingToken != "" {
		return "", pending.PendingToken, nil
	}
	return "", "", fmt.Errorf("login succeeded but no %s cookie was returned", sessionCookieName)
}

type createAPIKeyResp struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// CreateAPIKey mints a key named `name` with the given scope ("read" or
// "write"), authenticating with the session cookie. Returns the raw key and its
// server-side id.
func (c *Client) CreateAPIKey(ctx context.Context, sessionID, name, scope string) (string, string, error) {
	var out createAPIKeyResp
	if err := c.doCookie(ctx, http.MethodPost, "/api/auth/api-keys", sessionID, map[string]string{"name": name, "scopes": scope}, &out); err != nil {
		return "", "", err
	}
	return out.Key, out.ID, nil
}

// APIKey describes one API key as returned by the /api/auth/api-keys endpoints.
// Key is only populated by CreateAPIKeyWithBearer (the raw value is shown once at
// creation); list responses never include it.
type APIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Scopes     string     `json:"scopes"`
	Key        string     `json:"key,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
}

// ListAPIKeys returns the caller's non-revoked API keys, authenticating with the
// key itself as a Bearer token.
func (c *Client) ListAPIKeys(ctx context.Context, key string) ([]APIKey, error) {
	var out []APIKey
	if err := c.doBearer(ctx, http.MethodGet, "/api/auth/api-keys", key, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateAPIKeyWithBearer mints a key authenticating with an existing key as a
// Bearer token (used by `api-key generate`). When expiresAt is non-nil it is sent
// as the request's expires_at (the server validates the RFC3339 format). The
// returned APIKey includes the raw Key, shown exactly once.
func (c *Client) CreateAPIKeyWithBearer(ctx context.Context, key, name, scopes string, expiresAt *string) (APIKey, error) {
	body := map[string]string{"name": name, "scopes": scopes}
	if expiresAt != nil {
		body["expires_at"] = *expiresAt
	}
	var out APIKey
	if err := c.doBearer(ctx, http.MethodPost, "/api/auth/api-keys", key, body, &out); err != nil {
		return APIKey{}, err
	}
	return out, nil
}

// RevokeAPIKeyWithCookie revokes a key using a session cookie (used during
// login rotation, before the new key exists).
func (c *Client) RevokeAPIKeyWithCookie(ctx context.Context, sessionID, keyID string) error {
	return c.doCookie(ctx, http.MethodDelete, "/api/auth/api-keys/"+url.PathEscape(keyID), sessionID, nil, nil)
}

// RevokeAPIKeyWithBearer revokes a key using the key itself as a Bearer token
// (used by logout).
func (c *Client) RevokeAPIKeyWithBearer(ctx context.Context, key, keyID string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/auth/api-keys/"+url.PathEscape(keyID), key, nil, nil)
}

// ServerVersionInfo is the GET /api/version response: the server's own build
// version/commit plus its update-check verdict.
type ServerVersionInfo struct {
	Version         string `json:"version"`
	Commit          string `json:"commit"`
	UpdateAvailable bool   `json:"update_available"`
	LatestVersion   string `json:"latest_version"`
	ReleaseURL      string `json:"release_url"`
}

// ServerVersion fetches GET /api/version. The endpoint requires authentication
// (issue #1108), so the key (when non-empty) is sent as a bearer token; an empty
// key sends no auth header and the server responds 401, surfaced to the caller.
func (c *Client) ServerVersion(ctx context.Context, key string) (*ServerVersionInfo, error) {
	var out ServerVersionInfo
	if err := c.doBearer(ctx, http.MethodGet, "/api/version", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetupResult is the interpreted outcome of a setup-admin attempt. The caller
// maps StatusCode (and Location for a 3xx redirect) to a message and exit code.
type SetupResult struct {
	StatusCode int
	Location   string // Location header, set when StatusCode is a 3xx redirect
	Message    string // server {"message":...}, set for 4xx when present
}

// SetupAdmin posts the first-admin credentials to POST /api/auth/setup/admin.
// It returns a SetupResult for any HTTP response (including 3xx/4xx) so the
// caller can map the outcome; it returns a non-nil error only for transport
// failures (e.g. the server is unreachable). Redirects are not followed, so a
// gate's 302 is observable via Location.
func (c *Client) SetupAdmin(ctx context.Context, username, password string) (*SetupResult, error) {
	payload, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		return nil, fmt.Errorf("marshal setup: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/auth/setup/admin", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build setup request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("setup request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	res := &SetupResult{StatusCode: resp.StatusCode}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		res.Location = resp.Header.Get("Location")
		return res, nil
	}
	if resp.StatusCode >= 400 {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr == nil {
			var eb errorBody
			if json.Unmarshal(body, &eb) == nil {
				res.Message = eb.msg()
			}
		}
	}
	return res, nil
}

// Logout drops the throwaway session created during login.
func (c *Client) Logout(ctx context.Context, sessionID string) error {
	return c.doCookie(ctx, http.MethodPost, "/api/auth/logout", sessionID, nil, nil)
}

type meResp struct {
	Username string `json:"username"`
}

// Me returns the authenticated username for the given API key.
func (c *Client) Me(ctx context.Context, key string) (string, error) {
	var out meResp
	if err := c.doBearer(ctx, http.MethodGet, "/api/auth/me", key, nil, &out); err != nil {
		return "", err
	}
	return out.Username, nil
}

// RunMigrations triggers POST /api/migrate/run on the running server, so the
// server's own migrator applies pending migrations and its in-memory state
// transitions to ready. 202 ("migration started"), 400 ("already up to date"),
// and 409 ("in progress") are all treated as success (nil) — the caller then
// polls MigrationStatus to learn the outcome. Other responses return an error.
func (c *Client) RunMigrations(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/migrate/run", nil)
	if err != nil {
		return fmt.Errorf("build migrate request: %w", err)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("migrate request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusAccepted, http.StatusBadRequest, http.StatusConflict:
		return nil
	default:
		return httpError(resp)
	}
}

type migrationStatusResp struct {
	State        string `json:"state"`
	PendingCount int    `json:"pending_count"`
	Error        string `json:"error"`
}

// MigrationStatus returns the server's migration state from
// GET /api/migrate/status ("needs_migration", "migrating", "ready",
// "migration_failed", or "db_unavailable") along with the server's failure
// detail (the "error" field, populated only in the "migration_failed" state;
// empty otherwise).
func (c *Client) MigrationStatus(ctx context.Context) (state, detail string, err error) {
	var out migrationStatusResp
	if err := c.do(ctx, http.MethodGet, "/api/migrate/status", nil, &out, noAuth); err != nil {
		return "", "", err
	}
	return out.State, out.Error, nil
}

// bearer authenticates a request with key as a Bearer token; an empty key
// sends no Authorization header.
func bearer(key string) func(*http.Request) {
	return func(r *http.Request) {
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
	}
}

// noAuth sends a request without credentials, for the routes that need none.
func noAuth(*http.Request) {}

// sessionCookie authenticates a request with a login session's cookie.
func sessionCookie(sessionID string) func(*http.Request) {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionID}) //nolint:gosec // outbound request cookie from a CLI client; Secure/HttpOnly are response-cookie attributes that don't apply here
	}
}

// newRequest builds a request to path, authenticated by auth. A non-nil body is
// JSON-encoded as the request body.
func (c *Client) newRequest(ctx context.Context, method, path string, body any, auth func(*http.Request)) (*http.Request, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	auth(req)
	return req, nil
}

// doBearer performs a JSON request authenticated with key as a Bearer token (no
// Authorization header when key is empty). A non-nil body is JSON-encoded as
// the request body; on a 2xx response a non-nil out is decoded from the body
// (skipped for 204). Non-2xx responses become an httpError.
func (c *Client) doBearer(ctx context.Context, method, path, key string, body, out any) error {
	return c.do(ctx, method, path, body, out, bearer(key))
}

// doCookie is doBearer authenticated with a login session's cookie instead.
func (c *Client) doCookie(ctx context.Context, method, path, sessionID string, body, out any) error {
	return c.do(ctx, method, path, body, out, sessionCookie(sessionID))
}

// do builds a JSON request authenticated by auth and sends it.
func (c *Client) do(ctx context.Context, method, path string, body, out any, auth func(*http.Request)) error {
	req, err := c.newRequest(ctx, method, path, body, auth)
	if err != nil {
		return err
	}
	return c.send(req, out)
}

// send performs req. On a 2xx response a non-nil out is decoded from the body
// (skipped for 204); non-2xx responses become an httpError.
func (c *Client) send(req *http.Request, out any) error {
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return httpError(resp)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// withTimeout returns a copy of c whose requests give up after d instead of
// the usual 30 s, for calls the server answers only once long work is done.
func (c *Client) withTimeout(d time.Duration) *Client {
	hc := *c.hc
	hc.Timeout = d
	return &Client{baseURL: c.baseURL, hc: &hc}
}

// mcpTimeout bounds one MCP exchange. A tool call fans out into several REST
// sub-calls server-side (each under the server's own 30s client timeout), so
// the default per-request timeout would cut off calls the server is still
// serving; the MCP client keeps its own timeout on top.
const mcpTimeout = 5 * time.Minute

// MCPResponse is the successful (2xx) answer to one PostMCP exchange. Body is
// empty for a 202 (the reply to a JSON-RPC notification).
type MCPResponse struct {
	Status      int
	ContentType string
	Body        []byte
}

// PostMCP POSTs one raw JSON-RPC message to /api/mcp with the caller's key and
// returns the response untouched, so callers stay protocol-version-agnostic.
// Non-2xx responses become an *HTTPError.
func (c *Client) PostMCP(ctx context.Context, key string, msg []byte) (*MCPResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/mcp", bytes.NewReader(msg))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	bearer(key)(req)

	resp, err := c.withTimeout(mcpTimeout).hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, httpError(resp)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return &MCPResponse{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: body}, nil
}

// IGDBCandidate is one IGDB search hit. UserGameID is non-nil when the game is
// already in the caller's library.
type IGDBCandidate struct {
	IgdbID               int      `json:"igdb_id"`
	IgdbSlug             string   `json:"igdb_slug"`
	Title                string   `json:"title"`
	ReleaseDate          string   `json:"release_date"`
	CoverArtURL          string   `json:"cover_art_url"`
	Description          string   `json:"description"`
	Platforms            []string `json:"platforms"`
	HowLongToBeatMain    *float64 `json:"howlongtobeat_main"`
	UserGameID           *string  `json:"user_game_id"`
	UserGameIsWishlisted *bool    `json:"user_game_is_wishlisted"`
}

// IGDBSearchResponse is the result of an IGDB search or single-game lookup.
type IGDBSearchResponse struct {
	Games []IGDBCandidate `json:"games"`
	Total int             `json:"total"`
}

// Game is the minimal local game record returned by igdb-import.
type Game struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

// SearchIGDB searches the IGDB catalog for the given query (limit 1–50).
func (c *Client) SearchIGDB(ctx context.Context, key, query string, limit int) (*IGDBSearchResponse, error) {
	var out IGDBSearchResponse
	body := map[string]any{"query": query, "limit": limit}
	if err := c.doBearer(ctx, http.MethodPost, "/api/games/search/igdb", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ImportIGDBGame imports IGDB metadata for igdbID into the local DB, returning
// the local game record.
func (c *Client) ImportIGDBGame(ctx context.Context, key string, igdbID int) (*Game, error) {
	var out Game
	body := map[string]any{"igdb_id": igdbID}
	if err := c.doBearer(ctx, http.MethodPost, "/api/games/igdb-import", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GameRef is the minimal game metadata embedded in a user-game (the title source).
type GameRef struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

// Tag is a user tag.
type Tag struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Color     *string `json:"color"`
	GameCount int64   `json:"game_count"`
}

// UserGamePlatform is one platform row on a user-game.
type UserGamePlatform struct {
	ID              string   `json:"id"`
	Platform        *string  `json:"platform"`
	Storefront      *string  `json:"storefront"`
	HoursPlayed     *float64 `json:"hours_played"`
	OwnershipStatus *string  `json:"ownership_status"`
	// AchievementsUnlocked / AchievementsTotal are the Copy's achievement
	// counts, nil when its Storefront gave none.
	AchievementsUnlocked *int `json:"achievements_unlocked"`
	AchievementsTotal    *int `json:"achievements_total"`
}

// AchievementProgress is a game's Achievement progress: the counts of its
// best Copy.
type AchievementProgress struct {
	Unlocked int `json:"unlocked"`
	Total    int `json:"total"`
}

// UserGame is one collection entry (subset of the API response).
type UserGame struct {
	ID             string  `json:"id"`
	GameID         int     `json:"game_id"`
	PlayStatus     *string `json:"play_status"`
	PersonalRating *int    `json:"personal_rating"`
	IsLoved        bool    `json:"is_loved"`
	IsWishlisted   bool    `json:"is_wishlisted"`
	// CoverSource is whose cover the user sees: "custom", "igdb" or "none".
	CoverSource   string   `json:"cover_source"`
	PersonalNotes *string  `json:"personal_notes"`
	Game          *GameRef `json:"game"`
	HoursPlayed   float64  `json:"hours_played"`
	// AchievementProgress is nil when the game has none.
	AchievementProgress *AchievementProgress `json:"achievement_progress"`
	Platforms           []UserGamePlatform   `json:"platforms"`
	Tags                []Tag                `json:"tags"`
}

// Title returns the game's title, or "" if the relation is absent.
func (u *UserGame) Title() string {
	if u.Game == nil {
		return ""
	}
	return u.Game.Title
}

// UserGameListResponse is the paged list payload.
type UserGameListResponse struct {
	UserGames []UserGame `json:"user_games"`
	Total     int        `json:"total"`
	Page      int        `json:"page"`
	PerPage   int        `json:"per_page"`
	Pages     int        `json:"pages"`
}

// ListUserGames returns user-games filtered by the given query params.
func (c *Client) ListUserGames(ctx context.Context, key string, params url.Values) (*UserGameListResponse, error) {
	path := "/api/user-games"
	if enc := params.Encode(); enc != "" {
		path += "?" + enc
	}
	var out UserGameListResponse
	if err := c.doBearer(ctx, http.MethodGet, path, key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetUserGame fetches a single user-game by id.
func (c *Client) GetUserGame(ctx context.Context, key, id string) (*UserGame, error) {
	var out UserGame
	if err := c.doBearer(ctx, http.MethodGet, "/api/user-games/"+url.PathEscape(id), key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CollectionStats mirrors the GET /api/user-games/stats response.
type CollectionStats struct {
	TotalGames       int            `json:"total_games"`
	CompletionStats  map[string]int `json:"completion_stats"`
	OwnershipStats   map[string]int `json:"ownership_stats"`
	PlatformStats    map[string]int `json:"platform_stats"`
	GenreStats       map[string]int `json:"genre_stats"`
	PileOfShame      int            `json:"pile_of_shame"`
	CompletionRate   float64        `json:"completion_rate"`
	AverageRating    *float64       `json:"average_rating"`
	TotalHoursPlayed float64        `json:"total_hours_played"`
}

// GetCollectionStats fetches aggregate collection statistics for the user.
func (c *Client) GetCollectionStats(ctx context.Context, key string) (*CollectionStats, error) {
	var out CollectionStats
	if err := c.doBearer(ctx, http.MethodGet, "/api/user-games/stats", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PlatformInput is a platform row for create / move-to-library / add-platform.
type PlatformInput struct {
	Platform        string   `json:"platform,omitempty"`
	Storefront      string   `json:"storefront,omitempty"`
	OwnershipStatus string   `json:"ownership_status,omitempty"`
	HoursPlayed     *float64 `json:"hours_played,omitempty"`
}

// CreateUserGameInput is the body for creating a collection entry.
type CreateUserGameInput struct {
	GameID         int             `json:"game_id"`
	PlayStatus     string          `json:"play_status,omitempty"`
	PersonalRating *int            `json:"personal_rating,omitempty"`
	IsLoved        bool            `json:"is_loved,omitempty"`
	PersonalNotes  *string         `json:"personal_notes,omitempty"`
	IsWishlisted   bool            `json:"is_wishlisted,omitempty"`
	Platforms      []PlatformInput `json:"platforms,omitempty"`
}

// CreateUserGame adds a game to the collection.
func (c *Client) CreateUserGame(ctx context.Context, key string, in CreateUserGameInput) (*UserGame, error) {
	var out UserGame
	if err := c.doBearer(ctx, http.MethodPost, "/api/user-games", key, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MoveToLibrary promotes a wishlisted user-game to the library with platforms.
func (c *Client) MoveToLibrary(ctx context.Context, key, id string, platforms []PlatformInput) (*UserGame, error) {
	var out UserGame
	body := map[string]any{"platforms": platforms}
	if err := c.doBearer(ctx, http.MethodPost, "/api/user-games/"+url.PathEscape(id)+"/move-to-library", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateUserGame applies a partial field update (play_status, personal_rating,
// is_loved, personal_notes). A nil map value clears the field server-side.
func (c *Client) UpdateUserGame(ctx context.Context, key, id string, fields map[string]any) (*UserGame, error) {
	var out UserGame
	if err := c.doBearer(ctx, http.MethodPut, "/api/user-games/"+url.PathEscape(id), key, fields, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateProgress sets play_status via the dedicated progress endpoint.
func (c *Client) UpdateProgress(ctx context.Context, key, id, playStatus string) (*UserGame, error) {
	var out UserGame
	body := map[string]any{"play_status": playStatus}
	if err := c.doBearer(ctx, http.MethodPut, "/api/user-games/"+url.PathEscape(id)+"/progress", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddPlatform creates a platform row on a user-game.
func (c *Client) AddPlatform(ctx context.Context, key, id string, p PlatformInput) error {
	return c.doBearer(ctx, http.MethodPost, "/api/user-games/"+url.PathEscape(id)+"/platforms", key, p, nil)
}

// UpdatePlatform applies a partial update to one platform row.
func (c *Client) UpdatePlatform(ctx context.Context, key, id, platformID string, fields map[string]any) error {
	return c.doBearer(ctx, http.MethodPut, "/api/user-games/"+url.PathEscape(id)+"/platforms/"+url.PathEscape(platformID), key, fields, nil)
}

// DeletePlatform removes a platform row.
func (c *Client) DeletePlatform(ctx context.Context, key, id, platformID string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/user-games/"+url.PathEscape(id)+"/platforms/"+url.PathEscape(platformID), key, nil, nil)
}

// ReplaceTags sets the complete tag set (by name) on a user-game.
func (c *Client) ReplaceTags(ctx context.Context, key, id string, tags []string) (*UserGame, error) {
	var out UserGame
	body := map[string]any{"tags": tags}
	if err := c.doBearer(ctx, http.MethodPut, "/api/user-games/"+url.PathEscape(id)+"/tags", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteUserGame removes a user-game.
func (c *Client) DeleteUserGame(ctx context.Context, key, id string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/user-games/"+url.PathEscape(id), key, nil, nil)
}

// ListTags returns the caller's tags (used to resolve --tag NAME to an id).
func (c *Client) ListTags(ctx context.Context, key string) ([]Tag, error) {
	var out []Tag
	if err := c.doBearer(ctx, http.MethodGet, "/api/tags", key, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateTag creates a tag with an optional color.
func (c *Client) CreateTag(ctx context.Context, key, name string, color *string) (*Tag, error) {
	body := map[string]any{"name": name}
	if color != nil {
		body["color"] = *color
	}
	var out Tag
	if err := c.doBearer(ctx, http.MethodPost, "/api/tags", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateTag updates a tag's name and/or color (only non-nil fields are sent).
func (c *Client) UpdateTag(ctx context.Context, key, id string, name, color *string) (*Tag, error) {
	body := map[string]any{}
	if name != nil {
		body["name"] = *name
	}
	if color != nil {
		body["color"] = *color
	}
	var out Tag
	if err := c.doBearer(ctx, http.MethodPut, "/api/tags/"+url.PathEscape(id), key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteTag removes a tag.
func (c *Client) DeleteTag(ctx context.Context, key, id string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/tags/"+url.PathEscape(id), key, nil, nil)
}

// Pool is a play-planning pool's metadata.
type Pool struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Color     *string         `json:"color"`
	Position  int             `json:"position"`
	Filter    json.RawMessage `json:"filter"`
	HasFilter bool            `json:"has_filter"`
}

// PoolListItem is one row of the pool list.
type PoolListItem struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Color          *string `json:"color"`
	Position       int     `json:"position"`
	HasFilter      bool    `json:"has_filter"`
	QueueCount     int64   `json:"queue_count"`
	CandidateCount int64   `json:"candidate_count"`
}

// PoolDetail is a pool plus its ordered queue and candidate user-games.
type PoolDetail struct {
	Pool
	Queue      []UserGame `json:"queue"`
	Candidates []UserGame `json:"candidates"`
}

// ListPools returns the caller's pools ordered by position.
func (c *Client) ListPools(ctx context.Context, key string) ([]PoolListItem, error) {
	var out []PoolListItem
	if err := c.doBearer(ctx, http.MethodGet, "/api/pools", key, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetPool returns a pool with its queue and candidates.
func (c *Client) GetPool(ctx context.Context, key, id string) (*PoolDetail, error) {
	var out PoolDetail
	if err := c.doBearer(ctx, http.MethodGet, "/api/pools/"+url.PathEscape(id), key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreatePool creates a pool with optional color and filter (raw JSON, server-validated).
func (c *Client) CreatePool(ctx context.Context, key, name string, color *string, filter json.RawMessage) (*Pool, error) {
	body := map[string]any{"name": name}
	if color != nil {
		body["color"] = *color
	}
	if filter != nil {
		body["filter"] = filter
	}
	var out Pool
	if err := c.doBearer(ctx, http.MethodPost, "/api/pools", key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdatePool applies a partial update (name/color/filter).
func (c *Client) UpdatePool(ctx context.Context, key, id string, fields map[string]any) (*Pool, error) {
	var out Pool
	if err := c.doBearer(ctx, http.MethodPut, "/api/pools/"+url.PathEscape(id), key, fields, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeletePool removes a pool.
func (c *Client) DeletePool(ctx context.Context, key, id string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/pools/"+url.PathEscape(id), key, nil, nil)
}

// AddPoolGame adds one game (as a candidate) to a pool.
func (c *Client) AddPoolGame(ctx context.Context, key, poolID, userGameID string) error {
	body := map[string]any{"user_game_id": userGameID}
	return c.doBearer(ctx, http.MethodPost, "/api/pools/"+url.PathEscape(poolID)+"/games", key, body, nil)
}

// BulkAddPoolGames adds multiple games (as candidates); returns the count newly inserted.
func (c *Client) BulkAddPoolGames(ctx context.Context, key, poolID string, userGameIDs []string) (int64, error) {
	body := map[string]any{"user_game_ids": userGameIDs}
	var out struct {
		Added int64 `json:"added"`
	}
	if err := c.doBearer(ctx, http.MethodPost, "/api/pools/"+url.PathEscape(poolID)+"/games/bulk", key, body, &out); err != nil {
		return 0, err
	}
	return out.Added, nil
}

// RemovePoolGame removes a game from a pool.
func (c *Client) RemovePoolGame(ctx context.Context, key, poolID, userGameID string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/pools/"+url.PathEscape(poolID)+"/games/"+url.PathEscape(userGameID), key, nil, nil)
}

// SetQueue declaratively sets the pool's ordered queue (ids must already be members;
// an empty slice clears the queue). Members not listed become candidates.
func (c *Client) SetQueue(ctx context.Context, key, poolID string, userGameIDs []string) error {
	body := map[string]any{"ids": userGameIDs}
	return c.doBearer(ctx, http.MethodPut, "/api/pools/"+url.PathEscape(poolID)+"/queue", key, body, nil)
}

// ReorderPools sets pool positions by the given order.
func (c *Client) ReorderPools(ctx context.Context, key string, poolIDs []string) error {
	body := map[string]any{"ids": poolIDs}
	return c.doBearer(ctx, http.MethodPost, "/api/pools/reorder", key, body, nil)
}

// SyncConfig is the per-storefront sync configuration returned by
// GET /api/sync/config and GET/PUT /api/sync/config/:storefront.
type SyncConfig struct {
	ID           string  `json:"id"`
	Storefront   string  `json:"storefront"`
	Frequency    string  `json:"frequency"`
	LastSyncedAt *string `json:"last_synced_at"`
	// Connected: a sign-in is stored, also when the storefront is disabled.
	Connected bool `json:"connected"`
	// CredentialsError: a sync flagged the stored sign-in, or it does not
	// decrypt.
	CredentialsError bool `json:"credentials_error"`
	// Disabled: the server cannot sign in to or sync the storefront.
	Disabled  bool   `json:"disabled"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// SyncStatus is the real-time sync state for a single storefront, returned by
// GET /api/sync/:storefront/status.
type SyncStatus struct {
	Storefront        string  `json:"storefront"`
	IsSyncing         bool    `json:"is_syncing"`
	LastSyncedAt      *string `json:"last_synced_at"`
	ActiveJobID       *string `json:"active_job_id"`
	ExternalGameCount int     `json:"external_game_count"`
}

// SyncTriggerResult is the response from POST /api/sync/:storefront.
type SyncTriggerResult struct {
	Message    string `json:"message"`
	JobID      string `json:"job_id"`
	Storefront string `json:"storefront"`
	Status     string `json:"status"`
}

// ListSyncConfigs returns the sync configuration for all storefronts.
// The response envelope is {"configs":[...],"total":N}; only the slice is returned.
func (c *Client) ListSyncConfigs(ctx context.Context, key string) ([]SyncConfig, error) {
	var env struct {
		Configs []SyncConfig `json:"configs"`
		Total   int          `json:"total"`
	}
	if err := c.doBearer(ctx, http.MethodGet, "/api/sync/config", key, nil, &env); err != nil {
		return nil, err
	}
	return env.Configs, nil
}

// GetSyncConfig returns the sync configuration for a single storefront.
func (c *Client) GetSyncConfig(ctx context.Context, key, storefront string) (*SyncConfig, error) {
	var out SyncConfig
	if err := c.doBearer(ctx, http.MethodGet, "/api/sync/config/"+url.PathEscape(storefront), key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateSyncConfig sets the sync frequency for a storefront and returns the
// updated configuration.
func (c *Client) UpdateSyncConfig(ctx context.Context, key, storefront, frequency string) (*SyncConfig, error) {
	var out SyncConfig
	body := map[string]string{"frequency": frequency}
	if err := c.doBearer(ctx, http.MethodPut, "/api/sync/config/"+url.PathEscape(storefront), key, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetSyncStatus returns the real-time sync state for a storefront.
func (c *Client) GetSyncStatus(ctx context.Context, key, storefront string) (*SyncStatus, error) {
	var out SyncStatus
	if err := c.doBearer(ctx, http.MethodGet, "/api/sync/"+url.PathEscape(storefront)+"/status", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TriggerSync starts a sync job for the given storefront.
func (c *Client) TriggerSync(ctx context.Context, key, storefront string) (*SyncTriggerResult, error) {
	var out SyncTriggerResult
	if err := c.doBearer(ctx, http.MethodPost, "/api/sync/"+url.PathEscape(storefront), key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Connection is a storefront Connection as GET /api/sync/:storefront/connection
// and a successful connect answer it, the same for every storefront.
type Connection struct {
	// Connected: a sign-in is stored, also when the storefront is disabled.
	Connected bool `json:"connected"`
	// CredentialsError: the stored sign-in does not decrypt, or a sync
	// flagged it.
	CredentialsError bool `json:"credentials_error"`
	// Account is the account's display name; empty where the storefront
	// stores none, and when disabled.
	Account string `json:"account"`
	// Disabled: the server cannot sign in to or sync the storefront.
	Disabled bool `json:"disabled"`
}

// ConnectStorefront configures the connection credentials for a storefront
// and returns the Connection the server answers with.
func (c *Client) ConnectStorefront(ctx context.Context, key, storefront string, body map[string]string) (Connection, error) {
	var out Connection
	if err := c.doBearer(ctx, http.MethodPut, "/api/sync/"+url.PathEscape(storefront)+"/connection", key, body, &out); err != nil {
		return Connection{}, err
	}
	return out, nil
}

// SignIn is a started two-step sign-in (Amazon Games, itch.io, Nintendo
// eShop): the address to open and the attempt id to finish it with (PUT
// /api/sync/<storefront>/connection).
type SignIn struct {
	AttemptID string `json:"attempt_id"`
	LoginURL  string `json:"login_url"`
}

// StartSignIn starts a two-step sign-in to storefront.
func (c *Client) StartSignIn(ctx context.Context, key, storefront string) (*SignIn, error) {
	var out SignIn
	if err := c.doBearer(ctx, http.MethodPost, "/api/sync/"+url.PathEscape(storefront)+"/connection/login", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MicrosoftStoreSignIn is a started Microsoft Store sign-in: the code the user
// enters at VerificationURI, the attempt id to finish it with, and how often
// (Interval, in seconds) and for how long (ExpiresIn, in seconds) to ask
// whether they have.
type MicrosoftStoreSignIn struct {
	AttemptID       string `json:"attempt_id"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// StartMicrosoftStoreSignIn starts a Microsoft Store sign-in.
func (c *Client) StartMicrosoftStoreSignIn(ctx context.Context, key string) (*MicrosoftStoreSignIn, error) {
	var out MicrosoftStoreSignIn
	if err := c.doBearer(ctx, http.MethodPost, "/api/sync/microsoft-store/connection/login", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectMicrosoftStore finishes the sign-in attemptID names. Until the user
// has entered the code the server answers that it is pending, and the
// Connection is empty.
func (c *Client) ConnectMicrosoftStore(ctx context.Context, key, attemptID string) (conn Connection, pending bool, err error) {
	var out struct {
		Connection
		Pending bool `json:"pending"`
	}
	if err := c.doBearer(ctx, http.MethodPut, "/api/sync/microsoft-store/connection", key, map[string]string{"attempt_id": attemptID}, &out); err != nil {
		return Connection{}, false, err
	}
	return out.Connection, out.Pending, nil
}

// DisconnectStorefront removes the connection credentials for a storefront.
func (c *Client) DisconnectStorefront(ctx context.Context, key, storefront string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/sync/"+url.PathEscape(storefront)+"/connection", key, nil, nil)
}

// ResetSyncData deletes all synced data for a storefront.
func (c *Client) ResetSyncData(ctx context.Context, key, storefront string) error {
	return c.doBearer(ctx, http.MethodDelete, "/api/sync/"+url.PathEscape(storefront)+"/data", key, nil, nil)
}

// FilterOptions mirrors the GET /api/user-games/filter-options response: the
// distinct facet values present in the caller's library.
type FilterOptions struct {
	Genres             []string `json:"genres"`
	GameModes          []string `json:"game_modes"`
	Themes             []string `json:"themes"`
	PlayerPerspectives []string `json:"player_perspectives"`
}

// GetFilterOptions fetches the distinct genre/game-mode/theme/perspective values
// present in the caller's library, for filter discovery.
func (c *Client) GetFilterOptions(ctx context.Context, key string) (*FilterOptions, error) {
	var out FilterOptions
	if err := c.doBearer(ctx, http.MethodGet, "/api/user-games/filter-options", key, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SimpleListItem is one entry from a seeded-name list: GET
// /api/platforms/simple-list or /api/platforms/storefronts/simple-list.
type SimpleListItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

// ListStorefronts returns the storefronts seeded on the server (name + display
// name), the valid values for the --storefront filter.
func (c *Client) ListStorefronts(ctx context.Context, key string) ([]SimpleListItem, error) {
	var out []SimpleListItem
	if err := c.doBearer(ctx, http.MethodGet, "/api/platforms/storefronts/simple-list", key, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListPlatforms returns the platforms seeded on the server (name + display
// name), the valid values for a platform slug (e.g. on game add/edit/acquire).
func (c *Client) ListPlatforms(ctx context.Context, key string) ([]SimpleListItem, error) {
	var out []SimpleListItem
	if err := c.doBearer(ctx, http.MethodGet, "/api/platforms/simple-list", key, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ExternalGame is one external game entry as returned by
// GET /api/sync/:storefront/external-games.
type ExternalGame struct {
	ID                         string   `json:"id"`
	Storefront                 string   `json:"storefront"`
	ExternalID                 string   `json:"external_id"`
	Title                      string   `json:"title"`
	ResolvedIgdbID             *int     `json:"resolved_igdb_id"`
	IgdbTitle                  *string  `json:"igdb_title"`
	IsSkipped                  bool     `json:"is_skipped"`
	IsAvailable                bool     `json:"is_available"`
	IsSubscription             bool     `json:"is_subscription"`
	HasUserGame                bool     `json:"has_user_game"`
	UserGameID                 *string  `json:"user_game_id"`
	UserGameOtherPlatformCount int      `json:"user_game_other_platform_count"`
	SyncStatus                 string   `json:"sync_status"`
	FailedJobItemID            *string  `json:"failed_job_item_id"`
	Platforms                  []string `json:"platforms"`
	StoreURL                   *string  `json:"store_url"`
	// Editions lists the entry's editions in id order, at least one; an
	// older server sends none (#1452).
	Editions []ExternalGameEdition `json:"editions"`
}

// ExternalGameEdition is one edition of an ExternalGame entry: the id a
// decision on that edition alone is sent to.
type ExternalGameEdition struct {
	ID          string   `json:"id"`
	ExternalID  string   `json:"external_id"`
	Platforms   []string `json:"platforms"`
	StoreURL    *string  `json:"store_url"`
	IsAvailable bool     `json:"is_available"`
}

// SetupBackupManifest is the manifest sub-object of a setup-zone backup entry.
type SetupBackupManifest struct {
	CreatedAt        string `json:"created_at"`
	AppVersion       string `json:"app_version"`
	MigrationVersion string `json:"migration_version"`
	BackupType       string `json:"backup_type"`
	Stats            struct {
		Users int `json:"users"`
		Games int `json:"games"`
		Tags  int `json:"tags"`
	} `json:"stats"`
}

// SetupBackupEntry is one candidate archive from GET /api/auth/setup/backups.
type SetupBackupEntry struct {
	Filename   string               `json:"filename"`
	SizeBytes  int64                `json:"size_bytes"`
	ModTime    string               `json:"mtime"`
	Restorable bool                 `json:"restorable"`
	Reason     string               `json:"reason,omitempty"`
	Manifest   *SetupBackupManifest `json:"manifest,omitempty"`
}

// SetupListBackups lists candidate on-disk backup archives during initial
// setup via GET /api/auth/setup/backups. The endpoint is unauthenticated
// (pre-bootstrap), so no API key is sent.
func (c *Client) SetupListBackups(ctx context.Context) ([]SetupBackupEntry, error) {
	var env struct {
		Backups []SetupBackupEntry `json:"backups"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/auth/setup/backups", nil, &env, noAuth); err != nil {
		return nil, err
	}
	return env.Backups, nil
}
