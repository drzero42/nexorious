package steam

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	refreshCookie = "steamRefresh_steam"
	sessionCookie = "steamLoginSecure"
	// maxItemsPerCall is how many apps one GetItems call asks for; 300 are
	// refused, for the length of the URL.
	maxItemsPerCall = 100
)

// The result codes Steam answers with (EResult).
const (
	resultOK           = 1
	resultAccessDenied = 15 // a refused token; an app without a store record
)

// ErrStoreSignInRefused is returned by RenewStoreSession when Steam refuses the
// refresh token or it has run out.
var ErrStoreSignInRefused = errors.New("steam: store sign-in refused")

// errExtrasNotFetched is GetOwnedExtras' error when no GetLibrary completed.
var errExtrasNotFetched = errors.New("steam: owned extras asked for before the library")

// ParseStoreSignIn reads what the user gave as their store sign-in: the value
// of login.steampowered.com's steamRefresh_steam cookie, encoded or not, the
// same as name=value, a whole Cookie header holding it, or the token alone. It
// returns the refresh token and the SteamID64 of the account it signs in; ok is
// false for anything else.
func ParseStoreSignIn(input string) (token, steamID string, ok bool) {
	value := strings.TrimSpace(input)
	for part := range strings.SplitSeq(strings.TrimPrefix(value, "Cookie:"), ";") {
		if v, found := strings.CutPrefix(strings.TrimSpace(part), refreshCookie+"="); found {
			value = v
			break
		}
	}
	value, err := url.PathUnescape(value)
	if err != nil {
		return "", "", false
	}
	if _, jwt, found := strings.Cut(value, "||"); found {
		value = jwt
	}
	claims, ok := readClaims(value)
	if !ok || claims.Subject == "" {
		return "", "", false
	}
	return value, claims.Subject, true
}

type tokenClaims struct {
	Subject string `json:"sub"`
	Expires int64  `json:"exp"`
}

// readClaims decodes a JWT's claims without checking its signature: only Steam
// can, and does.
func readClaims(token string) (tokenClaims, bool) {
	var claims tokenClaims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return claims, false
	}
	return claims, true
}

// RenewStoreSession signs in to the store with refreshToken and returns the
// session cookie's value, good for about 24 hours. It returns
// ErrStoreSignInRefused when Steam refuses the token or it has run out. The
// token stays valid and is not replaced.
func (c *Client) RenewStoreSession(ctx context.Context, refreshToken string) (string, error) {
	claims, ok := readClaims(refreshToken)
	if !ok || !time.Now().Before(time.Unix(claims.Expires, 0)) {
		return "", ErrStoreSignInRefused
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return "", fmt.Errorf("steam: make a session id: %w", err)
	}
	sessionID := hex.EncodeToString(id)

	var login struct {
		Error     int    `json:"error"`
		SteamID   string `json:"steamID"`
		Transfers []struct {
			URL    string `json:"url"`
			Params struct {
				Nonce string `json:"nonce"`
				Auth  string `json:"auth"`
			} `json:"params"`
		} `json:"transfer_info"`
	}
	if _, err := c.postForm(ctx, c.loginBase+"/jwt/finalizelogin", map[string]string{
		"nonce":     refreshToken,
		"sessionid": sessionID,
		"redir":     "https://steamcommunity.com/login/home/?goto=",
	}, http.Header{
		"Cookie":  {"sessionid=" + sessionID},
		"Origin":  {"https://steamcommunity.com"},
		"Referer": {"https://steamcommunity.com/"},
	}, &login); err != nil {
		return "", fmt.Errorf("steam: renew the store session: %w", err)
	}
	switch login.Error {
	case 0, resultOK:
	case resultAccessDenied:
		return "", ErrStoreSignInRefused
	default:
		return "", fmt.Errorf("steam: renew the store session: Steam answered error %d", login.Error)
	}
	// Only the store's transfer is followed, so the sign-in goes nowhere else.
	for _, transfer := range login.Transfers {
		if !strings.HasPrefix(transfer.URL, c.appDetailsBase+"/") {
			continue
		}
		cookies, err := c.postForm(ctx, transfer.URL, map[string]string{
			"nonce": transfer.Params.Nonce, "auth": transfer.Params.Auth, "steamID": login.SteamID,
		}, nil, nil)
		if err != nil {
			return "", fmt.Errorf("steam: open the store session: %w", err)
		}
		for _, cookie := range cookies {
			if cookie.Name == sessionCookie && cookie.Value != "" {
				return cookie.Value, nil
			}
		}
		return "", errors.New("steam: open the store session: no session cookie in the answer")
	}
	return "", errors.New("steam: renew the store session: no transfer to the store in the answer")
}

