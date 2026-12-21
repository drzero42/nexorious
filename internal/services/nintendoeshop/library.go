package nintendoeshop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

const (
	// apiKey is the X-Nintendo-Savanna-Client-Id the Virtual Game Cards
	// portal sends. It names the portal, not an account. Nexorious never
	// fetches the portal page (it is behind a bot manager), so it ships the
	// value; when Nintendo changes it, the card list answers error 5202.
	apiKey = "cb610bc1048f7abce1a9a81a5cdb9b63b2add68c8bf5a4616e5eb8ea27b9e7ba" //nolint:gosec // the portal's public API key, the same for every user, not a secret
	// browserUserAgent is sent to the card list, which the portal calls from
	// a browser.
	browserUserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:162.0) Gecko/20100101 Firefox/162.0"

	// shopID and language are the portal's shop and catalog language;
	// nasLanguage is the same language in the Nintendo Account's own form
	// ("en-US"), which the card list's titles follow. English titles match
	// IGDB best.
	shopID      = 3
	language    = "en"
	nasLanguage = "en-US"

	// maxPages bounds one set of cards that never reaches its total.
	maxPages = 100

	// PlatformSwitch and PlatformSwitch2 are the Platforms a card's
	// application runs on.
	PlatformSwitch  = "nintendo-switch"
	PlatformSwitch2 = "nintendo-switch-2"
)

// pageSize is the cards asked for per request, the portal's own.
var pageSize = 300

// ErrAPIKeyChanged: the card list no longer accepts the API key Nexorious
// ships (error 5202, "No API key found"). It wraps
// storefrontadapter.ErrSiteChanged: the sync cannot work until Nexorious is
// updated.
var ErrAPIKeyChanged = fmt.Errorf("nintendo: the card list no longer accepts Nexorious's API key: %w", storefrontadapter.ErrSiteChanged)

// apiKeyErrorCode is the card list's error code for a missing or unknown
// API key.
const apiKeyErrorCode = 5202

// getVgcsQuery lists one set of an account's virtual game cards: the
// visible ones or the hidden ones.
const getVgcsQuery = `query getVgcs(
  $idToken: String!
  $country: CountryCode!
  $language: LanguageCode!
  $shopId: Int!
  $limit: Int!
  $nasLanguage: String!
  $offset: Int!
  $order: RequestableVgcViewOrder!
  $sortBy: RequestableVgcViewSortBy!
  $isHidden: Boolean!
) @inContext(country: $country, language: $language, shopId: $shopId) {
  account {
    vgc {
      vgcViewsV2(
        idToken: $idToken
        limit: $limit
        language: $nasLanguage
        offset: $offset
        order: $order
        sortBy: $sortBy
        isHidden: $isHidden
      ) {
        offsetInfo {
          total
          offset
        }
        views {
          applicationId
          applicationName
          ownerNaId
          userNaId
          isLending
          hasReleasedApplication
          hasReleasedNxApplication
          hasReleasedOunceApplication
        }
      }
    }
  }
}`

// vgc is one virtual game card, with the fields the sync reads.
type vgc struct {
	ApplicationID               string `json:"applicationId"`
	ApplicationName             string `json:"applicationName"`
	OwnerNaID                   string `json:"ownerNaId"`
	UserNaID                    string `json:"userNaId"`
	IsLending                   bool   `json:"isLending"`
	HasReleasedApplication      bool   `json:"hasReleasedApplication"`
	HasReleasedNxApplication    bool   `json:"hasReleasedNxApplication"`
	HasReleasedOunceApplication bool   `json:"hasReleasedOunceApplication"`
}

