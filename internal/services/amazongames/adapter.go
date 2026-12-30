package amazongames

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"

	goamazon "github.com/drzero42/go-amazongames"

	"github.com/drzero42/nexorious/internal/enum"
	"github.com/drzero42/nexorious/internal/logging"
	"github.com/drzero42/nexorious/internal/services/storefrontadapter"
)

// amazonSource is the storefront name the adapter's log lines carry.
const amazonSource = "amazon-games"

// Adapter implements storefrontadapter.Adapter for Amazon Games.
type Adapter struct {
	client   *Client
	userID   string
	signIn   SignIn
	onSignIn func(SignIn) error
}

var _ storefrontadapter.Adapter = (*Adapter)(nil)

// NewAdapter returns the Amazon Games adapter. signIn is the decrypted stored
// sign-in. onSignIn is called with a renewed sign-in before the sync goes on
// with it; the factory wires the DB write here. onSignIn may be nil.
func NewAdapter(client *Client, userID string, signIn SignIn, onSignIn func(SignIn) error) *Adapter {
	return &Adapter{client: client, userID: userID, signIn: signIn, onSignIn: onSignIn}
}

// GetLibrary implements storefrontadapter.Adapter. The whole library is read
// before the first batch is delivered, so a failure on any page returns
// before onBatch runs and the worker's removal sweep never sees a partial
// library.
func (a *Adapter) GetLibrary(ctx context.Context, batchSize int, onBatch func([]storefrontadapter.ExternalGameEntry) error) error {
	ctx = logging.WithUserID(ctx, a.userID)
	entitlements, err := a.readLibrary(ctx)
	if err != nil {
		return err
	}
	entries, err := toEntries(entitlements)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "amazon: library read", logging.KeySource, amazonSource, "entitlements", len(entitlements), "games", len(entries))

	if batchSize <= 0 {
		batchSize = max(len(entries), 1)
	}
	for batch := range slices.Chunk(entries, batchSize) {
		if err := onBatch(batch); err != nil {
			return err
		}
	}
	return nil
}

// readLibrary returns every entitlement of the account, renewing the sign-in
// when it has to.
func (a *Adapter) readLibrary(ctx context.Context) ([]goamazon.Entitlement, error) {
	// A sign-in stored by a version that synced through nile decodes with no
	// refresh token, as does any other value that is not a sign-in. The store
	// fails here on every sync until the user reconnects, already flagged as a
	// credentials error, so the line is a warn.
	if a.signIn.RefreshToken == "" {
		slog.WarnContext(ctx, "amazon: stored sign-in has no refresh token; Amazon not asked",
			logging.KeySource, amazonSource, logging.Cat(logging.CategoryAuth))
		return nil, fmt.Errorf("%w: amazon stored sign-in has no refresh token", storefrontadapter.ErrCredentials)
	}
	fresh, renewed, err := a.client.api.Fresh(ctx, a.signIn)
	if err != nil {
		return nil, syncFailure("renew the sign-in", err)
	}
	if renewed {
		a.keep(ctx, fresh)
	}
	entitlements, err := a.client.api.Library(ctx, a.signIn)
	if errors.Is(err, goamazon.ErrUnauthorized) {
		// Amazon ended the access token before its time. Only a renewal says
		// whether the sign-in still works.
		fresh, renewErr := a.client.api.Renew(ctx, a.signIn)
		if renewErr != nil {
			return nil, syncFailure("renew the sign-in", renewErr)
		}
		a.keep(ctx, fresh)
		entitlements, err = a.client.api.Library(ctx, a.signIn)
	}
	if err != nil {
		return nil, syncFailure("read the library", err)
	}
	return entitlements, nil
}

// keep makes signIn the sync's sign-in and hands it to onSignIn. A failed
// store is logged and the sync goes on with the sign-in: the stored one's
// refresh token still works.
func (a *Adapter) keep(ctx context.Context, signIn SignIn) {
	a.signIn = signIn
	if a.onSignIn == nil {
		return
	}
	if err := a.onSignIn(signIn); err != nil {
		slog.ErrorContext(ctx, "amazon: persist renewed sign-in failed",
			logging.KeySource, amazonSource, logging.KeyErr, err,
			logging.Cat(logging.CategoryDB))
	}
}

// syncFailure is the error of a sync that could not do what: a credentials
// failure when Amazon no longer renews the sign-in, a rate limit or a failed
// name lookup as the sync worker knows them, and err otherwise. A cancelled
// sync fails with the context's error alone.
func syncFailure(what string, err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, goamazon.ErrSignInAgain):
		return fmt.Errorf("%w: amazon: %s: %w", storefrontadapter.ErrCredentials, what, err)
	case errors.Is(err, goamazon.ErrRateLimited):
		return fmt.Errorf("%w: amazon: %s: %w", storefrontadapter.ErrRateLimited, what, err)
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return fmt.Errorf("%w: amazon: %s: %w", storefrontadapter.ErrNameLookup, what, err)
	}
	return fmt.Errorf("amazon: %s: %w", what, err)
}

// toEntries maps entitlements to external games: one per Amazon product id,
// in Amazon's order. A product with no title is still sent, under a title that
// names its id, so it stays Unmatched rather than being swept as removed. An
// entitlement with a padded product id fails the whole read for the same
// reason: a game dropped here would be swept as removed.
func toEntries(entitlements []goamazon.Entitlement) ([]storefrontadapter.ExternalGameEntry, error) {
	seen := make(map[string]bool, len(entitlements))
	out := make([]storefrontadapter.ExternalGameEntry, 0, len(entitlements))
	for _, e := range entitlements {
		id := e.Product.ID
		if id == "" || strings.TrimSpace(id) != id {
			return nil, fmt.Errorf("amazon: entitlement product id %q is empty or padded", id)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		title := strings.TrimSpace(e.Product.Title)
		if title == "" {
			title = "Amazon product " + id
		}
		out = append(out, storefrontadapter.ExternalGameEntry{
			ExternalID:      id,
			Title:           title,
			Platforms:       []string{"pc-windows"},
			OwnershipStatus: enum.OwnershipOwned,
		})
	}
	return out, nil
}
