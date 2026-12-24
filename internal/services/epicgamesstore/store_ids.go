package epicgamesstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// catalogOffer is one of a namespace's offers in Epic's catalog.
type catalogOffer struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	OfferType string `json:"offerType"`
	Status    string `json:"status"`
}

// activeBaseGame reports whether the offer is a game's own offer still sold:
// not an add-on, and not withdrawn.
func (o catalogOffer) activeBaseGame() bool {
	return o.OfferType == "BASE_GAME" && o.Status == "ACTIVE"
}

// errCatalogRefused is NamespaceOffers' error when Epic's catalog refuses
// the session's access token.
var errCatalogRefused = errors.New("epic catalog refused the access token")

// lookUpStoreIDs sets each game's IGDBStoreID to the ID of its offer in
// Epic's catalog (pickOffer), asking for the offers of each namespace once.
// Only active base-game offers count. A namespace whose offers the catalog
// does not give leaves its games without one. The lookups end early on a
// rate limit, a refused token, maxFailedRunsInARow failures in a row, or the
// sync's deadline within dispatchMargin, leaving the games of the namespaces
// not yet asked without one; none of these fails the sync, whose games are
// then matched by title. Only a cancelled sync returns an error.
func (a *Adapter) lookUpStoreIDs(ctx context.Context, sess librarySession, entries []ExternalGameEntry) error {
	var namespaces []string
	owned := map[string]int{}
	for _, e := range entries {
		if e.Namespace == "" {
			continue
		}
		if owned[e.Namespace] == 0 {
			namespaces = append(namespaces, e.Namespace)
		}
		owned[e.Namespace]++
	}
	if len(namespaces) == 0 {
		return nil
	}
	deadline, hasDeadline := ctx.Deadline()
	offers := map[string][]catalogOffer{}
	failed, failedInARow := 0, 0
	stopped := ""
	asked := 0
	for _, ns := range namespaces {
		if hasDeadline && time.Until(deadline) < dispatchMargin {
			stopped = "sync deadline near"
			break
		}
		asked++
		got, err := sess.NamespaceOffers(ctx, ns)
		switch {
		case err == nil:
			failedInARow = 0
			offers[ns] = slices.DeleteFunc(got, func(o catalogOffer) bool { return !o.activeBaseGame() })
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, storefrontadapter.ErrRateLimited):
			failed++
			stopped = "rate-limited"
		case errors.Is(err, errCatalogRefused):
			failed++
			stopped = "access token refused"
		default:
			failed++
			failedInARow++
			slog.WarnContext(ctx, "epic: catalog offers lookup failed; its games are matched by title",
				logging.KeySource, epicSource, "namespace", ns, logging.KeyErr, err,
				logging.Cat(logging.CategoryExternalAPI))
			if failedInARow >= maxFailedRunsInARow {
				stopped = "failed lookups in a row"
			}
		}
		if stopped != "" {
			break
		}
	}
	found := 0
	for i := range entries {
		ns := entries[i].Namespace
		entries[i].IGDBStoreID = pickOffer(entries[i], owned[ns], offers[ns])
		if entries[i].IGDBStoreID != "" {
			found++
		}
	}
	attrs := []any{logging.KeySource, epicSource, "namespaces", len(namespaces),
		"failed", failed, "not_asked", len(namespaces) - asked, "games_with_store_id", found}
	if stopped != "" || failed > 0 {
		if stopped != "" {
			attrs = append(attrs, "reason", stopped)
		}
		attrs = append(attrs, logging.Cat(logging.CategoryExternalAPI))
		slog.WarnContext(ctx, "epic: catalog offers lookups incomplete; the rest are matched by title", attrs...)
	} else {
		slog.InfoContext(ctx, "epic: catalog offers looked up", attrs...)
	}
	return nil
}

