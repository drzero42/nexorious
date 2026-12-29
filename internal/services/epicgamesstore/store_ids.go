package epicgamesstore

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	epicgames "github.com/drzero42/go-epicgames"

	"github.com/drzero42/nexorious/internal/logging"
)

// activeBaseGame reports whether the offer is a game's own offer still sold:
// not an add-on, and not withdrawn.
func activeBaseGame(o epicgames.Offer) bool {
	return o.OfferType == "BASE_GAME" && o.Status == "ACTIVE"
}

// maxFailedLookupsInARow is how many catalog offers lookups in a row may fail
// before they end: Epic is then failing every one.
const maxFailedLookupsInARow = 3

// dispatchMargin is how long before the sync's deadline the catalog offers
// lookups end, leaving the sync time to write the games and finish.
const dispatchMargin = 15 * time.Minute

// lookUpStoreIDs sets each game's storeID to the ID of its offer in Epic's
// catalog (pickOffer), asking for the offers of each namespace once. Only
// active base-game offers count. A namespace whose offers the catalog does
// not give leaves its games without one. The lookups end early on a rate
// limit, a refused token, maxFailedLookupsInARow failures in a row, or the
// sync's deadline within dispatchMargin, leaving the games of the namespaces
// not yet asked without one; none of these fails the sync, whose games are
// then matched by title. Only a cancelled sync returns an error.
func (a *Adapter) lookUpStoreIDs(ctx context.Context, games []game) error {
	var namespaces []string
	owned := map[string]int{}
	for _, g := range games {
		if g.namespace == "" {
			continue
		}
		if owned[g.namespace] == 0 {
			namespaces = append(namespaces, g.namespace)
		}
		owned[g.namespace]++
	}
	if len(namespaces) == 0 {
		return nil
	}
	deadline, hasDeadline := ctx.Deadline()
	offers := map[string][]epicgames.Offer{}
	failed, failedInARow := 0, 0
	stopped := ""
	asked := 0
	for _, ns := range namespaces {
		if hasDeadline && time.Until(deadline) < dispatchMargin {
			stopped = "sync deadline near"
			break
		}
		asked++
		got, err := a.client.api.Offers(ctx, a.signIn, ns, epicgames.OfferParams{})
		switch {
		case err == nil:
			failedInARow = 0
			offers[ns] = slices.DeleteFunc(got, func(o epicgames.Offer) bool { return !activeBaseGame(o) })
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, epicgames.ErrRateLimited):
			failed++
			stopped = "rate-limited"
		case errors.Is(err, epicgames.ErrUnauthorized), errors.Is(err, epicgames.ErrForbidden):
			failed++
			stopped = "access token refused"
		default:
			failed++
			failedInARow++
			slog.WarnContext(ctx, "epic: catalog offers lookup failed; its games are matched by title",
				logging.KeySource, epicSource, "namespace", ns, logging.KeyErr, err,
				logging.Cat(logging.CategoryExternalAPI))
			if failedInARow >= maxFailedLookupsInARow {
				stopped = "failed lookups in a row"
			}
		}
		if stopped != "" {
			break
		}
	}
	found := 0
	for i := range games {
		ns := games[i].namespace
		games[i].storeID = pickOffer(games[i], owned[ns], offers[ns])
		if games[i].storeID != "" {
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

// pickOffer returns the ID of g's offer among its namespace's offers, of
// which owned games are in the library: the namespace's one offer when the
// game is the namespace's one game, otherwise the one offer whose title is
// the game's, ignoring case. Empty when there is no such offer.
func pickOffer(g game, owned int, offers []epicgames.Offer) string {
	if owned == 1 && len(offers) == 1 {
		return offers[0].ID
	}
	id := ""
	for _, o := range offers {
		if strings.EqualFold(o.Title, g.title) {
			if id != "" {
				return ""
			}
			id = o.ID
		}
	}
	return id
}