// GetLibrary reads every card of the account sessionToken belongs to, the
// visible and the hidden ones, and its play history, and hands the owned
// games with their hours to onBatch, batchSize at a time, once all are read.
// A session token Nintendo refuses is storefrontadapter.ErrCredentials;
// error 5202 is ErrAPIKeyChanged; a play history Nintendo answers in a shape
// it no longer understands wraps storefrontadapter.ErrSiteChanged.
func (c *Client) GetLibrary(ctx context.Context, sessionToken string, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	tok, err := c.tokens(ctx, sessionToken)
	if err != nil {
		return err
	}
	country, err := countryOf(tok.IDToken)
	if err != nil {
		return err
	}
	games := map[string]*storefrontadapter.ExternalGameEntry{}
	var order []string
	for _, hidden := range []bool{false, true} {
		cards, err := c.cards(ctx, tok.IDToken, country, hidden)
		if err != nil {
			return err
		}
		for _, card := range cards {
			if !owns(card) {
				continue
			}
			e, ok := games[card.ApplicationID]
			if !ok {
				e = &storefrontadapter.ExternalGameEntry{
					ExternalID:      card.ApplicationID,
					Title:           card.ApplicationName,
					OwnershipStatus: enum.OwnershipOwned,
				}
				games[card.ApplicationID] = e
				order = append(order, card.ApplicationID)
			}
			for _, p := range platformsOf(card) {
				if !slices.Contains(e.Platforms, p) {
					e.Platforms = append(e.Platforms, p)
				}
			}
		}
	}
	played, err := c.playHistory(ctx, tok.AccessToken)
	if err != nil {
		return err
	}
	for _, id := range order {
		if err := addPlaytime(games[id], played[id]); err != nil {
			return err
		}
	}
	if batchSize <= 0 {
		batchSize = len(order)
	}
	for chunk := range slices.Chunk(order, max(batchSize, 1)) {
		batch := make([]storefrontadapter.ExternalGameEntry, 0, len(chunk))
		for _, id := range chunk {
			e := games[id]
			slices.Sort(e.Platforms)
			batch = append(batch, *e)
		}
		if err := onBatch(batch); err != nil {
			return err
		}
	}
	return nil
}

// owns reports whether a card is a game the account owns: it holds the game
// itself, not only add-on content for a game owned on a cartridge, and it is
// not borrowed from a family member. Where the game is installed
// (insertedNsDeviceId) says nothing about ownership.
func owns(card vgc) bool {
	if card.ApplicationID == "" || !card.HasReleasedApplication || card.IsLending {
		return false
	}
	return card.OwnerNaID == "" || card.UserNaID == "" || card.OwnerNaID == card.UserNaID
}

// platformsOf gives the Platforms a card's game runs on. A card with neither
// flag is a Switch game, the only kind there was before the Switch 2.
func platformsOf(card vgc) []string {
	var out []string
	if card.HasReleasedNxApplication {
		out = append(out, PlatformSwitch)
	}
	if card.HasReleasedOunceApplication {
		out = append(out, PlatformSwitch2)
	}
	if len(out) == 0 {
		out = append(out, PlatformSwitch)
	}
	return out
}

// tokenPair is the 15-minute tokens a session token is exchanged for: the ID
// token the card list takes and the access token the play history takes.
type tokenPair struct {
	IDToken     string `json:"id_token"`
	AccessToken string `json:"access_token"`
}