// pickOffer returns the ID of game's offer among its namespace's offers, of
// which owned games are in the library: the namespace's one offer when the
// game is the namespace's one game, otherwise the one offer whose title is
// the game's, ignoring case. Empty when there is no such offer.
func pickOffer(game ExternalGameEntry, owned int, offers []catalogOffer) string {
	if owned == 1 && len(offers) == 1 {
		return offers[0].ID
	}
	id := ""
	for _, o := range offers {
		if strings.EqualFold(o.Title, game.Title) {
			if id != "" {
				return ""
			}
			id = o.ID
		}
	}
	return id
}

// catalogURL is Epic's catalog service, which answers the launcher's access
// token.
const catalogURL = "https://catalog-public-service-prod06.ol.epicgames.com"

// catalogPageSize is how many offers NamespaceOffers asks for a page, and
// maxCatalogPages how many pages it reads before giving up on a namespace.
// Epic answers up to catalogPageSize; a game's namespace holds at most a few
// hundred.
const (
	catalogPageSize = 1000
	maxCatalogPages = 10
)

// maxCatalogPageBytes bounds a page's body; a page of a few hundred offers,
// each with its long description, is under a megabyte.
const maxCatalogPageBytes = 16 << 20

// catalogPage is a page of a namespace's offers.
type catalogPage struct {
	Elements []catalogOffer `json:"elements"`
	Paging   struct {
		Total int `json:"total"`
	} `json:"paging"`
}

// NamespaceOffers lists the namespace's offers in Epic's catalog, asking
// with the access token in the session's user.json, which the session's
// last legendary run refreshed. It returns errCatalogRefused when Epic
// refuses the token and an error wrapping storefrontadapter.ErrRateLimited
// when Epic rate-limits it.
func (s *session) NamespaceOffers(ctx context.Context, namespace string) ([]catalogOffer, error) {
	token, err := s.accessToken()
	if err != nil {
		return nil, err
	}
	var offers []catalogOffer
	for page := 0; page < maxCatalogPages; page++ {
		got, err := s.catalogPage(ctx, token, namespace, len(offers))
		if err != nil {
			return nil, err
		}
		offers = append(offers, got.Elements...)
		if len(got.Elements) == 0 || len(offers) >= got.Paging.Total {
			return offers, nil
		}
	}
	return nil, fmt.Errorf("epic catalog: namespace %s has more than %d pages of offers", namespace, maxCatalogPages)
}

// catalogPage fetches the page of namespace's offers that starts at start.
func (s *session) catalogPage(ctx context.Context, token, namespace string, start int) (*catalogPage, error) {
	u := fmt.Sprintf("%s/catalog/api/shared/namespace/%s/offers?start=%d&count=%d",
		s.catalogURL, url.PathEscape(namespace), start, catalogPageSize)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("epic catalog: build request: %w", err)
	}
	req.Header.Set("Authorization", "bearer "+token)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("epic catalog: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, errCatalogRefused
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("epic catalog: %w", storefrontadapter.ErrRateLimited)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("epic catalog returned status %d", resp.StatusCode)
	}
	var page catalogPage
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxCatalogPageBytes)).Decode(&page); err != nil {
		return nil, fmt.Errorf("epic catalog: decode offers: %w", err)
	}
	return &page, nil
}

// accessToken reads the access token from the session's user.json. A
// user.json without one is a token Epic would refuse.
func (s *session) accessToken() (string, error) {
	path := filepath.Join(s.legendaryDir(), userJSONFile)
	data, err := os.ReadFile(path) //nolint:gosec // path is an internally-derived legendary config path, not user input
	if err != nil {
		return "", fmt.Errorf("epic: read user.json: %w", err)
	}
	var u struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(data, &u); err != nil {
		return "", fmt.Errorf("epic: parse user.json: %w", err)
	}
	if u.AccessToken == "" {
		return "", errCatalogRefused
	}
	return u.AccessToken, nil
}

// catalogTimeout bounds one catalog request.
const catalogTimeout = 30 * time.Second