// postForm posts fields as multipart/form-data, decodes the JSON answer into
// out unless it is nil, and returns the cookies the answer sets.
func (c *Client) postForm(ctx context.Context, address string, fields map[string]string, header http.Header, out any) ([]*http.Cookie, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range fields {
		if err := form.WriteField(name, value); err != nil {
			return nil, err
		}
	}
	if err := form.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, &body)
	if err != nil {
		return nil, err
	}
	if header != nil {
		req.Header = header
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	return c.do(req, out)
}

// do sends req and decodes a 200's JSON body into out unless it is nil. It
// returns the cookies the answer sets; any other status is an error,
// ErrRateLimited for a 429.
func (c *Client) do(req *http.Request, out any) ([]*http.Cookie, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("network error: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	default:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
	}
	return resp.Cookies(), nil
}

// ownedApps returns the ID of every app the store session's account owns, DLC
// included. A session that is no longer signed in gives an empty list.
func (c *Client) ownedApps(ctx context.Context, session string) ([]int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.appDetailsBase+"/dynamicstore/userdata/", nil)
	if err != nil {
		return nil, fmt.Errorf("steam: owned apps: %w", err)
	}
	req.Header.Set("Cookie", sessionCookie+"="+session)
	var body struct {
		OwnedApps []int `json:"rgOwnedApps"`
	}
	if _, err := c.do(req, &body); err != nil {
		return nil, fmt.Errorf("steam: owned apps: %w", err)
	}
	return body.OwnedApps, nil
}

// storeItem is an app's store record.
type storeItem struct {
	AppID   int    `json:"appid"`
	Success int    `json:"success"`
	Name    string `json:"name"`
	Related struct {
		ParentAppID int `json:"parent_appid"`
	} `json:"related_items"`
	Platforms struct {
		Windows bool `json:"windows"`
		Mac     bool `json:"mac"`
		Linux   bool `json:"steamos_linux"`
	} `json:"platforms"`
}

func (i storeItem) platforms() []string {
	var platforms []string
	if i.Platforms.Windows {
		platforms = append(platforms, "pc-windows")
	}
	if i.Platforms.Mac {
		platforms = append(platforms, "mac")
	}
	if i.Platforms.Linux {
		platforms = append(platforms, "pc-linux")
	}
	if len(platforms) == 0 {
		platforms = []string{"pc-windows"} // as for a game
	}
	return platforms
}