// tokens exchanges the session token for an ID token and an access token.
// The answer never carries a new session token.
func (c *Client) tokens(ctx context.Context, sessionToken string) (tokenPair, error) {
	body, err := json.Marshal(map[string]string{
		"client_id":     ClientID,
		"session_token": sessionToken,
		"grant_type":    "urn:ietf:params:oauth:grant-type:jwt-bearer-session-token",
	})
	if err != nil {
		return tokenPair{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.accountsBase+"/connect/1.0.0/api/token", bytes.NewReader(body))
	if err != nil {
		return tokenPair{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	var out tokenPair
	status, err := c.doJSON(req, appUserAgent, &out)
	if err != nil {
		if status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden {
			return tokenPair{}, fmt.Errorf("%w: nintendo refused the session token: %w", storefrontadapter.ErrCredentials, err)
		}
		return tokenPair{}, fmt.Errorf("nintendo: get tokens: %w", err)
	}
	if out.IDToken == "" {
		return tokenPair{}, errors.New("nintendo: get tokens: no ID token in the answer")
	}
	if out.AccessToken == "" {
		return tokenPair{}, errors.New("nintendo: get tokens: no access token in the answer")
	}
	return out, nil
}

// countryOf reads the country claim of an ID token. The token is Nintendo's
// own answer, so its signature is not checked.
func countryOf(idToken string) (string, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return "", errors.New("nintendo: the ID token is not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", errors.New("nintendo: the ID token's payload does not decode")
	}
	var claims struct {
		Country string `json:"country"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", errors.New("nintendo: the ID token's payload is not JSON")
	}
	if claims.Country == "" {
		return "", errors.New("nintendo: the ID token has no country")
	}
	return claims.Country, nil
}

// cards reads one set of cards, visible or hidden, page by page until its
// total is reached.
func (c *Client) cards(ctx context.Context, idToken, country string, hidden bool) ([]vgc, error) {
	var out []vgc
	for page := range maxPages {
		views, total, err := c.cardPage(ctx, idToken, country, hidden, page*pageSize)
		if err != nil {
			return nil, err
		}
		out = append(out, views...)
		if len(views) == 0 || len(out) >= total {
			return out, nil
		}
	}
	return nil, &storefrontadapter.IncompleteLibraryError{Message: fmt.Sprintf("Nintendo listed more than %d pages of game cards; sync again later", maxPages)}
}

// graphQLError is one entry of a GraphQL answer's errors.
type graphQLError struct {
	Message    string         `json:"message"`
	Extensions map[string]any `json:"extensions"`
}

// isAPIKeyError reports whether e is error 5202, "No API key found".
func (e graphQLError) isAPIKeyError() bool {
	if strings.Contains(e.Message, "No API key found") {
		return true
	}
	for _, v := range e.Extensions {
		switch v := v.(type) {
		case float64:
			if int(v) == apiKeyErrorCode {
				return true
			}
		case string:
			if v == fmt.Sprint(apiKeyErrorCode) {
				return true
			}
		}
	}
	return false
}

func (c *Client) cardPage(ctx context.Context, idToken, country string, hidden bool, offset int) ([]vgc, int, error) {
	body, err := json.Marshal(map[string]any{ //nolint:gosec // the ID token goes only to Nintendo; the body is never logged
		"query": getVgcsQuery,
		"variables": map[string]any{
			"idToken":     idToken,
			"country":     country,
			"language":    language,
			"shopId":      shopID,
			"limit":       pageSize,
			"nasLanguage": nasLanguage,
			"offset":      offset,
			"order":       "DESC",
			"sortBy":      "ACTIVATED_DATE",
			"isHidden":    hidden,
		},
	})
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graphQLURL, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", defaultAccountsBase)
	req.Header.Set("Referer", defaultAccountsBase+"/")
	req.Header.Set("X-Nintendo-Savanna-Client-Id", apiKey)
	var out struct {
		Data *struct {
			Account struct {
				Vgc struct {
					VgcViewsV2 struct {
						OffsetInfo struct {
							Total int `json:"total"`
						} `json:"offsetInfo"`
						Views []vgc `json:"views"`
					} `json:"vgcViewsV2"`
				} `json:"vgc"`
			} `json:"account"`
		} `json:"data"`
		Errors []graphQLError `json:"errors"`
	}
	if _, err := c.doJSON(req, browserUserAgent, &out); err != nil {
		return nil, 0, fmt.Errorf("nintendo: card list: %w", err)
	}
	if len(out.Errors) > 0 {
		msgs := make([]string, 0, len(out.Errors))
		for _, e := range out.Errors {
			if e.isAPIKeyError() {
				return nil, 0, ErrAPIKeyChanged
			}
			msgs = append(msgs, e.Message)
		}
		return nil, 0, fmt.Errorf("nintendo: card list: %s", strings.Join(msgs, "; "))
	}
	if out.Data == nil {
		return nil, 0, errors.New("nintendo: card list: no data in the answer")
	}
	views := out.Data.Account.Vgc.VgcViewsV2
	return views.Views, views.OffsetInfo.Total, nil
}

// LibraryClient lists a session token's owned games; *Client implements it.
type LibraryClient interface {
	GetLibrary(ctx context.Context, sessionToken string, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error
}

// Adapter is the Nintendo eShop library adapter for one stored session
// token.
type Adapter struct {
	client       LibraryClient
	sessionToken string
}

// NewAdapter returns the library adapter for sessionToken.
func NewAdapter(client LibraryClient, sessionToken string) storefrontadapter.Adapter {
	return &Adapter{client: client, sessionToken: sessionToken}
}

// GetLibrary implements storefrontadapter.Adapter.
func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	return a.client.GetLibrary(ctx, a.sessionToken, batchSize, onBatch)
}