// storeItems returns the store records of appIDs, by app ID. An app the store
// has no record of (delisted, hidden) is left out; an app missing from the
// answer, or answered with an unknown code, is an error.
func (c *Client) storeItems(ctx context.Context, appIDs []int) (map[int]storeItem, error) {
	type appRef struct {
		AppID int `json:"appid"`
	}
	records := make(map[int]storeItem, len(appIDs))
	for chunk := range slices.Chunk(appIDs, maxItemsPerCall) {
		ids := make([]appRef, len(chunk))
		for i, id := range chunk {
			ids[i] = appRef{id}
		}
		input, err := json.Marshal(map[string]any{
			"ids":          ids,
			"context":      map[string]string{"language": "english", "country_code": "US"},
			"data_request": map[string]bool{"include_basic_info": true, "include_platforms": true},
		})
		if err != nil {
			return nil, fmt.Errorf("steam: app records: %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			c.ownedGamesBase+"/IStoreBrowseService/GetItems/v1/?input_json="+url.QueryEscape(string(input)), nil)
		if err != nil {
			return nil, fmt.Errorf("steam: app records: %w", err)
		}
		var body struct {
			Response struct {
				Items []storeItem `json:"store_items"`
			} `json:"response"`
		}
		if _, err := c.do(req, &body); err != nil {
			return nil, fmt.Errorf("steam: app records: %w", err)
		}
		answered := make(map[int]bool, len(chunk))
		for _, item := range body.Response.Items {
			switch item.Success {
			case resultOK:
				records[item.AppID] = item
			case resultAccessDenied:
			default:
				return nil, fmt.Errorf("steam: app records: app %d answered with code %d", item.AppID, item.Success)
			}
			answered[item.AppID] = true
		}
		for _, id := range chunk {
			if !answered[id] {
				return nil, fmt.Errorf("steam: app records: app %d is not in the answer", id)
			}
		}
	}
	return records, nil
}

var _ storefrontadapter.ExtraLister = (*Adapter)(nil)

// GetOwnedExtras implements storefrontadapter.ExtraLister: the owned apps the
// last GetLibrary did not list and the store has with a base game. Without a
// store sign-in it lists none.
func (a *Adapter) GetOwnedExtras(ctx context.Context) ([]storefrontadapter.OwnedExtra, error) {
	if a.refreshToken == "" {
		return nil, nil
	}
	if a.library == nil {
		return nil, errExtrasNotFetched
	}
	session, err := a.client.RenewStoreSession(ctx, a.refreshToken)
	if errors.Is(err, ErrStoreSignInRefused) {
		return nil, fmt.Errorf("%w: %w", storefrontadapter.ErrExtrasCredentials, err)
	}
	if err != nil {
		return nil, err
	}
	owned, err := a.client.ownedApps(ctx, session)
	if err != nil {
		return nil, err
	}
	var candidates []int
	seen := make(map[int]bool, len(owned))
	inLibrary := false
	for _, id := range owned {
		if _, ok := a.library[id]; ok {
			inLibrary = true
		} else if !seen[id] {
			candidates = append(candidates, id)
		}
		seen[id] = true
	}
	if len(owned) == 0 || (len(a.library) > 0 && !inLibrary) {
		return nil, errors.New("steam: the store's list of owned apps has none of the library's games")
	}
	records, err := a.client.storeItems(ctx, candidates)
	if err != nil {
		return nil, err
	}

	// A base game the account does not own is named by the store too.
	parents := make(map[int]string)
	var unnamed []int
	for _, id := range candidates {
		parent := records[id].Related.ParentAppID
		if _, ok := parents[parent]; ok || parent == 0 {
			continue
		}
		title, ok := a.library[parent]
		if !ok {
			if title = records[parent].Name; title == "" {
				unnamed = append(unnamed, parent)
			}
		}
		parents[parent] = title
	}
	named, err := a.client.storeItems(ctx, unnamed)
	if err != nil {
		return nil, err
	}
	for _, id := range unnamed {
		parents[id] = named[id].Name
	}

	extras := []storefrontadapter.OwnedExtra{}
	for _, id := range candidates {
		item, ok := records[id]
		if !ok || item.Related.ParentAppID == 0 {
			continue
		}
		extras = append(extras, storefrontadapter.OwnedExtra{
			ExternalID:       strconv.Itoa(id),
			IGDBStoreID:      strconv.Itoa(id),
			Title:            item.Name,
			Platforms:        item.platforms(),
			ParentExternalID: strconv.Itoa(item.Related.ParentAppID),
			ParentTitle:      parents[item.Related.ParentAppID],
		})
	}
	return extras, nil
}
